package auth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/examarena/backend/pkg/googleauth"
	"github.com/examarena/backend/pkg/jwt"
	"github.com/google/uuid"
)

type mockAuthRepo struct {
	mu           sync.Mutex
	users        map[string]*UserRecord // keyed by email, phone, or google_id
	userByID     map[uuid.UUID]*UserRecord
	refreshStore map[string]uuid.UUID
	otps         []*OTPRecord
}

func newMockAuthRepo() *mockAuthRepo {
	return &mockAuthRepo{
		users:        make(map[string]*UserRecord),
		userByID:     make(map[uuid.UUID]*UserRecord),
		refreshStore: make(map[string]uuid.UUID),
		otps:         make([]*OTPRecord, 0),
	}
}

func (m *mockAuthRepo) CreateUser(ctx context.Context, params CreateUserParams) (*UserRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if params.Email != nil && *params.Email != "" {
		if _, exists := m.users[*params.Email]; exists {
			return nil, ErrUserAlreadyExists
		}
	}
	if params.Phone != nil && *params.Phone != "" {
		if _, exists := m.users[*params.Phone]; exists {
			return nil, ErrPhoneAlreadyExists
		}
	}
	if params.GoogleID != nil && *params.GoogleID != "" {
		if _, exists := m.users[*params.GoogleID]; exists {
			return nil, ErrUserAlreadyExists
		}
	}

	u := &UserRecord{
		ID:                uuid.New(),
		Name:              params.Name,
		Email:             params.Email,
		Phone:             params.Phone,
		PasswordHash:      params.PasswordHash,
		GoogleID:          params.GoogleID,
		AvatarURL:         params.AvatarURL,
		IsEmailVerified:   params.IsEmailVerified,
		IsPhoneVerified:   params.IsPhoneVerified,
		PreferredLanguage: params.PreferredLanguage,
		XP:                0,
		Level:             1,
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
	}

	if params.Email != nil && *params.Email != "" {
		m.users[*params.Email] = u
	}
	if params.Phone != nil && *params.Phone != "" {
		m.users[*params.Phone] = u
	}
	if params.GoogleID != nil && *params.GoogleID != "" {
		m.users[*params.GoogleID] = u
	}
	m.userByID[u.ID] = u

	return u, nil
}

func (m *mockAuthRepo) GetUserByEmail(ctx context.Context, email string) (*UserRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, exists := m.users[email]
	if !exists {
		return nil, ErrUserNotFound
	}
	return u, nil
}

func (m *mockAuthRepo) GetUserByPhone(ctx context.Context, phone string) (*UserRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, exists := m.users[phone]
	if !exists {
		return nil, ErrUserNotFound
	}
	return u, nil
}

func (m *mockAuthRepo) GetUserByGoogleID(ctx context.Context, googleID string) (*UserRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, exists := m.users[googleID]
	if !exists {
		return nil, ErrUserNotFound
	}
	return u, nil
}

func (m *mockAuthRepo) GetUserByID(ctx context.Context, id uuid.UUID) (*UserRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, exists := m.userByID[id]
	if !exists {
		return nil, ErrUserNotFound
	}
	return u, nil
}

func (m *mockAuthRepo) UpdateUserGoogleID(ctx context.Context, userID uuid.UUID, googleID string, avatarURL *string) (*UserRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, exists := m.userByID[userID]
	if !exists {
		return nil, ErrUserNotFound
	}
	u.GoogleID = &googleID
	u.IsEmailVerified = true
	if avatarURL != nil {
		u.AvatarURL = avatarURL
	}
	m.users[googleID] = u
	return u, nil
}

func (m *mockAuthRepo) SetEmailVerified(ctx context.Context, email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, exists := m.users[email]
	if !exists {
		return ErrUserNotFound
	}
	u.IsEmailVerified = true
	return nil
}

func (m *mockAuthRepo) SetPhoneVerified(ctx context.Context, phone string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, exists := m.users[phone]
	if !exists {
		return ErrUserNotFound
	}
	u.IsPhoneVerified = true
	return nil
}

func (m *mockAuthRepo) StoreRefreshToken(ctx context.Context, userID uuid.UUID, rawToken string, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshStore[rawToken] = userID
	return nil
}

func (m *mockAuthRepo) ValidateAndRevokeRefreshToken(ctx context.Context, rawToken string) (uuid.UUID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	uid, exists := m.refreshStore[rawToken]
	if !exists {
		return uuid.Nil, ErrTokenNotFound
	}
	delete(m.refreshStore, rawToken)
	return uid, nil
}

