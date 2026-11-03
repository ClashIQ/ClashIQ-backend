package battle

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrBattleNotFound = errors.New("battle record not found")
)

type Repository interface {
	CreateBattleRecord(ctx context.Context, examID uuid.UUID, mode string, p1, p2 uuid.UUID, questionIDs []uuid.UUID) (*uuid.UUID, error)
	GetBattleDetails(ctx context.Context, battleID uuid.UUID) (*BattleDetailsRecord, error)
	RecordAnswer(ctx context.Context, battleID, questionID, userID uuid.UUID, optID *uuid.UUID, val *string, isCorrect bool, responseTimeMS int, score, bonus float64) error
	FinalizeBattle(ctx context.Context, battleID uuid.UUID, winnerID *uuid.UUID, p1Score, p2Score float64, p1Delta, p2Delta int) error
	GetBattleHistory(ctx context.Context, userID uuid.UUID, limit, offset int) ([]BattleHistoryItem, error)
}

type BattleDetailsRecord struct {
	ID          uuid.UUID
	ExamID      uuid.UUID
	ExamName    string
	GameMode    string
	Status      string
	PlayerOneID uuid.UUID
	PlayerTwoID uuid.UUID
	WinnerID    *uuid.UUID
	P1Score     float64
	P2Score     float64
	CreatedAt   time.Time
}

type pgRepository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) Repository {
	return &pgRepository{db: db}
}

func (r *pgRepository) CreateBattleRecord(ctx context.Context, examID uuid.UUID, mode string, p1, p2 uuid.UUID, questionIDs []uuid.UUID) (*uuid.UUID, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var battleID uuid.UUID
	insertBattle := `
		INSERT INTO battles (exam_id, game_mode, status, player_one_id, player_two_id)
		VALUES ($1, $2, 'MATCHED', $3, $4)
		RETURNING id
	`
	err = tx.QueryRow(ctx, insertBattle, examID, mode, p1, p2).Scan(&battleID)
	if err != nil {
		return nil, err
	}

	insertBQ := `
		INSERT INTO battle_questions (battle_id, question_id, sequence_number, duration_seconds, marks)
		VALUES ($1, $2, $3, 30, 4.00)
	`
	for seq, qID := range questionIDs {
		_, err = tx.Exec(ctx, insertBQ, battleID, qID, seq+1)
		if err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &battleID, nil
}

func (r *pgRepository) GetBattleDetails(ctx context.Context, battleID uuid.UUID) (*BattleDetailsRecord, error) {
	query := `
		SELECT b.id, b.exam_id, e.name, b.game_mode, b.status, b.player_one_id, b.player_two_id,
		       b.winner_id, COALESCE(b.player_one_score, 0), COALESCE(b.player_two_score, 0), b.created_at
		FROM battles b
		INNER JOIN exams e ON e.id = b.exam_id
		WHERE b.id = $1
	`
	var res BattleDetailsRecord
	err := r.db.QueryRow(ctx, query, battleID).Scan(
		&res.ID, &res.ExamID, &res.ExamName, &res.GameMode, &res.Status,
		&res.PlayerOneID, &res.PlayerTwoID, &res.WinnerID, &res.P1Score, &res.P2Score, &res.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrBattleNotFound
		}
		return nil, err
	}
	return &res, nil
}

func (r *pgRepository) RecordAnswer(ctx context.Context, battleID, questionID, userID uuid.UUID, optID *uuid.UUID, val *string, isCorrect bool, responseTimeMS int, score, bonus float64) error {
	query := `
		INSERT INTO battle_answers (battle_id, question_id, user_id, selected_option_id, selected_value, is_correct, response_time_ms, score, bonus_score)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (battle_id, question_id, user_id) DO NOTHING
	`
	_, err := r.db.Exec(ctx, query, battleID, questionID, userID, optID, val, isCorrect, responseTimeMS, score, bonus)
	return err
}

