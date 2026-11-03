package auth

import (
	"context"
	"testing"
	"time"

	"github.com/examarena/backend/pkg/jwt"
	"github.com/google/uuid"
)

type mockAuthRepo struct {
	users        map[string]*UserRecord
	refreshStore map[string]uuid.UUID
}

func newMockAuthRepo() *mockAuthRepo {
	return &mockAuthRepo{
		users:        make(map[string]*UserRecord),
		refreshStore: make(map[string]uuid.UUID),
	}
}

func (m *mockAuthRepo) CreateUser(ctx context.Context, name, email, passwordHash, preferredLanguage string) (*UserRecord, error) {
	if _, exists := m.users[email]; exists {
		return nil, ErrUserAlreadyExists
	}
	u := &UserRecord{
		ID:                uuid.New(),
		Name:              name,
		Email:             email,
		PasswordHash:      passwordHash,
		PreferredLanguage: preferredLanguage,
		XP:                0,
		Level:             1,
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
	}
	m.users[email] = u
	return u, nil
}

func (m *mockAuthRepo) GetUserByEmail(ctx context.Context, email string) (*UserRecord, error) {
	u, exists := m.users[email]
	if !exists {
		return nil, ErrUserNotFound
	}
	return u, nil
}

func (m *mockAuthRepo) GetUserByID(ctx context.Context, id uuid.UUID) (*UserRecord, error) {
	for _, u := range m.users {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, ErrUserNotFound
}

func (m *mockAuthRepo) StoreRefreshToken(ctx context.Context, userID uuid.UUID, rawToken string, expiresAt time.Time) error {
	m.refreshStore[rawToken] = userID
	return nil
}

func (m *mockAuthRepo) ValidateAndRevokeRefreshToken(ctx context.Context, rawToken string) (uuid.UUID, error) {
	uid, exists := m.refreshStore[rawToken]
	if !exists {
		return uuid.Nil, ErrTokenNotFound
	}
	delete(m.refreshStore, rawToken)
	return uid, nil
}

func (m *mockAuthRepo) RevokeRefreshToken(ctx context.Context, rawToken string) error {
	delete(m.refreshStore, rawToken)
	return nil
}

func TestAuthRegisterAndLoginFlow(t *testing.T) {
	repo := newMockAuthRepo()
	jwtMgr := jwt.NewManager("secret-key-12345678901234567890", "test", 15*time.Minute, 7*24*time.Hour)
	svc := NewService(repo, jwtMgr, 7*24*time.Hour)

	ctx := context.Background()

	// 1. Register
	regRes, err := svc.Register(ctx, RegisterRequest{
		Name:              "Rohan Sharma",
		Email:             "rohan@example.com",
		Password:          "SecurePass123!",
		PreferredLanguage: "en",
	})
	if err != nil {
		t.Fatalf("Registration failed: %v", err)
	}
	if regRes.User.Email != "rohan@example.com" {
		t.Errorf("Expected email rohan@example.com, got %s", regRes.User.Email)
	}
	if regRes.Tokens.AccessToken == "" || regRes.Tokens.RefreshToken == "" {
		t.Errorf("Expected both access and refresh tokens")
	}

	// 2. Duplicate registration should fail
	_, err = svc.Register(ctx, RegisterRequest{
		Name:     "Duplicate",
		Email:    "ROHAN@EXAMPLE.COM", // tests case normalization
		Password: "SecurePass123!",
	})
	if err == nil {
		t.Errorf("Expected duplicate email registration to fail")
	}

	// 3. Login with correct password
	loginRes, err := svc.Login(ctx, LoginRequest{
		Email:    "rohan@example.com",
		Password: "SecurePass123!",
	})
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if loginRes.User.ID != regRes.User.ID {
		t.Errorf("Expected user ID to match")
	}

	// 4. Login with incorrect password
	_, err = svc.Login(ctx, LoginRequest{
		Email:    "rohan@example.com",
		Password: "WrongPassword!",
	})
	if err == nil {
		t.Errorf("Expected login with wrong password to fail")
	}

	// 5. Token Refresh
	refreshRes, err := svc.Refresh(ctx, RefreshRequest{
		RefreshToken: loginRes.Tokens.RefreshToken,
	})
	if err != nil {
		t.Fatalf("Token refresh failed: %v", err)
	}
	if refreshRes.AccessToken == "" || refreshRes.RefreshToken == "" {
		t.Errorf("Expected rotated access and refresh tokens")
	}
}
