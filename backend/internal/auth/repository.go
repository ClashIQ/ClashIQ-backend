package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrUserAlreadyExists   = errors.New("a user with this email already exists")
	ErrPhoneAlreadyExists  = errors.New("a user with this phone number already exists")
	ErrUserNotFound        = errors.New("user not found")
	ErrTokenNotFound       = errors.New("refresh token not found or revoked")
	ErrOTPNotFound         = errors.New("no active verification code found or code has expired")
	ErrOTPCooldownActive   = errors.New("please wait before requesting another verification code")
	ErrOTPAttemptsExceeded = errors.New("maximum verification attempts exceeded; please request a new code")
	ErrInvalidOTP          = errors.New("invalid verification code")
)

type UserRecord struct {
	ID                uuid.UUID
	Name              string
	Email             *string
	Phone             *string
	PasswordHash      *string
	GoogleID          *string
	IsEmailVerified   bool
	IsPhoneVerified   bool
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

type OTPRecord struct {
	ID         uuid.UUID
	Identifier string
	OTPHash    string
	Purpose    string
	Attempts   int
	ExpiresAt  time.Time
	ConsumedAt *time.Time
	CreatedAt  time.Time
}

type CreateUserParams struct {
	Name              string
	Email             *string
	Phone             *string
	PasswordHash      *string
	GoogleID          *string
	AvatarURL         *string
	IsEmailVerified   bool
	IsPhoneVerified   bool
	PreferredLanguage string
}

type Repository interface {
	CreateUser(ctx context.Context, params CreateUserParams) (*UserRecord, error)
	GetUserByEmail(ctx context.Context, email string) (*UserRecord, error)
	GetUserByPhone(ctx context.Context, phone string) (*UserRecord, error)
	GetUserByGoogleID(ctx context.Context, googleID string) (*UserRecord, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*UserRecord, error)
	UpdateUserGoogleID(ctx context.Context, userID uuid.UUID, googleID string, avatarURL *string) (*UserRecord, error)
	SetEmailVerified(ctx context.Context, email string) error
	SetPhoneVerified(ctx context.Context, phone string) error

	StoreRefreshToken(ctx context.Context, userID uuid.UUID, rawToken string, expiresAt time.Time) error
	ValidateAndRevokeRefreshToken(ctx context.Context, rawToken string) (uuid.UUID, error)
	RevokeRefreshToken(ctx context.Context, rawToken string) error

	// OTP Persistence
	SaveOTP(ctx context.Context, identifier, otpHash, purpose string, expiresAt time.Time) error
	GetLatestActiveOTP(ctx context.Context, identifier, purpose string) (*OTPRecord, error)
	IncrementOTPAttempts(ctx context.Context, otpID uuid.UUID) error
	ConsumeOTP(ctx context.Context, otpID uuid.UUID) error
	CheckCooldown(ctx context.Context, identifier, purpose string, cooldown time.Duration) (bool, error)
}

type pgRepository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) Repository {
	return &pgRepository{db: db}
}

const userColumns = `
	id, name, email, phone, password_hash, google_id, is_email_verified, is_phone_verified,
	active_exam_id, avatar_url, preferred_language, xp, level, created_at, updated_at
`

func scanUserRow(row pgx.Row) (*UserRecord, error) {
	u := &UserRecord{}
	err := row.Scan(
		&u.ID,
		&u.Name,
		&u.Email,
		&u.Phone,
		&u.PasswordHash,
		&u.GoogleID,
		&u.IsEmailVerified,
		&u.IsPhoneVerified,
		&u.ActiveExamID,
		&u.AvatarURL,
		&u.PreferredLanguage,
		&u.XP,
		&u.Level,
		&u.CreatedAt,
		&u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return u, nil
}

func (r *pgRepository) CreateUser(ctx context.Context, params CreateUserParams) (*UserRecord, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if params.PreferredLanguage == "" {
		params.PreferredLanguage = "en"
	}

	query := fmt.Sprintf(`
		INSERT INTO users (
			name, email, phone, password_hash, google_id, avatar_url,
			is_email_verified, is_phone_verified, preferred_language
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING %s
	`, userColumns)

	row := tx.QueryRow(ctx, query,
		params.Name,
		params.Email,
		params.Phone,
		params.PasswordHash,
		params.GoogleID,
		params.AvatarURL,
		params.IsEmailVerified,
		params.IsPhoneVerified,
		params.PreferredLanguage,
	)

	user, err := scanUserRow(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "uq_users_email" || pgErr.ConstraintName == "users_email_key" {
				return nil, ErrUserAlreadyExists
			}
			if pgErr.ConstraintName == "users_phone_key" {
				return nil, ErrPhoneAlreadyExists
			}
			return nil, ErrUserAlreadyExists
		}
		return nil, err
	}

	// Initialize user_xp row
	xpQuery := `INSERT INTO user_xp (user_id, total_xp, current_level) VALUES ($1, 0, 1) ON CONFLICT DO NOTHING`
	if _, err := tx.Exec(ctx, xpQuery, user.ID); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return user, nil
}

