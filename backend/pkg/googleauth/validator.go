package googleauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	ErrInvalidGoogleToken = errors.New("invalid or expired google id token")
	ErrInvalidAudience    = errors.New("google token audience mismatch")
	ErrEmailNotVerified   = errors.New("google email is not verified")
)

type GoogleClaims struct {
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified string `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
	Aud           string `json:"aud"`
	Azp           string `json:"azp"` // Authorized party (specific client ID for mobile / web caller)
	Iss           string `json:"iss"`
	Exp           string `json:"exp"`
}

type Validator interface {
	ValidateToken(ctx context.Context, idToken string) (*GoogleClaims, error)
}

type HTTPValidator struct {
	allowedClientIDs []string
	httpClient       *http.Client
}

// NewValidator creates a Google ID token validator supporting multiple platforms (Web, Android, iOS).
func NewValidator(allowedClientIDs ...string) Validator {
	var clean []string
	for _, id := range allowedClientIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed != "" {
			clean = append(clean, trimmed)
		}
	}
	return &HTTPValidator{
		allowedClientIDs: clean,
		httpClient:       &http.Client{Timeout: 10 * time.Second},
	}
}

func (v *HTTPValidator) ValidateToken(ctx context.Context, idToken string) (*GoogleClaims, error) {
	idToken = strings.TrimSpace(idToken)
	if idToken == "" {
		return nil, ErrInvalidGoogleToken
	}

	// Tokeninfo URL
	endpoint := fmt.Sprintf("https://oauth2.googleapis.com/tokeninfo?id_token=%s", url.QueryEscape(idToken))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create google token request: %w", err)
	}

	resp, err := v.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to verify google token: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, ErrInvalidGoogleToken
	}

	var claims GoogleClaims
	if err := json.NewDecoder(resp.Body).Decode(&claims); err != nil {
		return nil, fmt.Errorf("failed to parse google token response: %w", err)
	}

	// Validate Issuer
	if claims.Iss != "accounts.google.com" && claims.Iss != "https://accounts.google.com" {
		return nil, ErrInvalidGoogleToken
	}

	// Validate Audience or Authorized Party if client IDs are configured
	// Supports Web client ID as serverClientId, as well as Android and iOS native client IDs
	if len(v.allowedClientIDs) > 0 {
		matched := false
		for _, clientID := range v.allowedClientIDs {
			if claims.Aud == clientID || claims.Azp == clientID {
				matched = true
				break
			}
		}
		if !matched {
			return nil, ErrInvalidAudience
		}
	}

	if claims.Sub == "" || claims.Email == "" {
		return nil, ErrInvalidGoogleToken
	}

	return &claims, nil
}
