package exam

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

type mockRepo struct {
	exams []ExamDTO
}

func (m *mockRepo) ListActiveExams(ctx context.Context) ([]ExamDTO, error) {
	return m.exams, nil
}

func (m *mockRepo) GetExamByID(ctx context.Context, id uuid.UUID) (*ExamDTO, error) {
	for _, e := range m.exams {
		if e.ID == id {
			return &e, nil
		}
	}
	return nil, ErrExamNotFound
}

func (m *mockRepo) GetExamSubjects(ctx context.Context, examID uuid.UUID) ([]SubjectDTO, error) {
	return nil, nil
}

func (m *mockRepo) GetExamSections(ctx context.Context, examID uuid.UUID) ([]SectionDTO, error) {
	return nil, nil
}

func TestListExamsGrouped(t *testing.T) {
	repo := &mockRepo{
		exams: []ExamDTO{
			{ID: uuid.New(), Name: "SSC CGL", Category: "SSC", Status: "ACTIVE"},
			{ID: uuid.New(), Name: "SSC CHSL", Category: "SSC", Status: "ACTIVE"},
			{ID: uuid.New(), Name: "RRB NTPC", Category: "Railway", Status: "ACTIVE"},
			{ID: uuid.New(), Name: "IBPS PO", Category: "Banking", Status: "ACTIVE"},
		},
	}

	service := NewService(repo)
	grouped, err := service.ListExamsGrouped(context.Background())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if len(grouped) != 3 {
		t.Fatalf("Expected 3 categories (SSC, Railway, Banking), got %d", len(grouped))
	}

	if grouped[0].Category != "SSC" || len(grouped[0].Exams) != 2 {
		t.Errorf("Expected SSC category with 2 exams, got %s with %d exams", grouped[0].Category, len(grouped[0].Exams))
	}

	if grouped[1].Category != "Railway" || len(grouped[1].Exams) != 1 {
		t.Errorf("Expected Railway category with 1 exam, got %s with %d exams", grouped[1].Category, len(grouped[1].Exams))
	}
}

