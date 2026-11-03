package battle

import (
	"context"

	"github.com/google/uuid"
)

type Service interface {
	GetBattleDetails(ctx context.Context, battleID uuid.UUID) (*BattleDetailsRecord, error)
	GetBattleHistory(ctx context.Context, userID uuid.UUID, limit, offset int) ([]BattleHistoryItem, error)
}

type battleService struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &battleService{repo: repo}
}

func (s *battleService) GetBattleDetails(ctx context.Context, battleID uuid.UUID) (*BattleDetailsRecord, error) {
	return s.repo.GetBattleDetails(ctx, battleID)
}

func (s *battleService) GetBattleHistory(ctx context.Context, userID uuid.UUID, limit, offset int) ([]BattleHistoryItem, error) {
	return s.repo.GetBattleHistory(ctx, userID, limit, offset)
}

