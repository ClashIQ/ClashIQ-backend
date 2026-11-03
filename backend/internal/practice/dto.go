package practice

import (
	"time"

	"github.com/examarena/backend/internal/question"
	"github.com/google/uuid"
)

type StartPracticeRequest struct {
	ExamID        uuid.UUID  `json:"exam_id"`
	SubjectID     *uuid.UUID `json:"subject_id,omitempty"`
	TopicID       *uuid.UUID `json:"topic_id,omitempty"`
	QuestionCount int        `json:"question_count"`
}

type PracticeSessionDTO struct {
	ID             uuid.UUID `json:"id"`
	ExamID         uuid.UUID `json:"exam_id"`
	TotalQuestions int       `json:"total_questions"`
	CorrectAnswers int       `json:"correct_answers"`
	StartedAt      time.Time `json:"started_at"`
}

type NextQuestionResponse struct {
	SessionID            uuid.UUID             `json:"session_id"`
	QuestionIndex        int                   `json:"question_index"`
	TotalQuestions       int                   `json:"total_questions"`
	Question             *question.QuestionDTO `json:"question"`
	RemainingInSession   int                   `json:"remaining_in_session"`
}

type SubmitAnswerRequest struct {
	QuestionID       uuid.UUID  `json:"question_id"`
	SelectedOptionID *uuid.UUID `json:"selected_option_id,omitempty"`
	SelectedValue    *string    `json:"selected_value,omitempty"`
	ResponseTimeMS   int        `json:"response_time_ms"`
}

type AnswerResultResponse struct {
	IsCorrect       bool      `json:"is_correct"`
	CorrectOptionID uuid.UUID `json:"correct_option_id"`
	Explanation     string    `json:"explanation"`
	ResponseTimeMS  int       `json:"response_time_ms"`
}

type PracticeSummaryResponse struct {
	SessionID       uuid.UUID `json:"session_id"`
	TotalQuestions  int       `json:"total_questions"`
	CorrectAnswers  int       `json:"correct_answers"`
	AccuracyPercent float64   `json:"accuracy_percent"`
	XPEarned        int       `json:"xp_earned"`
	CompletedAt     time.Time `json:"completed_at"`
}

