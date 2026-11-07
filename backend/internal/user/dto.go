package user

import "github.com/google/uuid"

type ProfileResponse struct {
	ID                uuid.UUID     `json:"id"`
	Name              string        `json:"name"`
	Email             *string       `json:"email"`
	Phone             *string       `json:"phone"`
	IsEmailVerified   bool          `json:"is_email_verified"`
	IsPhoneVerified   bool          `json:"is_phone_verified"`
	AvatarURL         *string       `json:"avatar_url"`
	PreferredLanguage string        `json:"preferred_language"`
	XP                int           `json:"xp"`
	Level             int           `json:"level"`
	ActiveExam        *ExamOverview `json:"active_exam"`
}

type ExamOverview struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Category   string    `json:"category"`
	UserRating int       `json:"user_rating"`
	WinStreak  int       `json:"win_streak"`
}

type UpdateProfileRequest struct {
	Name              *string `json:"name,omitempty"`
	AvatarURL         *string `json:"avatar_url,omitempty"`
	PreferredLanguage *string `json:"preferred_language,omitempty"`
}

type SwitchExamRequest struct {
	ExamID uuid.UUID `json:"exam_id"`
}

type SwitchExamResponse struct {
	ActiveExamID uuid.UUID `json:"active_exam_id"`
	ExamName     string    `json:"exam_name"`
	Rating       int       `json:"rating"`
	Message      string    `json:"message"`
}
