package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/examarena/backend/pkg/googleauth"
	"github.com/examarena/backend/pkg/hash"
	"github.com/examarena/backend/pkg/jwt"
	"github.com/examarena/backend/pkg/notifier"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrWeakPassword       = errors.New("password must be at least 8 characters long")
	ErrInvalidEmail       = errors.New("invalid email address format")
	ErrInvalidPhone       = errors.New("invalid phone number format")
)

const (
	PurposeEmailVerification = "EMAIL_VERIFICATION"
	PurposePhoneAuth         = "PHONE_AUTH"
	MaxOTPAttempts           = 5
)

type Service interface {
	Register(ctx context.Context, req RegisterRequest) (*AuthResponse, error)
	Login(ctx context.Context, req LoginRequest) (*AuthResponse, error)
	Refresh(ctx context.Context, req RefreshRequest) (*TokensDTO, error)
	Logout(ctx context.Context, req LogoutRequest) error

	// Email OTP Verification
	SendEmailOTP(ctx context.Context, email string) (*SendEmailOTPResponse, error)
	VerifyEmailOTP(ctx context.Context, req VerifyEmailOTPRequest) error

	// Phone OTP Signup / Login
	SendPhoneOTP(ctx context.Context, phone string) (*SendPhoneOTPResponse, error)
	VerifyPhoneOTP(ctx context.Context, req VerifyPhoneOTPRequest) (*AuthResponse, error)

	// Google OAuth Sign-In
	GoogleSignIn(ctx context.Context, req GoogleAuthRequest) (*AuthResponse, error)
}

type authService struct {
	repo            Repository
	jwtManager      *jwt.Manager
	emailSender     notifier.EmailSender
	smsSender       notifier.SMSSender
	googleValidator googleauth.Validator
	refreshExpiry   time.Duration
	otpExpiry       time.Duration
	otpCooldown     time.Duration
	enableDevOTP    bool
	testBypassOTP   string
}

type ServiceConfig struct {
	Repo            Repository
	JWTManager      *jwt.Manager
	EmailSender     notifier.EmailSender
	SMSSender       notifier.SMSSender
	GoogleValidator googleauth.Validator
	RefreshExpiry   time.Duration
	OTPExpiry       time.Duration
	OTPCooldown     time.Duration
	EnableDevOTP    bool
	TestBypassOTP   string
}

func NewService(cfg ServiceConfig) Service {
	if cfg.RefreshExpiry == 0 {
		cfg.RefreshExpiry = 7 * 24 * time.Hour
	}
	if cfg.OTPExpiry == 0 {
		cfg.OTPExpiry = 10 * time.Minute
	}
	if cfg.OTPCooldown == 0 {
		cfg.OTPCooldown = 60 * time.Second
	}
	if cfg.EmailSender == nil {
		cfg.EmailSender = &notifier.MockEmailSender{}
	}
	if cfg.SMSSender == nil {
		cfg.SMSSender = &notifier.MockSMSSender{}
	}
	if cfg.GoogleValidator == nil {
		cfg.GoogleValidator = googleauth.NewValidator("")
	}

	return &authService{
		repo:            cfg.Repo,
		jwtManager:      cfg.JWTManager,
		emailSender:     cfg.EmailSender,
		smsSender:       cfg.SMSSender,
		googleValidator: cfg.GoogleValidator,
		refreshExpiry:   cfg.RefreshExpiry,
		otpExpiry:       cfg.OTPExpiry,
		otpCooldown:     cfg.OTPCooldown,
		enableDevOTP:    cfg.EnableDevOTP,
		testBypassOTP:   strings.TrimSpace(cfg.TestBypassOTP),
	}
}

