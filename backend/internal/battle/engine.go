package battle

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/examarena/backend/internal/question"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

var (
	ErrNotYourTurn     = errors.New("answer already submitted for this question")
	ErrDeadlineExpired = errors.New("answer deadline has expired")
)

type EventBroadcaster func(battleID uuid.UUID, eventType string, payload interface{})

type PlayerState struct {
	UserID         uuid.UUID
	Rating         int
	CurrentScore   float64
	CorrectCount   int
	TotalTimeMS    int
	IsReady        bool
	HasAnsweredQ   bool
	LastAnswer     *AnswerSubmission
	ReconnectToken string
}

type ActiveBattleRoom struct {
	ID        uuid.UUID
	ExamID    uuid.UUID
	GameMode  string
	Status    string
	CreatedAt time.Time

	P1 *PlayerState
	P2 *PlayerState

	Questions         []question.QuestionDTO
	CurrentQIndex     int
	CurrentDeadline   time.Time
	QuestionStartTime time.Time

	mu          sync.RWMutex
	cancelTimer context.CancelFunc
}

type BattleEngine struct {
	repo         Repository
	questionRepo question.Repository
	redisClient  *goredis.Client
	broadcast    EventBroadcaster

	roomsMu sync.RWMutex
	rooms   map[uuid.UUID]*ActiveBattleRoom
}

func NewBattleEngine(repo Repository, questionRepo question.Repository, redisClient *goredis.Client, broadcast EventBroadcaster) *BattleEngine {
	return &BattleEngine{
		repo:         repo,
		questionRepo: questionRepo,
		redisClient:  redisClient,
		broadcast:    broadcast,
		rooms:        make(map[uuid.UUID]*ActiveBattleRoom),
	}
}

func (e *BattleEngine) CreateBattleRoom(ctx context.Context, examID uuid.UUID, mode string, p1ID, p2ID uuid.UUID, p1Rating, p2Rating int) (*uuid.UUID, error) {
	// 1. Fetch 5 random questions for Quick Duel, 10 for Classic Duel
	count := 5
	if mode == "CLASSIC_DUEL" {
		count = 10
	}
	questions, err := e.questionRepo.GetRandomQuestionsForExam(ctx, examID, count, true)
	if err != nil || len(questions) == 0 {
		return nil, fmt.Errorf("could not fetch questions for exam: %w", err)
	}

	var qIDs []uuid.UUID
	for _, q := range questions {
		qIDs = append(qIDs, q.ID)
	}

	// 2. Persist initial battle in PostgreSQL
	battleID, err := e.repo.CreateBattleRecord(ctx, examID, mode, p1ID, p2ID, qIDs)
	if err != nil {
		return nil, err
	}

	p1Token := uuid.New().String()
	p2Token := uuid.New().String()

	room := &ActiveBattleRoom{
		ID:        *battleID,
		ExamID:    examID,
		GameMode:  mode,
		Status:    "MATCHED",
		CreatedAt: time.Now(),
		P1: &PlayerState{
			UserID:         p1ID,
			Rating:         p1Rating,
			ReconnectToken: p1Token,
		},
		P2: &PlayerState{
			UserID:         p2ID,
			Rating:         p2Rating,
			ReconnectToken: p2Token,
		},
		Questions:     questions,
		CurrentQIndex: -1,
	}

	e.roomsMu.Lock()
	e.rooms[*battleID] = room
	e.roomsMu.Unlock()

	// Cache reconnect tokens in Redis (10-min TTL)
	if e.redisClient != nil {
		e.redisClient.Set(ctx, fmt.Sprintf("battle:%s:reconnect:%s", battleID, p1ID), p1Token, 10*time.Minute)
		e.redisClient.Set(ctx, fmt.Sprintf("battle:%s:reconnect:%s", battleID, p2ID), p2Token, 10*time.Minute)
	}

	// Broadcast battle_matched
	e.broadcast(*battleID, "battle_matched", map[string]interface{}{
		"battle_id": battleID,
		"exam_id":   examID,
		"game_mode": mode,
		"p1_id":     p1ID,
		"p2_id":     p2ID,
	})

	return battleID, nil
}

func (e *BattleEngine) MarkPlayerReady(ctx context.Context, battleID, userID uuid.UUID) error {
	e.roomsMu.RLock()
	room, exists := e.rooms[battleID]
	e.roomsMu.RUnlock()

	if !exists {
		return ErrBattleNotFound
	}

	room.mu.Lock()
	if room.P1.UserID == userID {
		room.P1.IsReady = true
	} else if room.P2.UserID == userID {
		room.P2.IsReady = true
	}

	bothReady := room.P1.IsReady && room.P2.IsReady
	room.mu.Unlock()

	if bothReady && room.Status == "MATCHED" {
		room.Status = "STARTING"
		// 3-second countdown before delivering Q1
		e.broadcast(battleID, "battle_starting", map[string]interface{}{
			"battle_id":         battleID,
			"countdown_seconds": 3,
			"total_questions":   len(room.Questions),
		})

		time.AfterFunc(3*time.Second, func() {
			e.deliverNextQuestion(context.Background(), battleID)
		})
	}

	return nil
}

