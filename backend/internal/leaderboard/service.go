package leaderboard

import (
	"context"

	"github.com/google/uuid"
)

type Service interface {
	GetGlobalLeaderboard(ctx context.Context, limit, offset int) ([]GlobalLeaderboardEntry, error)
	GetExamLeaderboard(ctx context.Context, examID uuid.UUID, limit, offset int) ([]ExamLeaderboardEntry, error)
	GetUserAnalytics(ctx context.Context, userID uuid.UUID) (*UserAnalyticsResponse, error)
	GetTopicAnalytics(ctx context.Context, userID uuid.UUID) ([]TopicAnalyticsItem, error)
}

type leaderboardService struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &leaderboardService{repo: repo}
}

func (s *leaderboardService) GetGlobalLeaderboard(ctx context.Context, limit, offset int) ([]GlobalLeaderboardEntry, error) {
	return s.repo.GetGlobalLeaderboard(ctx, limit, offset)
}

func (s *leaderboardService) GetExamLeaderboard(ctx context.Context, examID uuid.UUID, limit, offset int) ([]ExamLeaderboardEntry, error) {
	return s.repo.GetExamLeaderboard(ctx, examID, limit, offset)
}

func (s *leaderboardService) GetUserAnalytics(ctx context.Context, userID uuid.UUID) (*UserAnalyticsResponse, error) {
	return s.repo.GetUserAnalytics(ctx, userID)
}

func (s *leaderboardService) GetTopicAnalytics(ctx context.Context, userID uuid.UUID) ([]TopicAnalyticsItem, error) {
	return s.repo.GetTopicAnalytics(ctx, userID)
}