func (s *authService) Register(ctx context.Context, req RegisterRequest) (*AuthResponse, error) {
	cleanEmail := strings.TrimSpace(strings.ToLower(req.Email))
	if !isValidEmail(cleanEmail) {
		return nil, ErrInvalidEmail
	}

	if len(req.Password) < 8 {
		return nil, ErrWeakPassword
	}

	passwordHash, err := hash.GenerateFromPassword(req.Password)
	if err != nil {
		return nil, err
	}

	user, err := s.repo.CreateUser(ctx, CreateUserParams{
		Name:              strings.TrimSpace(req.Name),
		Email:             &cleanEmail,
		PasswordHash:      &passwordHash,
		PreferredLanguage: req.PreferredLanguage,
		IsEmailVerified:   false,
	})
	if err != nil {
		return nil, err
	}

	// Trigger Email Verification OTP
	go func() {
		_, _ = s.SendEmailOTP(context.Background(), cleanEmail)
	}()

	authResp, err := s.generateAuthResponse(ctx, user)
	if err != nil {
		return nil, err
	}
	authResp.Message = "Account created successfully. A verification code has been sent to your email."
	return authResp, nil
}

func (s *authService) Login(ctx context.Context, req LoginRequest) (*AuthResponse, error) {
	cleanEmail := strings.TrimSpace(strings.ToLower(req.Email))

	user, err := s.repo.GetUserByEmail(ctx, cleanEmail)
	if err != nil {
		return nil, ErrInvalidCredentials
	}

	if user.PasswordHash == nil || *user.PasswordHash == "" {
		return nil, errors.New("this account uses passwordless sign-in (OTP or Google). Please login with OTP or Google")
	}

	match, err := hash.ComparePasswordAndHash(req.Password, *user.PasswordHash)
	if err != nil || !match {
		return nil, ErrInvalidCredentials
	}

	return s.generateAuthResponse(ctx, user)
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

	var identity string
	if user.Email != nil && *user.Email != "" {
		identity = *user.Email
	} else if user.Phone != nil && *user.Phone != "" {
		identity = *user.Phone
	} else {
		identity = user.ID.String()
	}

	newAccessToken, expiresAt, err := s.jwtManager.GenerateAccessToken(user.ID, identity)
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

// -----------------------------------------------------------------------------
// Email OTP Verification
// -----------------------------------------------------------------------------

func (s *authService) SendEmailOTP(ctx context.Context, email string) (*SendEmailOTPResponse, error) {
	cleanEmail := strings.TrimSpace(strings.ToLower(email))
	if !isValidEmail(cleanEmail) {
		return nil, ErrInvalidEmail
	}

	// Check rate limit / cooldown
	onCooldown, err := s.repo.CheckCooldown(ctx, cleanEmail, PurposeEmailVerification, s.otpCooldown)
	if err != nil {
		return nil, err
	}
	if onCooldown {
		return nil, ErrOTPCooldownActive
	}

	otp, err := generateNumericOTP()
	if err != nil {
		return nil, err
	}

	otpHash := hashOTP(otp)
	expiresAt := time.Now().Add(s.otpExpiry)

	if err := s.repo.SaveOTP(ctx, cleanEmail, otpHash, PurposeEmailVerification, expiresAt); err != nil {
		return nil, err
	}

	if err := s.emailSender.SendOTP(ctx, cleanEmail, otp, "Email Verification"); err != nil {
		return nil, err
	}

	resp := &SendEmailOTPResponse{
		Message: "Verification code sent to your email",
		Email:   cleanEmail,
	}
	if s.enableDevOTP {
		resp.DevOTP = otp
	}
	return resp, nil
}

func (s *authService) VerifyEmailOTP(ctx context.Context, req VerifyEmailOTPRequest) error {
	cleanEmail := strings.TrimSpace(strings.ToLower(req.Email))
	code := strings.TrimSpace(req.OTP)

	if !isValidEmail(cleanEmail) {
		return ErrInvalidEmail
	}
	if len(code) != 6 {
		return ErrInvalidOTP
	}

	otpRecord, err := s.repo.GetLatestActiveOTP(ctx, cleanEmail, PurposeEmailVerification)
	if err != nil {
		return err
	}

	if otpRecord.Attempts >= MaxOTPAttempts {
		_ = s.repo.ConsumeOTP(ctx, otpRecord.ID)
		return ErrOTPAttemptsExceeded
	}

	isBypass := s.testBypassOTP != "" && code == s.testBypassOTP
	if !isBypass && hashOTP(code) != otpRecord.OTPHash {
		_ = s.repo.IncrementOTPAttempts(ctx, otpRecord.ID)
		return ErrInvalidOTP
	}

	// Code is valid: consume it and update user
	if err := s.repo.ConsumeOTP(ctx, otpRecord.ID); err != nil {
		return err
	}

	return s.repo.SetEmailVerified(ctx, cleanEmail)
}

// -----------------------------------------------------------------------------
// Mobile Phone OTP Signup & Login
// -----------------------------------------------------------------------------

func (s *authService) SendPhoneOTP(ctx context.Context, phone string) (*SendPhoneOTPResponse, error) {
	normPhone, err := normalizePhoneNumber(phone)
	if err != nil {
		return nil, err
	}

	// Check if user already exists
	_, userErr := s.repo.GetUserByPhone(ctx, normPhone)
	userExists := userErr == nil

	// Check rate limit / cooldown
	onCooldown, err := s.repo.CheckCooldown(ctx, normPhone, PurposePhoneAuth, s.otpCooldown)
	if err != nil {
		return nil, err
	}
	if onCooldown {
		return nil, ErrOTPCooldownActive
	}

	otp, err := generateNumericOTP()
	if err != nil {
		return nil, err
	}

	otpHash := hashOTP(otp)
	expiresAt := time.Now().Add(s.otpExpiry)

	if err := s.repo.SaveOTP(ctx, normPhone, otpHash, PurposePhoneAuth, expiresAt); err != nil {
		return nil, err
	}

	if err := s.smsSender.SendOTP(ctx, normPhone, otp, "Mobile Authentication"); err != nil {
		return nil, err
	}

	resp := &SendPhoneOTPResponse{
		Message: "Verification code sent successfully",
		Phone:   normPhone,
		Exists:  userExists,
	}
	if s.enableDevOTP {
		resp.DevOTP = otp
	}
	return resp, nil
}

func (s *authService) VerifyPhoneOTP(ctx context.Context, req VerifyPhoneOTPRequest) (*AuthResponse, error) {
	normPhone, err := normalizePhoneNumber(req.Phone)
	if err != nil {
		return nil, err
	}
	code := strings.TrimSpace(req.OTP)
	if len(code) != 6 {
		return nil, ErrInvalidOTP
	}

	otpRecord, err := s.repo.GetLatestActiveOTP(ctx, normPhone, PurposePhoneAuth)
	if err != nil {
		return nil, err
	}

	if otpRecord.Attempts >= MaxOTPAttempts {
		_ = s.repo.ConsumeOTP(ctx, otpRecord.ID)
		return nil, ErrOTPAttemptsExceeded
	}

	isBypass := s.testBypassOTP != "" && code == s.testBypassOTP
	if !isBypass && hashOTP(code) != otpRecord.OTPHash {
		_ = s.repo.IncrementOTPAttempts(ctx, otpRecord.ID)
		return nil, ErrInvalidOTP
	}

	// Mark OTP consumed
	if err := s.repo.ConsumeOTP(ctx, otpRecord.ID); err != nil {
		return nil, err
	}

	// Check if user exists; if yes, log in. If not, create new user!
	user, err := s.repo.GetUserByPhone(ctx, normPhone)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			// New user signup via phone
			name := strings.TrimSpace(req.Name)
			if name == "" {
				name = "Aspirant " + normPhone[len(normPhone)-4:]
			}
			lang := req.PreferredLanguage
			if lang == "" {
				lang = "en"
			}

			user, err = s.repo.CreateUser(ctx, CreateUserParams{
				Name:              name,
				Phone:             &normPhone,
				IsPhoneVerified:   true,
				PreferredLanguage: lang,
			})
			if err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	} else {
		// Existing user login: ensure marked phone verified
		if !user.IsPhoneVerified {
			_ = s.repo.SetPhoneVerified(ctx, normPhone)
			user.IsPhoneVerified = true
		}
	}

	resp, err := s.generateAuthResponse(ctx, user)
	if err != nil {
		return nil, err
	}
	resp.Message = "Mobile authentication successful"
	return resp, nil
}

