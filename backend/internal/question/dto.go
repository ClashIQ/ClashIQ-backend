package question

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type OptionDTO struct {
	ID          uuid.UUID `json:"id"`
	OptionLabel string    `json:"option_label"`
	OptionText  string    `json:"option_text"`
	IsCorrect   bool      `json:"is_correct,omitempty"`
	SortOrder   int       `json:"sort_order"`
}

type QuestionDTO struct {
	ID            uuid.UUID   `json:"id"`
	QuestionText  string      `json:"question_text"`
	QuestionType  string      `json:"question_type"`
	Difficulty    string      `json:"difficulty"`
	Explanation   *string     `json:"explanation,omitempty"`
	Language      string      `json:"language"`
	Status        string      `json:"status"`
	Marks         float64     `json:"marks,omitempty"`
	NegativeMarks float64     `json:"negative_marks,omitempty"`
	SourceYear    *string     `json:"source_year,omitempty"`
	Options       []OptionDTO `json:"options"`
	Topics        []string    `json:"topics,omitempty"`
	CreatedAt     time.Time   `json:"created_at"`
}

type CreateOptionRequest struct {
	OptionLabel string `json:"option_label"`
	OptionText  string `json:"option_text"`
	IsCorrect   bool   `json:"is_correct"`
	SortOrder   int    `json:"sort_order"`
}

// UnmarshalJSON supports both {option_label, option_text} and {label, text} formats
func (o *CreateOptionRequest) UnmarshalJSON(data []byte) error {
	type Alias CreateOptionRequest
	aux := &struct {
		Label string `json:"label"`
		Text  string `json:"text"`
		*Alias
	}{
		Alias: (*Alias)(o),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if o.OptionLabel == "" && aux.Label != "" {
		o.OptionLabel = aux.Label
	}
	if o.OptionText == "" && aux.Text != "" {
		o.OptionText = aux.Text
	}
	return nil
}

type CreateQuestionRequest struct {
	QuestionText  string                `json:"question_text"`
	QuestionType  string                `json:"question_type"` // MCQ_SINGLE, MCQ_MULTIPLE, NUMERICAL
	Difficulty    string                `json:"difficulty"`    // EASY, MEDIUM, HARD
	Explanation   string                `json:"explanation"`
	Language      string                `json:"language"`
	ExamIDs       []uuid.UUID           `json:"exam_ids"`
	TopicIDs      []uuid.UUID           `json:"topic_ids"`
	Marks         float64               `json:"marks"`
	NegativeMarks float64               `json:"negative_marks"`
	SourceYear    string                `json:"source_year"`
	Options       []CreateOptionRequest `json:"options"`
}

type QuestionFilter struct {
	ExamID     *uuid.UUID
	SubjectID  *uuid.UUID
	TopicID    *uuid.UUID
	Difficulty *string
	Status     *string
	Limit      int
	Offset     int
}

type BulkImportItem struct {
	ExamCode      string                `json:"exam_code"`
	Subject       string                `json:"subject"`
	Topic         string                `json:"topic"`
	Section       string                `json:"section"`
	SourceYear    string                `json:"source_year"`
	QuestionType  string                `json:"question_type"`
	Difficulty    string                `json:"difficulty"`
	QuestionText  string                `json:"question_text"`
	Marks         float64               `json:"marks"`
	NegativeMarks float64               `json:"negative_marks"`
	Options       []CreateOptionRequest `json:"options"`
	Explanation   string                `json:"explanation"`
}

type BulkImportResponse struct {
	TotalProcessed int      `json:"total_processed"`
	TotalImported  int      `json:"total_imported"`
	Errors         []string `json:"errors,omitempty"`
}