func (e *BattleEngine) deliverNextQuestion(ctx context.Context, battleID uuid.UUID) {
	e.roomsMu.RLock()
	room, exists := e.rooms[battleID]
	e.roomsMu.RUnlock()

	if !exists {
		return
	}

	room.mu.Lock()
	room.CurrentQIndex++

	// Check if all questions are finished
	if room.CurrentQIndex >= len(room.Questions) {
		room.mu.Unlock()
		e.completeBattle(ctx, battleID)
		return
	}

	q := room.Questions[room.CurrentQIndex]
	durationSec := 30
	room.QuestionStartTime = time.Now()
	deadline := room.QuestionStartTime.Add(time.Duration(durationSec)*time.Second + 500*time.Millisecond) // 500ms network buffer
	room.CurrentDeadline = deadline

	// Reset player question state
	room.P1.HasAnsweredQ = false
	room.P1.LastAnswer = nil
	room.P2.HasAnsweredQ = false
	room.P2.LastAnswer = nil

	// Prepare options WITHOUT is_correct for anti-cheat
	var clientOptions []Option
	for _, o := range q.Options {
		clientOptions = append(clientOptions, Option{
			ID:          o.ID,
			OptionLabel: o.OptionLabel,
			OptionText:  o.OptionText,
		})
	}

	payload := BattleQuestionDTO{
		ID:              q.ID,
		QuestionText:    q.QuestionText,
		QuestionType:    q.QuestionType,
		SequenceNumber:  room.CurrentQIndex + 1,
		DurationSeconds: durationSec,
		Marks:           q.Marks,
		Options:         clientOptions,
		Deadline:        deadline,
	}
	room.mu.Unlock()

	// Broadcast question_received
	e.broadcast(battleID, "question_received", payload)

	// Set authoritative server timer: when deadline hits, evaluate question results
	timerCtx, cancel := context.WithCancel(context.Background())
	room.cancelTimer = cancel

	time.AfterFunc(time.Duration(durationSec)*time.Second+500*time.Millisecond, func() {
		select {
		case <-timerCtx.Done():
			return // Timer was cancelled because both answered early
		default:
			e.evaluateCurrentQuestion(context.Background(), battleID)
		}
	})
}

func (e *BattleEngine) SubmitAnswer(ctx context.Context, battleID, userID uuid.UUID, sub AnswerSubmission) error {
	e.roomsMu.RLock()
	room, exists := e.rooms[battleID]
	e.roomsMu.RUnlock()

	if !exists {
		return ErrBattleNotFound
	}

	room.mu.Lock()
	if time.Now().After(room.CurrentDeadline) {
		room.mu.Unlock()
		return ErrDeadlineExpired
	}

	var player *PlayerState
	var isP1 bool
	if room.P1.UserID == userID {
		player = room.P1
		isP1 = true
	} else if room.P2.UserID == userID {
		player = room.P2
		isP1 = false
	} else {
		room.mu.Unlock()
		return errors.New("unauthorized player")
	}

	if player.HasAnsweredQ {
		room.mu.Unlock()
		return ErrNotYourTurn
	}

	player.HasAnsweredQ = true
	player.LastAnswer = &sub

	// Notify peer that opponent has made their move
	bothAnswered := room.P1.HasAnsweredQ && room.P2.HasAnsweredQ
	room.mu.Unlock()

	opponentID := room.P2.UserID
	if !isP1 {
		opponentID = room.P1.UserID
	}
	e.broadcast(battleID, "opponent_progress", map[string]interface{}{
		"battle_id":         battleID,
		"opponent_answered": true,
		"opponent_id":       opponentID,
	})

	// If both players have answered, cancel the remaining timer and evaluate immediately!
	if bothAnswered {
		if room.cancelTimer != nil {
			room.cancelTimer()
		}
		go e.evaluateCurrentQuestion(context.Background(), battleID)
	}

	return nil
}