// -----------------------------------------------------------------------------
// Google Sign-In
// -----------------------------------------------------------------------------

func (s *authService) GoogleSignIn(ctx context.Context, req GoogleAuthRequest) (*AuthResponse, error) {
	claims, err := s.googleValidator.ValidateToken(ctx, req.IDToken)
	if err != nil {
		return nil, err
	}

	cleanEmail := strings.TrimSpace(strings.ToLower(claims.Email))
	googleID := claims.Sub
	var avatarURL *string
	if claims.Picture != "" {
		avatarURL = &claims.Picture
	}

	// 1. Check if user already linked with this Google ID
	user, err := s.repo.GetUserByGoogleID(ctx, googleID)
	if err == nil {
		return s.generateAuthResponse(ctx, user)
	}

	// 2. Check if user exists with the same email
	user, err = s.repo.GetUserByEmail(ctx, cleanEmail)
	if err == nil {
		// Link Google ID to existing account and set email verified
		user, err = s.repo.UpdateUserGoogleID(ctx, user.ID, googleID, avatarURL)
		if err != nil {
			return nil, err
		}
		return s.generateAuthResponse(ctx, user)
	}

	// 3. User does not exist, create a new account
	name := strings.TrimSpace(claims.Name)
	if name == "" {
		name = "Google User"
	}

	user, err = s.repo.CreateUser(ctx, CreateUserParams{
		Name:              name,
		Email:             &cleanEmail,
		GoogleID:          &googleID,
		AvatarURL:         avatarURL,
		IsEmailVerified:   true,
		PreferredLanguage: "en",
	})
	if err != nil {
		return nil, err
	}

	resp, err := s.generateAuthResponse(ctx, user)
	if err != nil {
		return nil, err
	}
	resp.Message = "Google sign-in successful"
	return resp, nil
}

