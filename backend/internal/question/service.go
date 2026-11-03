package question

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrEmptyQuestionText   = errors.New("question text cannot be empty")
	ErrInsufficientOptions = errors.New("MCQ questions must have at least 2 options")
	ErrNoCorrectOption     = errors.New("at least one option must be marked as correct")
	ErrMultipleCorrectMCQ  = errors.New("single-choice MCQ cannot have multiple correct options")
	ErrInvalidStatus       = errors.New("status must be DRAFT, PUBLISHED, or ARCHIVED")
)

type Service interface {
	CreateQuestion(ctx context.Context, req CreateQuestionRequest) (*QuestionDTO, error)
	GetQuestion(ctx context.Context, id uuid.UUID, includeCorrect bool) (*QuestionDTO, error)
	ListQuestions(ctx context.Context, filter QuestionFilter, includeCorrect bool) ([]QuestionDTO, int64, error)
	GetRandomQuestionsForExam(ctx context.Context, examID uuid.UUID, count int, includeCorrect bool) ([]QuestionDTO, error)
	PublishQuestion(ctx context.Context, id uuid.UUID) error
	ArchiveQuestion(ctx context.Context, id uuid.UUID) error
	BulkImport(ctx context.Context, items []BulkImportItem) (*BulkImportResponse, error)
}

type questionService struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &questionService{repo: repo}
}

func (s *questionService) CreateQuestion(ctx context.Context, req CreateQuestionRequest) (*QuestionDTO, error) {
	if strings.TrimSpace(req.QuestionText) == "" {
		return nil, ErrEmptyQuestionText
	}

	if req.QuestionType == "" {
		req.QuestionType = "MCQ_SINGLE"
	}
	if req.Difficulty == "" {
		req.Difficulty = "MEDIUM"
	}

	if req.QuestionType == "MCQ_SINGLE" || req.QuestionType == "MCQ_MULTIPLE" {
		if len(req.Options) < 2 {
			return nil, ErrInsufficientOptions
		}

		correctCount := 0
		for _, opt := range req.Options {
			if opt.IsCorrect {
				correctCount++
			}
		}

		if correctCount == 0 {
			return nil, ErrNoCorrectOption
		}
		if req.QuestionType == "MCQ_SINGLE" && correctCount > 1 {
			return nil, ErrMultipleCorrectMCQ
		}
	}

	return s.repo.CreateQuestion(ctx, req)
}

func (s *questionService) GetQuestion(ctx context.Context, id uuid.UUID, includeCorrect bool) (*QuestionDTO, error) {
	return s.repo.GetQuestionByID(ctx, id, includeCorrect)
}

func (s *questionService) ListQuestions(ctx context.Context, filter QuestionFilter, includeCorrect bool) ([]QuestionDTO, int64, error) {
	return s.repo.ListQuestions(ctx, filter, includeCorrect)
}

func (s *questionService) GetRandomQuestionsForExam(ctx context.Context, examID uuid.UUID, count int, includeCorrect bool) ([]QuestionDTO, error) {
	if count <= 0 {
		count = 5
	}
	return s.repo.GetRandomQuestionsForExam(ctx, examID, count, includeCorrect)
}

func (s *questionService) PublishQuestion(ctx context.Context, id uuid.UUID) error {
	return s.repo.UpdateStatus(ctx, id, "PUBLISHED")
}

func (s *questionService) ArchiveQuestion(ctx context.Context, id uuid.UUID) error {
	return s.repo.UpdateStatus(ctx, id, "ARCHIVED")
}

func (s *questionService) BulkImport(ctx context.Context, items []BulkImportItem) (*BulkImportResponse, error) {
	return s.repo.BulkImport(ctx, items)
}