func (m *mockAuthRepo) RevokeRefreshToken(ctx context.Context, rawToken string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.refreshStore, rawToken)
	return nil
}

func (m *mockAuthRepo) SaveOTP(ctx context.Context, identifier, otpHash, purpose string, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Invalidate any prior unconsumed OTPs for same identifier and purpose
	now := time.Now()
	for _, o := range m.otps {
		if o.Identifier == identifier && o.Purpose == purpose && o.ConsumedAt == nil {
			o.ConsumedAt = &now
		}
	}

	m.otps = append(m.otps, &OTPRecord{
		ID:         uuid.New(),
		Identifier: identifier,
		OTPHash:    otpHash,
		Purpose:    purpose,
		Attempts:   0,
		ExpiresAt:  expiresAt,
		CreatedAt:  now,
	})
	return nil
}

func (m *mockAuthRepo) GetLatestActiveOTP(ctx context.Context, identifier, purpose string) (*OTPRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := len(m.otps) - 1; i >= 0; i-- {
		o := m.otps[i]
		if o.Identifier == identifier && o.Purpose == purpose && o.ConsumedAt == nil && time.Now().Before(o.ExpiresAt) {
			return o, nil
		}
	}
	return nil, ErrOTPNotFound
}

func (m *mockAuthRepo) IncrementOTPAttempts(ctx context.Context, otpID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, o := range m.otps {
		if o.ID == otpID {
			o.Attempts++
			return nil
		}
	}
	return nil
}

func (m *mockAuthRepo) ConsumeOTP(ctx context.Context, otpID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, o := range m.otps {
		if o.ID == otpID {
			now := time.Now()
			o.ConsumedAt = &now
			return nil
		}
	}
	return nil
}

func (m *mockAuthRepo) CheckCooldown(ctx context.Context, identifier, purpose string, cooldown time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cutoff := time.Now().Add(-cooldown)
	for i := len(m.otps) - 1; i >= 0; i-- {
		o := m.otps[i]
		if o.Identifier == identifier && o.Purpose == purpose && o.CreatedAt.After(cutoff) {
			return true, nil
		}
	}
	return false, nil
}

type capturedNotifier struct {
	mu           sync.Mutex
	lastEmail    string
	lastEmailOTP string
	lastPhone    string
	lastPhoneOTP string
}

func (c *capturedNotifier) SendEmail(ctx context.Context, to, subject, htmlBody, textBody string) error {
	return nil
}

func (c *capturedNotifier) SendOTP(ctx context.Context, to, otp, purpose string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if strings.Contains(to, "@") {
		c.lastEmail = to
		c.lastEmailOTP = otp
	} else {
		c.lastPhone = to
		c.lastPhoneOTP = otp
	}
	return nil
}

func (c *capturedNotifier) SendSMS(ctx context.Context, toPhone, message string) error {
	return nil
}

type mockGoogleValidator struct {
	claims *googleauth.GoogleClaims
	err    error
}

func (m *mockGoogleValidator) ValidateToken(ctx context.Context, idToken string) (*googleauth.GoogleClaims, error) {
	if m.err != nil {
		return nil, m.err
	}
	if idToken == "invalid-google-token" {
		return nil, googleauth.ErrInvalidGoogleToken
	}
	return m.claims, nil
}

// -----------------------------------------------------------------------------
// Tests
// -----------------------------------------------------------------------------

func setupTestService() (Service, *mockAuthRepo, *capturedNotifier, *mockGoogleValidator) {
	repo := newMockAuthRepo()
	notifier := &capturedNotifier{}
	jwtMgr := jwt.NewManager("secret-key-12345678901234567890", "test", 15*time.Minute, 7*24*time.Hour)
	googleVal := &mockGoogleValidator{
		claims: &googleauth.GoogleClaims{
			Sub:           "google-sub-12345",
			Email:         "googleuser@example.com",
			EmailVerified: "true",
			Name:          "Google User",
			Picture:       "https://lh3.googleusercontent.com/avatar.jpg",
		},
	}

	svc := NewService(ServiceConfig{
		Repo:            repo,
		JWTManager:      jwtMgr,
		EmailSender:     notifier,
		SMSSender:       notifier,
		GoogleValidator: googleVal,
		RefreshExpiry:   7 * 24 * time.Hour,
		OTPExpiry:       10 * time.Minute,
		OTPCooldown:     100 * time.Millisecond, // short for testing
		EnableDevOTP:    true,
		TestBypassOTP:   "123456",
	})

	return svc, repo, notifier, googleVal
}

