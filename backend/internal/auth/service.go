package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/examarena/backend/pkg/hash"
	"github.com/examarena/backend/pkg/jwt"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrWeakPassword       = errors.New("password must be at least 8 characters long")
	ErrInvalidEmail       = errors.New("invalid email address format")
)

type Service interface {
	Register(ctx context.Context, req RegisterRequest) (*AuthResponse, error)
	Login(ctx context.Context, req LoginRequest) (*AuthResponse, error)
	Refresh(ctx context.Context, req RefreshRequest) (*TokensDTO, error)
	Logout(ctx context.Context, req LogoutRequest) error
}

type authService struct {
	repo          Repository
	jwtManager    *jwt.Manager
	refreshExpiry time.Duration
}

func NewService(repo Repository, jwtManager *jwt.Manager, refreshExpiry time.Duration) Service {
	return &authService{
		repo:          repo,
		jwtManager:    jwtManager,
		refreshExpiry: refreshExpiry,
	}
}

func (s *authService) Register(ctx context.Context, req RegisterRequest) (*AuthResponse, error) {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if !strings.Contains(req.Email, "@") || len(req.Email) < 5 {
		return nil, ErrInvalidEmail
	}

	if len(req.Password) < 8 {
		return nil, ErrWeakPassword
	}

	passwordHash, err := hash.GenerateFromPassword(req.Password)
	if err != nil {
		return nil, err
	}

	user, err := s.repo.CreateUser(ctx, req.Name, req.Email, passwordHash, req.PreferredLanguage)
	if err != nil {
		return nil, err
	}

	accessToken, expiresAt, err := s.jwtManager.GenerateAccessToken(user.ID, user.Email)
	if err != nil {
		return nil, err
	}

	rawRefreshToken, err := generateSecureRandomToken(32)
	if err != nil {
		return nil, err
	}

	refreshExpiresAt := time.Now().Add(s.refreshExpiry)
	if err := s.repo.StoreRefreshToken(ctx, user.ID, rawRefreshToken, refreshExpiresAt); err != nil {
		return nil, err
	}

	return &AuthResponse{
		User: UserDTO{
			ID:                user.ID,
			Name:              user.Name,
			Email:             user.Email,
			ActiveExamID:      user.ActiveExamID,
			AvatarURL:         user.AvatarURL,
			PreferredLanguage: user.PreferredLanguage,
			XP:                user.XP,
			Level:             user.Level,
		},
		Tokens: TokensDTO{
			AccessToken:  accessToken,
			RefreshToken: rawRefreshToken,
			ExpiresIn:    int(time.Until(expiresAt).Seconds()),
		},
	}, nil
}

func (s *authService) Login(ctx context.Context, req LoginRequest) (*AuthResponse, error) {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	user, err := s.repo.GetUserByEmail(ctx, req.Email)
	if err != nil {
		return nil, ErrInvalidCredentials
	}

	match, err := hash.ComparePasswordAndHash(req.Password, user.PasswordHash)
	if err != nil || !match {
		return nil, ErrInvalidCredentials
	}

	accessToken, expiresAt, err := s.jwtManager.GenerateAccessToken(user.ID, user.Email)
	if err != nil {
		return nil, err
	}

	rawRefreshToken, err := generateSecureRandomToken(32)
	if err != nil {
		return nil, err
	}

	refreshExpiresAt := time.Now().Add(s.refreshExpiry)
	if err := s.repo.StoreRefreshToken(ctx, user.ID, rawRefreshToken, refreshExpiresAt); err != nil {
		return nil, err
	}

	return &AuthResponse{
		User: UserDTO{
			ID:                user.ID,
			Name:              user.Name,
			Email:             user.Email,
			ActiveExamID:      user.ActiveExamID,
			AvatarURL:         user.AvatarURL,
			PreferredLanguage: user.PreferredLanguage,
			XP:                user.XP,
			Level:             user.Level,
		},
		Tokens: TokensDTO{
			AccessToken:  accessToken,
			RefreshToken: rawRefreshToken,
			ExpiresIn:    int(time.Until(expiresAt).Seconds()),
		},
	}, nil
}

func (s *authService) Refresh(ctx context.Context, req RefreshRequest) (*TokensDTO, error) {
	userID, err := s.repo.ValidateAndRevokeRefreshToken(ctx, req.RefreshToken)
	if err != nil {
		return nil, ErrTokenNotFound
	}

	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, ErrUserNotFound
	}

	newAccessToken, expiresAt, err := s.jwtManager.GenerateAccessToken(user.ID, user.Email)
	if err != nil {
		return nil, err
	}

	newRefreshToken, err := generateSecureRandomToken(32)
	if err != nil {
		return nil, err
	}

	refreshExpiresAt := time.Now().Add(s.refreshExpiry)
	if err := s.repo.StoreRefreshToken(ctx, user.ID, newRefreshToken, refreshExpiresAt); err != nil {
		return nil, err
	}

	return &TokensDTO{
		AccessToken:  newAccessToken,
		RefreshToken: newRefreshToken,
		ExpiresIn:    int(time.Until(expiresAt).Seconds()),
	}, nil
}

func (s *authService) Logout(ctx context.Context, req LogoutRequest) error {
	return s.repo.RevokeRefreshToken(ctx, req.RefreshToken)
}

func generateSecureRandomToken(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

