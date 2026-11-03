package user

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

type Service interface {
	GetProfile(ctx context.Context, userID uuid.UUID) (*ProfileResponse, error)
	UpdateProfile(ctx context.Context, userID uuid.UUID, req UpdateProfileRequest) (*ProfileResponse, error)
	SwitchActiveExam(ctx context.Context, userID, examID uuid.UUID) (*SwitchExamResponse, error)
}

type userService struct {
	repo        Repository
	redisClient *goredis.Client
}

func NewService(repo Repository, redisClient *goredis.Client) Service {
	return &userService{
		repo:        repo,
		redisClient: redisClient,
	}
}

func (s *userService) GetProfile(ctx context.Context, userID uuid.UUID) (*ProfileResponse, error) {
	return s.repo.GetProfile(ctx, userID)
}

func (s *userService) UpdateProfile(ctx context.Context, userID uuid.UUID, req UpdateProfileRequest) (*ProfileResponse, error) {
	return s.repo.UpdateProfile(ctx, userID, req)
}

func (s *userService) SwitchActiveExam(ctx context.Context, userID, examID uuid.UUID) (*SwitchExamResponse, error) {
	// 1. Purge user from any in-flight matchmaking queue in Redis
	if s.redisClient != nil {
		userTrackerKey := fmt.Sprintf("matchmaking:user:%s", userID.String())
		queueKey, err := s.redisClient.HGet(ctx, userTrackerKey, "queue_key").Result()
		if err == nil && queueKey != "" {
			pipe := s.redisClient.TxPipeline()
			pipe.ZRem(ctx, queueKey, userID.String())
			pipe.Del(ctx, userTrackerKey)
			_, _ = pipe.Exec(ctx)
		}
	}

	// 2. Perform DB active_exam switch and ensure user_ratings row
	return s.repo.SwitchActiveExam(ctx, userID, examID)
}