func TestAuthRegisterAndLoginFlow(t *testing.T) {
	svc, _, _, _ := setupTestService()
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
	if *regRes.User.Email != "rohan@example.com" {
		t.Errorf("Expected email rohan@example.com, got %s", *regRes.User.Email)
	}
	if regRes.Tokens.AccessToken == "" || regRes.Tokens.RefreshToken == "" {
		t.Errorf("Expected both access and refresh tokens")
	}

	// 2. Duplicate registration should fail
	_, err = svc.Register(ctx, RegisterRequest{
		Name:     "Duplicate",
		Email:    "ROHAN@EXAMPLE.COM",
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

func TestEmailOTPVerification(t *testing.T) {
	svc, repo, notifier, _ := setupTestService()
	ctx := context.Background()

	// Register a user
	regRes, err := svc.Register(ctx, RegisterRequest{
		Name:     "Aarav Patel",
		Email:    "aarav@example.com",
		Password: "Password123!",
	})
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if regRes.User.IsEmailVerified {
		t.Fatalf("Expected newly registered user to not be verified yet")
	}

	// Wait slightly for cooldown
	time.Sleep(150 * time.Millisecond)

	// Send Email OTP
	emailResp, err := svc.SendEmailOTP(ctx, "aarav@example.com")
	if err != nil {
		t.Fatalf("SendEmailOTP failed: %v", err)
	}
	if emailResp.DevOTP != "" && len(emailResp.DevOTP) != 6 {
		t.Errorf("Expected 6-digit DevOTP, got: %s", emailResp.DevOTP)
	}

	sentOTP := notifier.lastEmailOTP
	if len(sentOTP) != 6 {
		t.Fatalf("Expected 6-digit OTP, got: %s", sentOTP)
	}

	// Immediate resend should trigger cooldown
	_, err = svc.SendEmailOTP(ctx, "aarav@example.com")
	if !errors.Is(err, ErrOTPCooldownActive) {
		t.Errorf("Expected ErrOTPCooldownActive, got: %v", err)
	}

	// Incorrect OTP verification
	err = svc.VerifyEmailOTP(ctx, VerifyEmailOTPRequest{
		Email: "aarav@example.com",
		OTP:   "000000",
	})
	if !errors.Is(err, ErrInvalidOTP) {
		t.Errorf("Expected ErrInvalidOTP, got: %v", err)
	}

	// Correct OTP verification
	err = svc.VerifyEmailOTP(ctx, VerifyEmailOTPRequest{
		Email: "aarav@example.com",
		OTP:   sentOTP,
	})
	if err != nil {
		t.Fatalf("VerifyEmailOTP failed: %v", err)
	}

	// Check user in repo is now verified
	user, err := repo.GetUserByEmail(ctx, "aarav@example.com")
	if err != nil {
		t.Fatalf("Failed to get user: %v", err)
	}
	if !user.IsEmailVerified {
		t.Errorf("Expected user.IsEmailVerified to be true")
	}

	// Reusing same OTP should fail (consumed)
	err = svc.VerifyEmailOTP(ctx, VerifyEmailOTPRequest{
		Email: "aarav@example.com",
		OTP:   sentOTP,
	})
	if !errors.Is(err, ErrOTPNotFound) {
		t.Errorf("Expected consumed OTP to return ErrOTPNotFound, got: %v", err)
	}
}

func TestMobilePhoneOTPSignupAndLogin(t *testing.T) {
	svc, repo, notifier, _ := setupTestService()
	ctx := context.Background()

	phone := "+919876543210"

	// 1. Send OTP to new phone number
	sendResp, err := svc.SendPhoneOTP(ctx, phone)
	if err != nil {
		t.Fatalf("SendPhoneOTP failed: %v", err)
	}
	if sendResp.Exists {
		t.Errorf("Expected Exists = false for new phone")
	}
	if sendResp.Phone != phone {
		t.Errorf("Expected normalized phone %s, got %s", phone, sendResp.Phone)
	}

	sentOTP := notifier.lastPhoneOTP
	if len(sentOTP) != 6 {
		t.Fatalf("Expected 6-digit OTP, got: %s", sentOTP)
	}

	// 2. Verify OTP to complete Signup
	signupResp, err := svc.VerifyPhoneOTP(ctx, VerifyPhoneOTPRequest{
		Phone:             phone,
		OTP:               sentOTP,
		Name:              "Priya Sharma",
		PreferredLanguage: "hi",
	})
	if err != nil {
		t.Fatalf("VerifyPhoneOTP (signup) failed: %v", err)
	}
	if signupResp.User.Name != "Priya Sharma" {
		t.Errorf("Expected name Priya Sharma, got %s", signupResp.User.Name)
	}
	if *signupResp.User.Phone != phone {
		t.Errorf("Expected phone %s, got %v", phone, signupResp.User.Phone)
	}
	if !signupResp.User.IsPhoneVerified {
		t.Errorf("Expected phone to be verified")
	}
	if signupResp.Tokens.AccessToken == "" {
		t.Errorf("Expected access token to be returned")
	}

	// Wait for cooldown
	time.Sleep(150 * time.Millisecond)

	// 3. Send OTP again to same phone for Login
	loginSendResp, err := svc.SendPhoneOTP(ctx, phone)
	if err != nil {
		t.Fatalf("SendPhoneOTP (login) failed: %v", err)
	}
	if !loginSendResp.Exists {
		t.Errorf("Expected Exists = true for existing phone")
	}

	// 4. Verify OTP for Login
	loginResp, err := svc.VerifyPhoneOTP(ctx, VerifyPhoneOTPRequest{
		Phone: phone,
		OTP:   notifier.lastPhoneOTP,
	})
	if err != nil {
		t.Fatalf("VerifyPhoneOTP (login) failed: %v", err)
	}
	if loginResp.User.ID != signupResp.User.ID {
		t.Errorf("Expected user ID %s, got %s", signupResp.User.ID, loginResp.User.ID)
	}

	// Verify user persisted correctly in repo
	user, err := repo.GetUserByPhone(ctx, phone)
	if err != nil {
		t.Fatalf("GetUserByPhone failed: %v", err)
	}
	if user.PasswordHash != nil {
		t.Errorf("Expected nil password hash for phone-only user")
	}
}

func TestGoogleSignIn(t *testing.T) {
	svc, repo, _, googleVal := setupTestService()
	ctx := context.Background()

	// 1. New user signs in with Google
	authResp, err := svc.GoogleSignIn(ctx, GoogleAuthRequest{
		IDToken: "valid-google-id-token",
	})
	if err != nil {
		t.Fatalf("GoogleSignIn failed: %v", err)
	}

	if *authResp.User.Email != "googleuser@example.com" {
		t.Errorf("Expected email googleuser@example.com, got %v", authResp.User.Email)
	}
	if !authResp.User.IsEmailVerified {
		t.Errorf("Expected Google user to have verified email")
	}
	if authResp.Tokens.AccessToken == "" {
		t.Errorf("Expected access token")
	}

	// 2. Subsequent sign-in with same Google ID
	authResp2, err := svc.GoogleSignIn(ctx, GoogleAuthRequest{
		IDToken: "valid-google-id-token",
	})
	if err != nil {
		t.Fatalf("Subsequent GoogleSignIn failed: %v", err)
	}
	if authResp2.User.ID != authResp.User.ID {
		t.Errorf("Expected same user ID, got %s vs %s", authResp.User.ID, authResp2.User.ID)
	}

	// 3. Link Google ID to existing email/password user
	time.Sleep(150 * time.Millisecond)
	_, err = svc.Register(ctx, RegisterRequest{
		Name:     "Existing User",
		Email:    "preexisting@example.com",
		Password: "ExistingPass123!",
	})
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	// Configure mock Google validator to return preexisting email
	googleVal.claims = &googleauth.GoogleClaims{
		Sub:           "google-sub-99999",
		Email:         "preexisting@example.com",
		EmailVerified: "true",
		Name:          "Linked Name",
		Picture:       "https://example.com/pic.png",
	}

	linkedResp, err := svc.GoogleSignIn(ctx, GoogleAuthRequest{
		IDToken: "valid-token-for-preexisting",
	})
	if err != nil {
		t.Fatalf("GoogleSignIn for existing user failed: %v", err)
	}
	if *linkedResp.User.Email != "preexisting@example.com" {
		t.Errorf("Expected preexisting email, got %v", linkedResp.User.Email)
	}

	user, err := repo.GetUserByGoogleID(ctx, "google-sub-99999")
	if err != nil {
		t.Fatalf("GetUserByGoogleID failed: %v", err)
	}
	if user.PasswordHash == nil {
		t.Errorf("Expected existing user password hash to be preserved")
	}
}
