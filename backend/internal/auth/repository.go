package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrUserAlreadyExists = errors.New("a user with this email already exists")
	ErrUserNotFound      = errors.New("user not found")
	ErrTokenNotFound     = errors.New("refresh token not found or revoked")
)

type UserRecord struct {
	ID                uuid.UUID
	Name              string
	Email             string
	PasswordHash      string
	ActiveExamID      *uuid.UUID
	AvatarURL         *string
	PreferredLanguage string
	XP                int
	Level             int
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type RefreshTokenRecord struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
}

type Repository interface {
	CreateUser(ctx context.Context, name, email, passwordHash, preferredLanguage string) (*UserRecord, error)
	GetUserByEmail(ctx context.Context, email string) (*UserRecord, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*UserRecord, error)
	StoreRefreshToken(ctx context.Context, userID uuid.UUID, rawToken string, expiresAt time.Time) error
	ValidateAndRevokeRefreshToken(ctx context.Context, rawToken string) (uuid.UUID, error)
	RevokeRefreshToken(ctx context.Context, rawToken string) error
}

type pgRepository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) Repository {
	return &pgRepository{db: db}
}

func (r *pgRepository) CreateUser(ctx context.Context, name, email, passwordHash, preferredLanguage string) (*UserRecord, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if preferredLanguage == "" {
		preferredLanguage = "en"
	}

	user := &UserRecord{}
	query := `
		INSERT INTO users (name, email, password_hash, preferred_language)
		VALUES ($1, $2, $3, $4)
		RETURNING id, name, email, password_hash, active_exam_id, avatar_url, preferred_language, xp, level, created_at, updated_at
	`
	err = tx.QueryRow(ctx, query, name, email, passwordHash, preferredLanguage).Scan(
		&user.ID,
		&user.Name,
		&user.Email,
		&user.PasswordHash,
		&user.ActiveExamID,
		&user.AvatarURL,
		&user.PreferredLanguage,
		&user.XP,
		&user.Level,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "uq_users_email" {
			return nil, ErrUserAlreadyExists
		}
		return nil, err
	}

	// Initialize user_xp row (write isolation)
	xpQuery := `INSERT INTO user_xp (user_id, total_xp, current_level) VALUES ($1, 0, 1)`
	if _, err := tx.Exec(ctx, xpQuery, user.ID); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return user, nil
}

func (r *pgRepository) GetUserByEmail(ctx context.Context, email string) (*UserRecord, error) {
	query := `
		SELECT id, name, email, password_hash, active_exam_id, avatar_url, preferred_language, xp, level, created_at, updated_at
		FROM users
		WHERE email = $1
	`
	user := &UserRecord{}
	err := r.db.QueryRow(ctx, query, email).Scan(
		&user.ID,
		&user.Name,
		&user.Email,
		&user.PasswordHash,
		&user.ActiveExamID,
		&user.AvatarURL,
		&user.PreferredLanguage,
		&user.XP,
		&user.Level,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return user, nil
}

func (r *pgRepository) GetUserByID(ctx context.Context, id uuid.UUID) (*UserRecord, error) {
	query := `
		SELECT id, name, email, password_hash, active_exam_id, avatar_url, preferred_language, xp, level, created_at, updated_at
		FROM users
		WHERE id = $1
	`
	user := &UserRecord{}
	err := r.db.QueryRow(ctx, query, id).Scan(
		&user.ID,
		&user.Name,
		&user.Email,
		&user.PasswordHash,
		&user.ActiveExamID,
		&user.AvatarURL,
		&user.PreferredLanguage,
		&user.XP,
		&user.Level,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return user, nil
}

func (r *pgRepository) StoreRefreshToken(ctx context.Context, userID uuid.UUID, rawToken string, expiresAt time.Time) error {
	tokenHash := hashToken(rawToken)
	query := `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
	`
	_, err := r.db.Exec(ctx, query, userID, tokenHash, expiresAt)
	return err
}

func (r *pgRepository) ValidateAndRevokeRefreshToken(ctx context.Context, rawToken string) (uuid.UUID, error) {
	tokenHash := hashToken(rawToken)

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)

	query := `
		SELECT id, user_id, expires_at, revoked_at
		FROM refresh_tokens
		WHERE token_hash = $1
		FOR UPDATE
	`
	var (
		id        uuid.UUID
		userID    uuid.UUID
		expiresAt time.Time
		revokedAt *time.Time
	)

	err = tx.QueryRow(ctx, query, tokenHash).Scan(&id, &userID, &expiresAt, &revokedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrTokenNotFound
		}
		return uuid.Nil, err
	}

	if revokedAt != nil || time.Now().After(expiresAt) {
		// If already revoked, potential token theft! Invalidate all tokens for this user.
		if revokedAt != nil {
			_, _ = tx.Exec(ctx, "UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1", userID)
			_ = tx.Commit(ctx)
		}
		return uuid.Nil, ErrTokenNotFound
	}

	// Revoke current token upon rotation
	_, err = tx.Exec(ctx, "UPDATE refresh_tokens SET revoked_at = now() WHERE id = $1", id)
	if err != nil {
		return uuid.Nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}

	return userID, nil
}

func (r *pgRepository) RevokeRefreshToken(ctx context.Context, rawToken string) error {
	tokenHash := hashToken(rawToken)
	query := `UPDATE refresh_tokens SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`
	_, err := r.db.Exec(ctx, query, tokenHash)
	return err
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
