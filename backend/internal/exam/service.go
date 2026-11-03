package exam

import (
	"context"

	"github.com/google/uuid"
)

type Service interface {
	ListExamsGrouped(ctx context.Context) ([]CategoryGroupDTO, error)
	GetExamByID(ctx context.Context, id uuid.UUID) (*ExamDTO, error)
	GetExamSubjects(ctx context.Context, examID uuid.UUID) ([]SubjectDTO, error)
	GetExamSections(ctx context.Context, examID uuid.UUID) ([]SectionDTO, error)
}

type examService struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &examService{repo: repo}
}

func (s *examService) ListExamsGrouped(ctx context.Context) ([]CategoryGroupDTO, error) {
	exams, err := s.repo.ListActiveExams(ctx)
	if err != nil {
		return nil, err
	}

	categoryMap := make(map[string][]ExamDTO)
	var categoryOrder []string

	for _, e := range exams {
		if _, exists := categoryMap[e.Category]; !exists {
			categoryOrder = append(categoryOrder, e.Category)
		}
		categoryMap[e.Category] = append(categoryMap[e.Category], e)
	}

	var grouped []CategoryGroupDTO
	for _, cat := range categoryOrder {
		grouped = append(grouped, CategoryGroupDTO{
			Category: cat,
			Exams:    categoryMap[cat],
		})
	}

	return grouped, nil
}

func (s *examService) GetExamByID(ctx context.Context, id uuid.UUID) (*ExamDTO, error) {
	return s.repo.GetExamByID(ctx, id)
}

func (s *examService) GetExamSubjects(ctx context.Context, examID uuid.UUID) ([]SubjectDTO, error) {
	return s.repo.GetExamSubjects(ctx, examID)
}

func (s *examService) GetExamSections(ctx context.Context, examID uuid.UUID) ([]SectionDTO, error) {
	return s.repo.GetExamSections(ctx, examID)
}