func (e *BattleEngine) evaluateCurrentQuestion(ctx context.Context, battleID uuid.UUID) {
	e.roomsMu.RLock()
	room, exists := e.rooms[battleID]
	e.roomsMu.RUnlock()

	if !exists {
		return
	}

	room.mu.Lock()
	q := room.Questions[room.CurrentQIndex]

	// Find correct option ID and explanation
	var correctOptID uuid.UUID
	for _, o := range q.Options {
		if o.IsCorrect {
			correctOptID = o.ID
			break
		}
	}
	explanation := ""
	if q.Explanation != nil {
		explanation = *q.Explanation
	}

	// Score P1
	p1Summary := e.gradePlayerAnswer(room.P1, q.ID, correctOptID, 30, room.QuestionStartTime)
	room.P1.CurrentScore += p1Summary.TotalScore
	if p1Summary.IsCorrect {
		room.P1.CorrectCount++
	}
	room.P1.TotalTimeMS += p1Summary.ResponseTimeMS

	// Score P2
	p2Summary := e.gradePlayerAnswer(room.P2, q.ID, correctOptID, 30, room.QuestionStartTime)
	room.P2.CurrentScore += p2Summary.TotalScore
	if p2Summary.IsCorrect {
		room.P2.CorrectCount++
	}
	room.P2.TotalTimeMS += p2Summary.ResponseTimeMS

	payload := QuestionResultPayload{
		SequenceNumber:  room.CurrentQIndex + 1,
		QuestionID:      q.ID,
		CorrectOptionID: correctOptID,
		Explanation:     explanation,
		P1Result:        p1Summary,
		P2Result:        p2Summary,
	}
	room.mu.Unlock()

	// Persist both answers in PostgreSQL asynchronously
	go func() {
		var p1Opt *uuid.UUID
		if room.P1.LastAnswer != nil {
			p1Opt = room.P1.LastAnswer.SelectedOptionID
		}
		_ = e.repo.RecordAnswer(context.Background(), battleID, q.ID, room.P1.UserID, p1Opt, nil, p1Summary.IsCorrect, p1Summary.ResponseTimeMS, p1Summary.ScoreAwarded, p1Summary.SpeedBonus)

		var p2Opt *uuid.UUID
		if room.P2.LastAnswer != nil {
			p2Opt = room.P2.LastAnswer.SelectedOptionID
		}
		_ = e.repo.RecordAnswer(context.Background(), battleID, q.ID, room.P2.UserID, p2Opt, nil, p2Summary.IsCorrect, p2Summary.ResponseTimeMS, p2Summary.ScoreAwarded, p2Summary.SpeedBonus)
	}()

	// Broadcast question_result
	e.broadcast(battleID, "question_result", payload)

	// Wait 3 seconds for result animation, then deliver next question
	time.AfterFunc(3*time.Second, func() {
		e.deliverNextQuestion(context.Background(), battleID)
	})
}

func (e *BattleEngine) gradePlayerAnswer(p *PlayerState, qID, correctOptID uuid.UUID, durationSec int, qStartTime time.Time) PlayerAnswerSummary {
	summary := PlayerAnswerSummary{
		UserID: p.UserID,
	}

	if p.LastAnswer != nil && p.LastAnswer.SelectedOptionID != nil {
		summary.SelectedOption = p.LastAnswer.SelectedOptionID

		if p.LastAnswer.ResponseTimeMS > 0 && p.LastAnswer.ResponseTimeMS <= (durationSec+1)*1000 {
			summary.ResponseTimeMS = p.LastAnswer.ResponseTimeMS
		} else if !qStartTime.IsZero() {
			elapsed := int(p.LastAnswer.ClientTimestamp.Sub(qStartTime).Milliseconds())
			if elapsed < 100 {
				elapsed = 100
			}
			if elapsed > durationSec*1000 {
				elapsed = durationSec * 1000
			}
			summary.ResponseTimeMS = elapsed
		} else {
			summary.ResponseTimeMS = 1200
		}

		if *p.LastAnswer.SelectedOptionID == correctOptID {
			summary.IsCorrect = true
			summary.ScoreAwarded = BaseCorrectScore
			summary.SpeedBonus = CalculateSpeedBonus(true, summary.ResponseTimeMS, durationSec)
			summary.TotalScore = summary.ScoreAwarded + summary.SpeedBonus
		}
	}

	return summary
}

func (e *BattleEngine) completeBattle(ctx context.Context, battleID uuid.UUID) {
	e.roomsMu.Lock()
	room, exists := e.rooms[battleID]
	if !exists {
		e.roomsMu.Unlock()
		return
	}
	delete(e.rooms, battleID)
	e.roomsMu.Unlock()

	room.mu.Lock()
	room.Status = "COMPLETED"

	// Apply 4-tier tie breaking
	winnerCode := DetermineWinner(
		room.P1.CurrentScore, room.P2.CurrentScore,
		room.P1.CorrectCount, room.P2.CorrectCount,
		room.P1.TotalTimeMS, room.P2.TotalTimeMS,
	)

	var winnerID *uuid.UUID
	scoreA := 0.5
	isDraw := true

	if winnerCode == 1 {
		winnerID = &room.P1.UserID
		scoreA = 1.0
		isDraw = false
	} else if winnerCode == 2 {
		winnerID = &room.P2.UserID
		scoreA = 0.0
		isDraw = false
	}

	// Calculate Elo changes
	deltaP1, deltaP2, newP1, newP2 := CalculateEloRatings(room.P1.Rating, room.P2.Rating, scoreA)

	payload := BattleCompletedPayload{
		BattleID:       battleID,
		WinnerID:       winnerID,
		IsDraw:         isDraw,
		P1FinalScore:   room.P1.CurrentScore,
		P2FinalScore:   room.P2.CurrentScore,
		P1RatingChange: deltaP1,
		P2RatingChange: deltaP2,
		P1NewRating:    newP1,
		P2NewRating:    newP2,
		XPEarned:       100,
	}
	room.mu.Unlock()

	// Persist to PostgreSQL
	_ = e.repo.FinalizeBattle(ctx, battleID, winnerID, room.P1.CurrentScore, room.P2.CurrentScore, deltaP1, deltaP2)

	// Broadcast battle_completed
	e.broadcast(battleID, "battle_completed", payload)
}

