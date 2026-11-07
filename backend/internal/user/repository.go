package user

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrUserNotFound = errors.New("user not found")
	ErrExamNotFound = errors.New("selected exam does not exist or is inactive")
)

type Repository interface {
	GetProfile(ctx context.Context, userID uuid.UUID) (*ProfileResponse, error)
	UpdateProfile(ctx context.Context, userID uuid.UUID, req UpdateProfileRequest) (*ProfileResponse, error)
	SwitchActiveExam(ctx context.Context, userID, examID uuid.UUID) (*SwitchExamResponse, error)
}

type pgRepository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) Repository {
	return &pgRepository{db: db}
}

func (r *pgRepository) GetProfile(ctx context.Context, userID uuid.UUID) (*ProfileResponse, error) {
	query := `
		SELECT 
			u.id, u.name, u.email, u.phone, u.is_email_verified, u.is_phone_verified,
			u.avatar_url, u.preferred_language, u.xp, u.level,
			e.id, e.name, e.category,
			COALESCE(ur.rating, 1200), COALESCE(ur.win_streak, 0)
		FROM users u
		LEFT JOIN exams e ON u.active_exam_id = e.id AND e.status = 'ACTIVE'
		LEFT JOIN user_ratings ur ON ur.user_id = u.id AND ur.exam_id = e.id
		WHERE u.id = $1
	`
	res := &ProfileResponse{}
	var (
		examID       *uuid.UUID
		examName     *string
		examCategory *string
		rating       int
		winStreak    int
	)

	err := r.db.QueryRow(ctx, query, userID).Scan(
		&res.ID,
		&res.Name,
		&res.Email,
		&res.Phone,
		&res.IsEmailVerified,
		&res.IsPhoneVerified,
		&res.AvatarURL,
		&res.PreferredLanguage,
		&res.XP,
		&res.Level,
		&examID,
		&examName,
		&examCategory,
		&rating,
		&winStreak,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	if examID != nil && examName != nil {
		res.ActiveExam = &ExamOverview{
			ID:         *examID,
			Name:       *examName,
			Category:   *examCategory,
			UserRating: rating,
			WinStreak:  winStreak,
		}
	}

	return res, nil
}

func (r *pgRepository) UpdateProfile(ctx context.Context, userID uuid.UUID, req UpdateProfileRequest) (*ProfileResponse, error) {
	query := `
		UPDATE users
		SET 
			name = COALESCE($2, name),
			avatar_url = COALESCE($3, avatar_url),
			preferred_language = COALESCE($4, preferred_language),
			updated_at = now()
		WHERE id = $1
	`
	_, err := r.db.Exec(ctx, query, userID, req.Name, req.AvatarURL, req.PreferredLanguage)
	if err != nil {
		return nil, err
	}

	return r.GetProfile(ctx, userID)
}

func (r *pgRepository) SwitchActiveExam(ctx context.Context, userID, examID uuid.UUID) (*SwitchExamResponse, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// 1. Verify exam exists and is active
	var examName string
	checkExamQuery := `SELECT name FROM exams WHERE id = $1 AND status = 'ACTIVE'`
	err = tx.QueryRow(ctx, checkExamQuery, examID).Scan(&examName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrExamNotFound
		}
		return nil, err
	}

	// 2. Update users active_exam_id
	updateUserQuery := `UPDATE users SET active_exam_id = $1, updated_at = now() WHERE id = $2`
	_, err = tx.Exec(ctx, updateUserQuery, examID, userID)
	if err != nil {
		return nil, err
	}

	// 3. Ensure user_ratings row exists for this exam (preserve rating if previously played)
	upsertRatingQuery := `
		INSERT INTO user_ratings (user_id, exam_id, rating, total_battles, wins, losses, draws)
		VALUES ($1, $2, 1200, 0, 0, 0, 0)
		ON CONFLICT (user_id, exam_id) DO UPDATE SET updated_at = now()
		RETURNING rating
	`
	var currentRating int
	err = tx.QueryRow(ctx, upsertRatingQuery, userID, examID).Scan(&currentRating)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &SwitchExamResponse{
		ActiveExamID: examID,
		ExamName:     examName,
		Rating:       currentRating,
		Message:      "Active exam successfully changed. Matchmaking queues refreshed.",
	}, nil
}

