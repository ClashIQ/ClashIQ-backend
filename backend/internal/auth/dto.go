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

type UserDTO struct {
	ID                uuid.UUID  `json:"id"`
	Name              string     `json:"name"`
	Email             string     `json:"email"`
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
	User   UserDTO   `json:"user"`
	Tokens TokensDTO `json:"tokens"`
}

