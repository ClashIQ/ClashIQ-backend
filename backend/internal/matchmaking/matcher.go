package matchmaking

import (
	"context"
	"log"
	"math"
	"time"

	"github.com/google/uuid"
)

type MatchCreatorFunc func(ctx context.Context, examID uuid.UUID, mode string, p1, p2 uuid.UUID) (*uuid.UUID, error)

type MatcherEngine struct {
	queueMgr     *RedisQueueManager
	createMatch  MatchCreatorFunc
	activeQueues map[string]bool
	stopCh       chan struct{}
}

func NewMatcherEngine(queueMgr *RedisQueueManager, createMatch MatchCreatorFunc) *MatcherEngine {
	return &MatcherEngine{
		queueMgr:     queueMgr,
		createMatch:  createMatch,
		activeQueues: make(map[string]bool),
		stopCh:       make(chan struct{}),
	}
}

func (m *MatcherEngine) RegisterQueue(queueKey string) {
	m.activeQueues[queueKey] = true
}

func (m *MatcherEngine) Start(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	go func() {
		for {
			select {
			case <-m.stopCh:
				ticker.Stop()
				return
			case <-ticker.C:
				m.matchTick(ctx)
			}
		}
	}()
}

func (m *MatcherEngine) Stop() {
	close(m.stopCh)
}

func (m *MatcherEngine) matchTick(ctx context.Context) {
	now := time.Now().UnixMilli()

	for queueKey := range m.activeQueues {
		candidates, err := m.queueMgr.GetQueueCandidates(ctx, queueKey)
		if err != nil {
			continue
		}
		// Auto-unregister empty queues so we stop polling them
		if len(candidates) == 0 {
			delete(m.activeQueues, queueKey)
			continue
		}
		if len(candidates) < 2 {
			continue
		}

		matchedIndices := make(map[int]bool)

		// Iterate through candidates starting from the oldest enqueued
		for i := 0; i < len(candidates); i++ {
			if matchedIndices[i] {
				continue
			}

			p1 := candidates[i]
			waitSeconds := float64(now-p1.EnqueuedAt) / 1000.0

			// 60-second queue timeout
			if waitSeconds > 60 {
				_ = m.queueMgr.Dequeue(ctx, p1.UserID)
				matchedIndices[i] = true
				continue
			}

			// Dynamic Elo Tolerance Expansion
			// Base: 80 pts, Expands by 15 pts/sec, Capped at 400 pts
			tolerance := 80.0 + (waitSeconds * 15.0)
			if tolerance > 400.0 {
				tolerance = 400.0
			}

			bestMatchIndex := -1
			closestDiff := math.MaxFloat64

			for j := i + 1; j < len(candidates); j++ {
				if matchedIndices[j] {
					continue
				}

				p2 := candidates[j]
				diff := math.Abs(float64(p1.Rating - p2.Rating))

				if diff <= tolerance && diff < closestDiff {
					closestDiff = diff
					bestMatchIndex = j
				}
			}

			if bestMatchIndex != -1 {
				p2 := candidates[bestMatchIndex]

				// Try to acquire distributed locks on both users to prevent race condition
				locked1, err1 := m.queueMgr.AcquireLock(ctx, p1.UserID, 5*time.Second)
				locked2, err2 := m.queueMgr.AcquireLock(ctx, p2.UserID, 5*time.Second)

				if !locked1 || !locked2 || err1 != nil || err2 != nil {
					// Release whichever lock succeeded
					if locked1 {
						m.queueMgr.ReleaseLock(ctx, p1.UserID)
					}
					if locked2 {
						m.queueMgr.ReleaseLock(ctx, p2.UserID)
					}
					continue
				}

				// Remove both from queue atomically
				m.queueMgr.RemoveCandidates(ctx, queueKey, p1, p2)
				matchedIndices[i] = true
				matchedIndices[bestMatchIndex] = true

				// Create authoritative battle record in PostgreSQL & Redis
				examID, mode := parseQueueKey(queueKey)
				battleID, err := m.createMatch(ctx, examID, mode, p1.UserID, p2.UserID)
				if err != nil {
					log.Printf("Failed to spawn battle for %s and %s: %v", p1.UserID, p2.UserID, err)
				} else if battleID != nil {
					m.queueMgr.SetMatchedBattle(ctx, p1.UserID, *battleID, p2.UserID)
					m.queueMgr.SetMatchedBattle(ctx, p2.UserID, *battleID, p1.UserID)
					log.Printf("✓ Match created: Battle %s between %s (Elo %d) and %s (Elo %d)", battleID, p1.UserID, p1.Rating, p2.UserID, p2.Rating)
				}

				m.queueMgr.ReleaseLock(ctx, p1.UserID)
				m.queueMgr.ReleaseLock(ctx, p2.UserID)
			}
		}
	}
}

func parseQueueKey(queueKey string) (uuid.UUID, string) {
	// Pattern: matchmaking:{exam_id}:{mode}:{lang}
	var (
		prefix string
		examStr string
		mode    string
		lang    string
	)
	_, _ = ParseQueueParts(queueKey, &prefix, &examStr, &mode, &lang)
	examID, _ := uuid.Parse(examStr)
	return examID, mode
}

func ParseQueueParts(key string, prefix, examID, mode, lang *string) (int, error) {
	parts := [4]*string{prefix, examID, mode, lang}
	curr := 0
	start := 0
	for i := 0; i <= len(key); i++ {
		if i == len(key) || key[i] == ':' {
			if curr < 4 {
				*parts[curr] = key[start:i]
				curr++
			}
			start = i + 1
		}
	}
	return curr, nil
}

