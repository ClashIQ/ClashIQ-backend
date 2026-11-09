package matchmaking

import (
	"time"

	"github.com/google/uuid"
)

type JoinQueueRequest struct {
	GameMode string `json:"game_mode"` // QUICK_DUEL or CLASSIC_DUEL
}

type QueueTicketResponse struct {
	TicketID             string    `json:"ticket_id"`
	ExamID               uuid.UUID `json:"exam_id"`
	GameMode             string    `json:"game_mode"`
	CurrentRating        int       `json:"current_rating"`
	Status               string    `json:"status"` // QUEUED, MATCHED, CANCELLED
	EnqueuedAt           time.Time `json:"enqueued_at"`
	EstimatedWaitSeconds int       `json:"estimated_wait_seconds"`
}

type QueueStatusResponse struct {
	Status      string     `json:"status"` // QUEUED, MATCHED, NOT_QUEUED
	BattleID    *uuid.UUID `json:"battle_id,omitempty"`
	OpponentID  *uuid.UUID `json:"opponent_id,omitempty"`
	WaitSeconds int        `json:"wait_seconds"`
}

type CreateChallengeRequest struct {
	GameMode string `json:"game_mode"`
}

type CreateChallengeResponse struct {
	ChallengeID string    `json:"challenge_id"`
	InviteCode  string    `json:"invite_code"`
	ExamID      uuid.UUID `json:"exam_id"`
	GameMode    string    `json:"game_mode"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type JoinChallengeRequest struct {
	InviteCode string `json:"invite_code"`
}

type ChallengeResponse struct {
	ID           uuid.UUID  `json:"id"`
	ChallengerID uuid.UUID  `json:"challenger_id"`
	ChallengedID *uuid.UUID `json:"challenged_id,omitempty"`
	ExamID       uuid.UUID  `json:"exam_id"`
	GameMode     string     `json:"game_mode"`
	InviteCode   string     `json:"invite_code"`
	Status       string     `json:"status"` // PENDING, ACCEPTED, EXPIRED
	BattleID     *uuid.UUID `json:"battle_id,omitempty"`
	ExpiresAt    time.Time  `json:"expires_at"`
	CreatedAt    time.Time  `json:"created_at"`
}

type MatchEvent struct {
	BattleID    uuid.UUID `json:"battle_id"`
	ExamID      uuid.UUID `json:"exam_id"`
	GameMode    string    `json:"game_mode"`
	PlayerOneID uuid.UUID `json:"player_one_id"`
	PlayerTwoID uuid.UUID `json:"player_two_id"`
	CreatedAt   time.Time `json:"created_at"`
}