func (r *pgRepository) FinalizeBattle(ctx context.Context, battleID uuid.UUID, winnerID *uuid.UUID, p1Score, p2Score float64, p1Delta, p2Delta int) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// 1. Get battle participants and exam
	var (
		p1     uuid.UUID
		p2     uuid.UUID
		examID uuid.UUID
	)
	err = tx.QueryRow(ctx, "SELECT player_one_id, player_two_id, exam_id FROM battles WHERE id = $1", battleID).Scan(&p1, &p2, &examID)
	if err != nil {
		return err
	}

	// 2. Update battle table
	updateBattle := `
		UPDATE battles
		SET status = 'COMPLETED', winner_id = $1, player_one_score = $2, player_two_score = $3, completed_at = now()
		WHERE id = $4
	`
	_, err = tx.Exec(ctx, updateBattle, winnerID, p1Score, p2Score, battleID)
	if err != nil {
		return err
	}

	// 3. Update User Ratings & Streaks for P1
	p1Win := winnerID != nil && *winnerID == p1
	p1Draw := winnerID == nil
	p1Loss := winnerID != nil && *winnerID != p1

	updateP1 := `
		UPDATE user_ratings
		SET rating = rating + $1,
		    total_battles = total_battles + 1,
		    wins = wins + CASE WHEN $2 THEN 1 ELSE 0 END,
		    losses = losses + CASE WHEN $3 THEN 1 ELSE 0 END,
		    draws = draws + CASE WHEN $4 THEN 1 ELSE 0 END,
		    win_streak = CASE WHEN $2 THEN win_streak + 1 ELSE 0 END,
		    best_win_streak = CASE WHEN $2 AND win_streak + 1 > best_win_streak THEN win_streak + 1 ELSE best_win_streak END,
		    updated_at = now()
		WHERE user_id = $5 AND exam_id = $6
	`
	_, _ = tx.Exec(ctx, updateP1, p1Delta, p1Win, p1Loss, p1Draw, p1, examID)

	// 4. Update User Ratings & Streaks for P2
	p2Win := winnerID != nil && *winnerID == p2
	p2Draw := winnerID == nil
	p2Loss := winnerID != nil && *winnerID != p2

	updateP2 := `
		UPDATE user_ratings
		SET rating = rating + $1,
		    total_battles = total_battles + 1,
		    wins = wins + CASE WHEN $2 THEN 1 ELSE 0 END,
		    losses = losses + CASE WHEN $3 THEN 1 ELSE 0 END,
		    draws = draws + CASE WHEN $4 THEN 1 ELSE 0 END,
		    win_streak = CASE WHEN $2 THEN win_streak + 1 ELSE 0 END,
		    best_win_streak = CASE WHEN $2 AND win_streak + 1 > best_win_streak THEN win_streak + 1 ELSE best_win_streak END,
		    updated_at = now()
		WHERE user_id = $5 AND exam_id = $6
	`
	_, _ = tx.Exec(ctx, updateP2, p2Delta, p2Win, p2Loss, p2Draw, p2, examID)

	// 5. Award XP (Winner: 100 XP, Draw: 50 XP, Loss: 25 XP)
	p1XP := 25
	if p1Win {
		p1XP = 100
	} else if p1Draw {
		p1XP = 50
	}

	p2XP := 25
	if p2Win {
		p2XP = 100
	} else if p2Draw {
		p2XP = 50
	}

	// Update user_xp for P1 & P2
	updateXP := `
		UPDATE user_xp
		SET total_xp = total_xp + $2,
		    current_level = 1 + CAST((total_xp + $2) / 500 AS INTEGER),
		    updated_at = now()
		WHERE user_id = $1
	`
	_, _ = tx.Exec(ctx, updateXP, p1, p1XP)
	_, _ = tx.Exec(ctx, updateXP, p2, p2XP)

	return tx.Commit(ctx)
}

func (r *pgRepository) GetBattleHistory(ctx context.Context, userID uuid.UUID, limit, offset int) ([]BattleHistoryItem, error) {
	if limit <= 0 {
		limit = 20
	}

	query := `
		SELECT 
			b.id, e.name, b.game_mode,
			CASE WHEN b.player_one_id = $1 THEN u2.name ELSE u1.name END,
			CASE WHEN b.player_one_id = $1 THEN u2.avatar_url ELSE u1.avatar_url END,
			CASE WHEN b.player_one_id = $1 THEN COALESCE(b.player_one_score, 0) ELSE COALESCE(b.player_two_score, 0) END,
			CASE WHEN b.player_one_id = $1 THEN COALESCE(b.player_two_score, 0) ELSE COALESCE(b.player_one_score, 0) END,
			CASE 
				WHEN b.winner_id = $1 THEN 'WIN'
				WHEN b.winner_id IS NULL THEN 'DRAW'
				ELSE 'LOSS'
			END,
			b.created_at
		FROM battles b
		INNER JOIN exams e ON e.id = b.exam_id
		INNER JOIN users u1 ON u1.id = b.player_one_id
		LEFT JOIN users u2 ON u2.id = b.player_two_id
		WHERE (b.player_one_id = $1 OR b.player_two_id = $1)
		  AND b.status = 'COMPLETED'
		ORDER BY b.created_at DESC
		LIMIT $2 OFFSET $3
	`
	rows, err := r.db.Query(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []BattleHistoryItem
	for rows.Next() {
		var item BattleHistoryItem
		if err := rows.Scan(
			&item.ID, &item.ExamName, &item.GameMode, &item.OpponentName, &item.OpponentAva,
			&item.YourScore, &item.TheirScore, &item.Result, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		history = append(history, item)
	}

	return history, nil
}

