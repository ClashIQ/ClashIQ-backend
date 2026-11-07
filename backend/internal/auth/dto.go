package auth

import "github.com/google/uuid"

type RegisterRequest struct {
	Name              string `json:"name"`
	Email             string `json:"email"`
	Password          string `json:"password"`
	PreferredLanguage string `json:"preferred_language"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// Email Verification OTP DTOs
type SendEmailOTPRequest struct {
	Email string `json:"email"`
}

type SendEmailOTPResponse struct {
	Message string `json:"message"`
	Email   string `json:"email"`
	DevOTP  string `json:"dev_otp,omitempty"` // populated in development for free zero-cost instant testing
}

type VerifyEmailOTPRequest struct {
	Email string `json:"email"`
	OTP   string `json:"otp"`
}

// Mobile Phone OTP DTOs
type SendPhoneOTPRequest struct {
	Phone string `json:"phone"`
}

type SendPhoneOTPResponse struct {
	Message string `json:"message"`
	Phone   string `json:"phone"`
	Exists  bool   `json:"exists"`
	DevOTP  string `json:"dev_otp,omitempty"` // populated in development for free zero-cost instant testing
}

type VerifyPhoneOTPRequest struct {
	Phone             string `json:"phone"`
	OTP               string `json:"otp"`
	Name              string `json:"name,omitempty"`
	PreferredLanguage string `json:"preferred_language,omitempty"`
}

// Google Sign-In DTO
type GoogleAuthRequest struct {
	IDToken string `json:"id_token"`
}

type UserDTO struct {
	ID                uuid.UUID  `json:"id"`
	Name              string     `json:"name"`
	Email             *string    `json:"email"`
	Phone             *string    `json:"phone"`
	IsEmailVerified   bool       `json:"is_email_verified"`
	IsPhoneVerified   bool       `json:"is_phone_verified"`
	ActiveExamID      *uuid.UUID `json:"active_exam_id"`
	AvatarURL         *string    `json:"avatar_url"`
	PreferredLanguage string     `json:"preferred_language"`
	XP                int        `json:"xp"`
	Level             int        `json:"level"`
}

type TokensDTO struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"` // in seconds
}

type AuthResponse struct {
	User    UserDTO   `json:"user"`
	Tokens  TokensDTO `json:"tokens"`
	Message string    `json:"message,omitempty"`
}