// -----------------------------------------------------------------------------
// Helper Methods
// -----------------------------------------------------------------------------

func (s *authService) generateAuthResponse(ctx context.Context, user *UserRecord) (*AuthResponse, error) {
	var identity string
	if user.Email != nil && *user.Email != "" {
		identity = *user.Email
	} else if user.Phone != nil && *user.Phone != "" {
		identity = *user.Phone
	} else {
		identity = user.ID.String()
	}

	accessToken, expiresAt, err := s.jwtManager.GenerateAccessToken(user.ID, identity)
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
		User: toUserDTO(user),
		Tokens: TokensDTO{
			AccessToken:  accessToken,
			RefreshToken: rawRefreshToken,
			ExpiresIn:    int(time.Until(expiresAt).Seconds()),
		},
	}, nil
}

func toUserDTO(user *UserRecord) UserDTO {
	return UserDTO{
		ID:                user.ID,
		Name:              user.Name,
		Email:             user.Email,
		Phone:             user.Phone,
		IsEmailVerified:   user.IsEmailVerified,
		IsPhoneVerified:   user.IsPhoneVerified,
		ActiveExamID:      user.ActiveExamID,
		AvatarURL:         user.AvatarURL,
		PreferredLanguage: user.PreferredLanguage,
		XP:                user.XP,
		Level:             user.Level,
	}
}

func isValidEmail(email string) bool {
	if len(email) < 5 || len(email) > 320 || !strings.Contains(email, "@") {
		return false
	}
	parts := strings.Split(email, "@")
	return len(parts) == 2 && len(parts[0]) > 0 && strings.Contains(parts[1], ".")
}

var phoneRegex = regexp.MustCompile(`[^\d+]`)

func normalizePhoneNumber(phone string) (string, error) {
	cleaned := phoneRegex.ReplaceAllString(strings.TrimSpace(phone), "")
	if len(cleaned) < 10 {
		return "", ErrInvalidPhone
	}

	// If 10-digit Indian number without country code, prefix with +91
	if len(cleaned) == 10 && (cleaned[0] >= '6' && cleaned[0] <= '9') {
		cleaned = "+91" + cleaned
	} else if !strings.HasPrefix(cleaned, "+") {
		cleaned = "+" + cleaned
	}

	if len(cleaned) < 11 || len(cleaned) > 16 {
		return "", ErrInvalidPhone
	}

	return cleaned, nil
}

func generateNumericOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(n.Int64()+100000, 10), nil
}

func hashOTP(otp string) string {
	h := sha256.Sum256([]byte(otp))
	return hex.EncodeToString(h[:])
}

func generateSecureRandomToken(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
