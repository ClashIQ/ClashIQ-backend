package user

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

type mockUserRepo struct {
	userProfile *ProfileResponse
	activeExam  *SwitchExamResponse
	examSwitched bool
}

func (m *mockUserRepo) GetProfile(ctx context.Context, userID uuid.UUID) (*ProfileResponse, error) {
	return m.userProfile, nil
}

func (m *mockUserRepo) UpdateProfile(ctx context.Context, userID uuid.UUID, req UpdateProfileRequest) (*ProfileResponse, error) {
	if req.Name != nil {
		m.userProfile.Name = *req.Name
	}
	return m.userProfile, nil
}

func (m *mockUserRepo) SwitchActiveExam(ctx context.Context, userID, examID uuid.UUID) (*SwitchExamResponse, error) {
	m.examSwitched = true
	m.activeExam = &SwitchExamResponse{
		ActiveExamID: examID,
		ExamName:     "IBPS PO",
		Rating:       1200,
		Message:      "Active exam successfully changed.",
	}
	return m.activeExam, nil
}

func TestSwitchActiveExam(t *testing.T) {
	oldExamID := uuid.New()
	newExamID := uuid.New()
	userID := uuid.New()
	email := "aspirant@examarena.com"

	repo := &mockUserRepo{
		userProfile: &ProfileResponse{
			ID:    userID,
			Name:  "Aspirant",
			Email: &email,
			ActiveExam: &ExamOverview{
				ID:         oldExamID,
				Name:       "SSC CGL",
				Category:   "SSC",
				UserRating: 1350,
				WinStreak:  4,
			},
		},
	}

	service := NewService(repo, nil) // nil redis for unit test
	res, err := service.SwitchActiveExam(context.Background(), userID, newExamID)
	if err != nil {
		t.Fatalf("Unexpected error switching exam: %v", err)
	}

	if res.ActiveExamID != newExamID {
		t.Errorf("Expected new active exam ID %s, got %s", newExamID, res.ActiveExamID)
	}

	if !repo.examSwitched {
		t.Errorf("Expected repository SwitchActiveExam to be invoked")
	}
}

