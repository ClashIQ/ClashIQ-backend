package matchmaking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

var (
	ErrAlreadyQueued = errors.New("user is already waiting in matchmaking queue")
	ErrNotQueued     = errors.New("user is not currently queued")
	ErrLockFailed    = errors.New("could not acquire distributed lock for matchmaking")
)

type QueueMember struct {
	UserID     uuid.UUID `json:"user_id"`
	Rating     int       `json:"rating"`
	EnqueuedAt int64     `json:"enqueued_at"`
	// rawJSON holds the exact bytes stored in the sorted set so callers
	// can call ZREM without an extra ZRANGE scan.
	rawJSON string
}

type RedisQueueManager struct {
	client *goredis.Client
}

func NewRedisQueueManager(client *goredis.Client) *RedisQueueManager {
	return &RedisQueueManager{client: client}
}

func (m *RedisQueueManager) BuildQueueKey(examID uuid.UUID, mode, language string) string {
	if language == "" {
		language = "en"
	}
	return fmt.Sprintf("matchmaking:%s:%s:%s", examID.String(), mode, language)
}

func (m *RedisQueueManager) UserTrackerKey(userID uuid.UUID) string {
	return fmt.Sprintf("matchmaking:user:%s", userID.String())
}

func (m *RedisQueueManager) LockKey(userID uuid.UUID) string {
	return fmt.Sprintf("lock:user:%s", userID.String())
}

func (m *RedisQueueManager) Enqueue(ctx context.Context, examID, userID uuid.UUID, mode, language string, rating int) error {
	trackerKey := m.UserTrackerKey(userID)
	queueKey := m.BuildQueueKey(examID, mode, language)

	// Check if user is already queued
	exists, err := m.client.Exists(ctx, trackerKey).Result()
	if err == nil && exists > 0 {
		return ErrAlreadyQueued
	}

	member := QueueMember{
		UserID:     userID,
		Rating:     rating,
		EnqueuedAt: time.Now().UnixMilli(),
	}
	memberJSON, err := json.Marshal(member)
	if err != nil {
		return err
	}

	// Atomic multi-exec: Add to Sorted Set + Set User Tracker
	// We also store the member JSON so Dequeue can call ZREM directly (O(1)) instead
	// of scanning all queue members with ZRANGE (O(n)).
	pipe := m.client.TxPipeline()
	pipe.ZAdd(ctx, queueKey, goredis.Z{
		Score:  float64(member.EnqueuedAt),
		Member: string(memberJSON),
	})
	pipe.HSet(ctx, trackerKey, map[string]interface{}{
		"queue_key":   queueKey,
		"exam_id":     examID.String(),
		"game_mode":   mode,
		"rating":      rating,
		"enqueued_at": member.EnqueuedAt,
		"member_json": string(memberJSON),
	})
	pipe.Expire(ctx, trackerKey, 120*time.Second) // 2-min auto expiry safety

	_, err = pipe.Exec(ctx)
	return err
}

func (m *RedisQueueManager) Dequeue(ctx context.Context, userID uuid.UUID) error {
	trackerKey := m.UserTrackerKey(userID)
	data, err := m.client.HGetAll(ctx, trackerKey).Result()
	if err != nil || len(data) == 0 {
		return ErrNotQueued
	}
	queueKey := data["queue_key"]
	memberJSON := data["member_json"]

	pipe := m.client.TxPipeline()
	if queueKey != "" && memberJSON != "" {
		// O(1) direct removal — no ZRANGE scan needed
		pipe.ZRem(ctx, queueKey, memberJSON)
	}
	pipe.Del(ctx, trackerKey)
	_, err = pipe.Exec(ctx)
	return err
}

func (m *RedisQueueManager) AcquireLock(ctx context.Context, userID uuid.UUID, ttl time.Duration) (bool, error) {
	lockKey := m.LockKey(userID)
	success, err := m.client.SetNX(ctx, lockKey, "1", ttl).Result()
	return success, err
}

func (m *RedisQueueManager) ReleaseLock(ctx context.Context, userID uuid.UUID) {
	lockKey := m.LockKey(userID)
	m.client.Del(ctx, lockKey)
}

func (m *RedisQueueManager) GetQueueCandidates(ctx context.Context, queueKey string) ([]QueueMember, error) {
	rawMembers, err := m.client.ZRange(ctx, queueKey, 0, -1).Result()
	if err != nil {
		return nil, err
	}

	var candidates []QueueMember
	for _, raw := range rawMembers {
		var member QueueMember
		if err := json.Unmarshal([]byte(raw), &member); err == nil {
			member.rawJSON = raw // preserve exact bytes for O(1) ZREM later
			candidates = append(candidates, member)
		}
	}
	return candidates, nil
}

// RemoveCandidates atomically removes two matched players from the queue using their
// rawJSON (the exact sorted-set member value) — no additional ZRANGE scan needed.
func (m *RedisQueueManager) RemoveCandidates(ctx context.Context, queueKey string, p1, p2 QueueMember) {
	pipe := m.client.TxPipeline()
	for _, p := range []QueueMember{p1, p2} {
		pipe.ZRem(ctx, queueKey, p.rawJSON)
		pipe.Del(ctx, m.UserTrackerKey(p.UserID))
	}
	_, _ = pipe.Exec(ctx)
}

func (m *RedisQueueManager) SetMatchedBattle(ctx context.Context, userID, battleID, opponentID uuid.UUID) {
	key := fmt.Sprintf("matchmaking:result:%s", userID.String())
	m.client.HSet(ctx, key, map[string]interface{}{
		"battle_id":   battleID.String(),
		"opponent_id": opponentID.String(),
		"matched_at":  time.Now().Unix(),
	})
	m.client.Expire(ctx, key, 60*time.Second)
}

func (m *RedisQueueManager) CheckMatchedBattle(ctx context.Context, userID uuid.UUID) (*uuid.UUID, *uuid.UUID, error) {
	key := fmt.Sprintf("matchmaking:result:%s", userID.String())
	data, err := m.client.HGetAll(ctx, key).Result()
	if err != nil || len(data) == 0 {
		return nil, nil, nil
	}

	bID, err := uuid.Parse(data["battle_id"])
	if err != nil {
		return nil, nil, nil
	}
	oppID, err := uuid.Parse(data["opponent_id"])
	if err != nil {
		return nil, nil, nil
	}

	return &bID, &oppID, nil
}

