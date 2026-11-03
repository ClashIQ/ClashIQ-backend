package practice

import (
	"context"
	"errors"
	"sync"

	"github.com/examarena/backend/internal/question"
	"github.com/google/uuid"
)

var (
	ErrNoQuestionsAvailable = errors.New("no published questions available for this exam/topic")
)

type Service interface {
	StartSession(ctx context.Context, userID uuid.UUID, req StartPracticeRequest) (*PracticeSessionDTO, error)
	GetNextQuestion(ctx context.Context, sessionID uuid.UUID) (*NextQuestionResponse, error)
	SubmitAnswer(ctx context.Context, sessionID uuid.UUID, req SubmitAnswerRequest) (*AnswerResultResponse, error)
	CompleteSession(ctx context.Context, sessionID, userID uuid.UUID) (*PracticeSummaryResponse, error)
}

type practiceService struct {
	repo         Repository
	questionRepo question.Repository

	// In-memory active session queue tracker
	mu           sync.RWMutex
	sessionState map[uuid.UUID]*sessionQueue
}

type sessionQueue struct {
	questions []uuid.UUID
	currIndex int
}

func NewService(repo Repository, questionRepo question.Repository) Service {
	return &practiceService{
		repo:         repo,
		questionRepo: questionRepo,
		sessionState: make(map[uuid.UUID]*sessionQueue),
	}
}

func (s *practiceService) StartSession(ctx context.Context, userID uuid.UUID, req StartPracticeRequest) (*PracticeSessionDTO, error) {
	session, questionIDs, err := s.repo.CreateSession(ctx, userID, req.ExamID, req.SubjectID, req.TopicID, req.QuestionCount)
	if err != nil {
		return nil, err
	}

	if len(questionIDs) == 0 {
		return nil, ErrNoQuestionsAvailable
	}

	s.mu.Lock()
	s.sessionState[session.ID] = &sessionQueue{
		questions: questionIDs,
		currIndex: 0,
	}
	s.mu.Unlock()

	return session, nil
}

func (s *practiceService) GetNextQuestion(ctx context.Context, sessionID uuid.UUID) (*NextQuestionResponse, error) {
	s.mu.RLock()
	sq, exists := s.sessionState[sessionID]
	s.mu.RUnlock()

	if !exists {
		return nil, ErrSessionNotFound
	}

	if sq.currIndex >= len(sq.questions) {
		return nil, ErrSessionFinished
	}

	qID := sq.questions[sq.currIndex]
	q, err := s.questionRepo.GetQuestionByID(ctx, qID, false) // exclude correct answer before submission
	if err != nil {
		return nil, err
	}

	res := &NextQuestionResponse{
		SessionID:          sessionID,
		QuestionIndex:      sq.currIndex + 1,
		TotalQuestions:     len(sq.questions),
		Question:           q,
		RemainingInSession: len(sq.questions) - sq.currIndex - 1,
	}

	return res, nil
}

func (s *practiceService) SubmitAnswer(ctx context.Context, sessionID uuid.UUID, req SubmitAnswerRequest) (*AnswerResultResponse, error) {
	isCorrect, correctOptID, explanation, err := s.repo.VerifyAnswer(ctx, req.QuestionID, req.SelectedOptionID)
	if err != nil {
		return nil, err
	}

	err = s.repo.RecordAnswer(ctx, sessionID, req.QuestionID, req.SelectedOptionID, req.SelectedValue, isCorrect, req.ResponseTimeMS)
	if err != nil {
		return nil, err
	}

	// Advance question pointer
	s.mu.Lock()
	if sq, ok := s.sessionState[sessionID]; ok {
		sq.currIndex++
	}
	s.mu.Unlock()

	return &AnswerResultResponse{
		IsCorrect:       isCorrect,
		CorrectOptionID: correctOptID,
		Explanation:     explanation,
		ResponseTimeMS:  req.ResponseTimeMS,
	}, nil
}

func (s *practiceService) CompleteSession(ctx context.Context, sessionID, userID uuid.UUID) (*PracticeSummaryResponse, error) {
	s.mu.Lock()
	delete(s.sessionState, sessionID)
	s.mu.Unlock()

	return s.repo.CompleteSession(ctx, sessionID, userID)
}

