package jwt

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestJWTGenerationAndValidation(t *testing.T) {
	secret := "test-secret-key-12345678901234567890"
	issuer := "test-issuer"
	accessExpiry := 15 * time.Minute
	refreshExpiry := 24 * time.Hour

	manager := NewManager(secret, issuer, accessExpiry, refreshExpiry)

	userID := uuid.New()
	email := "aspirant@examarena.com"

	tokenStr, expiresAt, err := manager.GenerateAccessToken(userID, email)
	if err != nil {
		t.Fatalf("Failed to generate access token: %v", err)
	}

	if len(tokenStr) == 0 {
		t.Fatal("Token string is empty")
	}

	if time.Until(expiresAt) <= 0 {
		t.Errorf("Expected expiresAt to be in the future")
	}

	claims, err := manager.ValidateAccessToken(tokenStr)
	if err != nil {
		t.Fatalf("Failed to validate access token: %v", err)
	}

	if claims.UserID != userID {
		t.Errorf("Expected userID %s, got %s", userID, claims.UserID)
	}

	if claims.Email != email {
		t.Errorf("Expected email %s, got %s", email, claims.Email)
	}
}

func TestJWTInvalidSecret(t *testing.T) {
	manager1 := NewManager("secret-one-12345678901234567890", "issuer", 15*time.Minute, 24*time.Hour)
	manager2 := NewManager("secret-two-12345678901234567890", "issuer", 15*time.Minute, 24*time.Hour)

	userID := uuid.New()
	tokenStr, _, err := manager1.GenerateAccessToken(userID, "user@test.com")
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	_, err = manager2.ValidateAccessToken(tokenStr)
	if err == nil {
		t.Errorf("Expected validation failure when token signed with different secret")
	}
}

func TestJWTExpiredToken(t *testing.T) {
	manager := NewManager("secret-key-12345678901234567890", "issuer", -1*time.Minute, 24*time.Hour)

	userID := uuid.New()
	tokenStr, _, err := manager.GenerateAccessToken(userID, "user@test.com")
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	_, err = manager.ValidateAccessToken(tokenStr)
	if err == nil {
		t.Errorf("Expected error for expired token, got nil")
	}
}

