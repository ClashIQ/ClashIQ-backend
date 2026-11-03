package leaderboard

import "github.com/google/uuid"

type GlobalLeaderboardEntry struct {
	Rank      int       `json:"rank"`
	UserID    uuid.UUID `json:"user_id"`
	Name      string    `json:"name"`
	AvatarURL *string   `json:"avatar_url"`
	XP        int       `json:"xp"`
	Level     int       `json:"level"`
}

type ExamLeaderboardEntry struct {
	Rank         int       `json:"rank"`
	UserID       uuid.UUID `json:"user_id"`
	Name         string    `json:"name"`
	AvatarURL    *string   `json:"avatar_url"`
	Rating       int       `json:"rating"`
	TotalBattles int       `json:"total_battles"`
	Wins         int       `json:"wins"`
	WinStreak    int       `json:"win_streak"`
}

type UserAnalyticsResponse struct {
	TotalBattles      int     `json:"total_battles"`
	Wins              int     `json:"wins"`
	Losses            int     `json:"losses"`
	Draws             int     `json:"draws"`
	WinRatePercent    float64 `json:"win_rate_percent"`
	AverageResponseMS int     `json:"average_response_ms"`
	OverallAccuracy   float64 `json:"overall_accuracy_percent"`
	TotalXPEarned     int     `json:"total_xp_earned"`
	CurrentLevel      int     `json:"current_level"`
}

type TopicAnalyticsItem struct {
	TopicID         uuid.UUID `json:"topic_id"`
	TopicName       string    `json:"topic_name"`
	SubjectName     string    `json:"subject_name"`
	TotalAnswered   int       `json:"total_answered"`
	CorrectCount    int       `json:"correct_count"`
	AccuracyPercent float64   `json:"accuracy_percent"`
	IsWeakTopic     bool      `json:"is_weak_topic"` // accuracy < 50%
}

