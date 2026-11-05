package question

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

type mockQuestionRepo struct{}

func (m *mockQuestionRepo) CreateQuestion(ctx context.Context, req CreateQuestionRequest) (*QuestionDTO, error) {
	return &QuestionDTO{QuestionText: req.QuestionText}, nil
}
func (m *mockQuestionRepo) GetQuestionByID(ctx context.Context, id uuid.UUID, inc bool) (*QuestionDTO, error) {
	return nil, nil
}
func (m *mockQuestionRepo) ListQuestions(ctx context.Context, f QuestionFilter, inc bool) ([]QuestionDTO, int64, error) {
	return nil, 0, nil
}
func (m *mockQuestionRepo) GetRandomQuestionsForExam(ctx context.Context, examID uuid.UUID, count int, inc bool) ([]QuestionDTO, error) {
	return nil, nil
}
func (m *mockQuestionRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status string) error {
	return nil
}
func (m *mockQuestionRepo) BulkImport(ctx context.Context, items []BulkImportItem) (*BulkImportResponse, error) {
	return nil, nil
}

func TestQuestionValidation(t *testing.T) {
	svc := NewService(&mockQuestionRepo{})
	ctx := context.Background()

	// 1. Empty text should fail
	_, err := svc.CreateQuestion(ctx, CreateQuestionRequest{QuestionText: ""})
	if err != ErrEmptyQuestionText {
		t.Errorf("Expected ErrEmptyQuestionText, got %v", err)
	}

	// 2. MCQ_SINGLE with no options should fail
	_, err = svc.CreateQuestion(ctx, CreateQuestionRequest{
		QuestionText: "Sample question?",
		QuestionType: "MCQ_SINGLE",
		Options:      []CreateOptionRequest{},
	})
	if err != ErrInsufficientOptions {
		t.Errorf("Expected ErrInsufficientOptions, got %v", err)
	}

	// 3. MCQ_SINGLE with 0 correct answers should fail
	_, err = svc.CreateQuestion(ctx, CreateQuestionRequest{
		QuestionText: "Sample question?",
		QuestionType: "MCQ_SINGLE",
		Options: []CreateOptionRequest{
			{OptionLabel: "A", OptionText: "Opt 1", IsCorrect: false},
			{OptionLabel: "B", OptionText: "Opt 2", IsCorrect: false},
		},
	})
	if err != ErrNoCorrectOption {
		t.Errorf("Expected ErrNoCorrectOption, got %v", err)
	}

	// 4. MCQ_SINGLE with multiple correct answers should fail
	_, err = svc.CreateQuestion(ctx, CreateQuestionRequest{
		QuestionText: "Sample question?",
		QuestionType: "MCQ_SINGLE",
		Options: []CreateOptionRequest{
			{OptionLabel: "A", OptionText: "Opt 1", IsCorrect: true},
			{OptionLabel: "B", OptionText: "Opt 2", IsCorrect: true},
		},
	})
	if err != ErrMultipleCorrectMCQ {
		t.Errorf("Expected ErrMultipleCorrectMCQ, got %v", err)
	}

	// 5. Valid MCQ_SINGLE should succeed
	q, err := svc.CreateQuestion(ctx, CreateQuestionRequest{
		QuestionText: "What is 2+2?",
		QuestionType: "MCQ_SINGLE",
		Options: []CreateOptionRequest{
			{OptionLabel: "A", OptionText: "3", IsCorrect: false},
			{OptionLabel: "B", OptionText: "4", IsCorrect: true},
		},
	})
	if err != nil {
		t.Fatalf("Expected valid question to succeed, got %v", err)
	}
	if q.QuestionText != "What is 2+2?" {
		t.Errorf("Unexpected question text: %s", q.QuestionText)
	}
}

func TestOptionJSONUnmarshal(t *testing.T) {
	// Format 1: sample paper JSON using "label" and "text"
	raw1 := `{"label": "A", "text": "Paper", "is_correct": false}`
	var opt1 CreateOptionRequest
	if err := json.Unmarshal([]byte(raw1), &opt1); err != nil {
		t.Fatalf("Failed to unmarshal label/text format: %v", err)
	}
	if opt1.OptionLabel != "A" || opt1.OptionText != "Paper" || opt1.IsCorrect != false {
		t.Errorf("Expected {A, Paper, false}, got %+v", opt1)
	}

	// Format 2: standard format using "option_label" and "option_text"
	raw2 := `{"option_label": "B", "option_text": "Write", "is_correct": true}`
	var opt2 CreateOptionRequest
	if err := json.Unmarshal([]byte(raw2), &opt2); err != nil {
		t.Fatalf("Failed to unmarshal option_label/option_text format: %v", err)
	}
	if opt2.OptionLabel != "B" || opt2.OptionText != "Write" || opt2.IsCorrect != true {
		t.Errorf("Expected {B, Write, true}, got %+v", opt2)
	}
}