func (r *pgRepository) GetUserByEmail(ctx context.Context, email string) (*UserRecord, error) {
	query := fmt.Sprintf(`SELECT %s FROM users WHERE email = $1`, userColumns)
	return scanUserRow(r.db.QueryRow(ctx, query, email))
}

func (r *pgRepository) GetUserByPhone(ctx context.Context, phone string) (*UserRecord, error) {
	query := fmt.Sprintf(`SELECT %s FROM users WHERE phone = $1`, userColumns)
	return scanUserRow(r.db.QueryRow(ctx, query, phone))
}

func (r *pgRepository) GetUserByGoogleID(ctx context.Context, googleID string) (*UserRecord, error) {
	query := fmt.Sprintf(`SELECT %s FROM users WHERE google_id = $1`, userColumns)
	return scanUserRow(r.db.QueryRow(ctx, query, googleID))
}

func (r *pgRepository) GetUserByID(ctx context.Context, id uuid.UUID) (*UserRecord, error) {
	query := fmt.Sprintf(`SELECT %s FROM users WHERE id = $1`, userColumns)
	return scanUserRow(r.db.QueryRow(ctx, query, id))
}

func (r *pgRepository) UpdateUserGoogleID(ctx context.Context, userID uuid.UUID, googleID string, avatarURL *string) (*UserRecord, error) {
	query := fmt.Sprintf(`
		UPDATE users
		SET google_id = $2,
		    is_email_verified = TRUE,
		    avatar_url = COALESCE(avatar_url, $3),
		    updated_at = now()
		WHERE id = $1
		RETURNING %s
	`, userColumns)

	return scanUserRow(r.db.QueryRow(ctx, query, userID, googleID, avatarURL))
}

func (r *pgRepository) SetEmailVerified(ctx context.Context, email string) error {
	query := `UPDATE users SET is_email_verified = TRUE, updated_at = now() WHERE email = $1`
	res, err := r.db.Exec(ctx, query, email)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (r *pgRepository) SetPhoneVerified(ctx context.Context, phone string) error {
	query := `UPDATE users SET is_phone_verified = TRUE, updated_at = now() WHERE phone = $1`
	res, err := r.db.Exec(ctx, query, phone)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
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
		if revokedAt != nil {
			_, _ = tx.Exec(ctx, "UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1", userID)
			_ = tx.Commit(ctx)
		}
		return uuid.Nil, ErrTokenNotFound
	}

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

// OTP Database Operations

func (r *pgRepository) SaveOTP(ctx context.Context, identifier, otpHash, purpose string, expiresAt time.Time) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Invalidate any prior active OTPs for this identifier and purpose
	invalidateQuery := `
		UPDATE otp_verifications
		SET consumed_at = now()
		WHERE identifier = $1 AND purpose = $2 AND consumed_at IS NULL
	`
	if _, err := tx.Exec(ctx, invalidateQuery, identifier, purpose); err != nil {
		return err
	}

	query := `
		INSERT INTO otp_verifications (identifier, otp_hash, purpose, expires_at)
		VALUES ($1, $2, $3, $4)
	`
	if _, err := tx.Exec(ctx, query, identifier, otpHash, purpose, expiresAt); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *pgRepository) GetLatestActiveOTP(ctx context.Context, identifier, purpose string) (*OTPRecord, error) {
	query := `
		SELECT id, identifier, otp_hash, purpose, attempts, expires_at, consumed_at, created_at
		FROM otp_verifications
		WHERE identifier = $1 AND purpose = $2 AND consumed_at IS NULL AND expires_at > now()
		ORDER BY created_at DESC
		LIMIT 1
	`
	otp := &OTPRecord{}
	err := r.db.QueryRow(ctx, query, identifier, purpose).Scan(
		&otp.ID,
		&otp.Identifier,
		&otp.OTPHash,
		&otp.Purpose,
		&otp.Attempts,
		&otp.ExpiresAt,
		&otp.ConsumedAt,
		&otp.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrOTPNotFound
		}
		return nil, err
	}
	return otp, nil
}

func (r *pgRepository) IncrementOTPAttempts(ctx context.Context, otpID uuid.UUID) error {
	query := `UPDATE otp_verifications SET attempts = attempts + 1 WHERE id = $1`
	_, err := r.db.Exec(ctx, query, otpID)
	return err
}

func (r *pgRepository) ConsumeOTP(ctx context.Context, otpID uuid.UUID) error {
	query := `UPDATE otp_verifications SET consumed_at = now() WHERE id = $1`
	_, err := r.db.Exec(ctx, query, otpID)
	return err
}

func (r *pgRepository) CheckCooldown(ctx context.Context, identifier, purpose string, cooldown time.Duration) (bool, error) {
	query := `
		SELECT EXISTS (
			SELECT 1 FROM otp_verifications
			WHERE identifier = $1 AND purpose = $2 AND created_at > now() - ($3 * INTERVAL '1 millisecond')
		)
	`
	var onCooldown bool
	err := r.db.QueryRow(ctx, query, identifier, purpose, cooldown.Milliseconds()).Scan(&onCooldown)
	if err != nil {
		return false, err
	}
	return onCooldown, nil
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
