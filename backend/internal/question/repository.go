package question

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrQuestionNotFound = errors.New("question not found")
	ErrInvalidQuestion  = errors.New("invalid question data or options")
)

type Repository interface {
	CreateQuestion(ctx context.Context, req CreateQuestionRequest) (*QuestionDTO, error)
	GetQuestionByID(ctx context.Context, id uuid.UUID, includeCorrect bool) (*QuestionDTO, error)
	ListQuestions(ctx context.Context, filter QuestionFilter, includeCorrect bool) ([]QuestionDTO, int64, error)
	GetRandomQuestionsForExam(ctx context.Context, examID uuid.UUID, count int, includeCorrect bool) ([]QuestionDTO, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status string) error
	BulkImport(ctx context.Context, items []BulkImportItem) (*BulkImportResponse, error)
}

type pgRepository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) Repository {
	return &pgRepository{db: db}
}

func (r *pgRepository) CreateQuestion(ctx context.Context, req CreateQuestionRequest) (*QuestionDTO, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if req.Language == "" {
		req.Language = "en"
	}

	// 1. Insert into questions
	var questionID uuid.UUID
	insertQ := `
		INSERT INTO questions (question_text, question_type, difficulty, explanation, language, status)
		VALUES ($1, $2, $3, $4, $5, 'PUBLISHED')
		RETURNING id
	`
	err = tx.QueryRow(ctx, insertQ, req.QuestionText, req.QuestionType, req.Difficulty, req.Explanation, req.Language).Scan(&questionID)
	if err != nil {
		return nil, err
	}

	// 2. Insert Options
	var options []OptionDTO
	insertOpt := `
		INSERT INTO question_options (question_id, option_label, option_text, is_correct, sort_order)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, option_label, option_text, is_correct, sort_order
	`
	for i, opt := range req.Options {
		var o OptionDTO
		sortOrder := opt.SortOrder
		if sortOrder == 0 {
			sortOrder = i + 1
		}
		err = tx.QueryRow(ctx, insertOpt, questionID, opt.OptionLabel, opt.OptionText, opt.IsCorrect, sortOrder).Scan(
			&o.ID, &o.OptionLabel, &o.OptionText, &o.IsCorrect, &o.SortOrder,
		)
		if err != nil {
			return nil, err
		}
		options = append(options, o)
	}

	// 3. Map to Exams in junction table
	insertExamQ := `
		INSERT INTO exam_questions (exam_id, question_id, marks, negative_marks, source_year)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (exam_id, question_id) DO NOTHING
	`
	for _, examID := range req.ExamIDs {
		marks := req.Marks
		if marks == 0 {
			marks = 2.00
		}
		_, err = tx.Exec(ctx, insertExamQ, examID, questionID, marks, req.NegativeMarks, req.SourceYear)
		if err != nil {
			return nil, err
		}
	}

	// 4. Map to Topics
	insertTopic := `
		INSERT INTO question_topics (question_id, topic_id)
		VALUES ($1, $2)
		ON CONFLICT (question_id, topic_id) DO NOTHING
	`
	for _, topicID := range req.TopicIDs {
		_, err = tx.Exec(ctx, insertTopic, questionID, topicID)
		if err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &QuestionDTO{
		ID:            questionID,
		QuestionText:  req.QuestionText,
		QuestionType:  req.QuestionType,
		Difficulty:    req.Difficulty,
		Explanation:   &req.Explanation,
		Language:      req.Language,
		Status:        "PUBLISHED",
		Marks:         req.Marks,
		NegativeMarks: req.NegativeMarks,
		Options:       options,
	}, nil
}

func (r *pgRepository) GetQuestionByID(ctx context.Context, id uuid.UUID, includeCorrect bool) (*QuestionDTO, error) {
	qQuery := `
		SELECT id, question_text, question_type, difficulty, explanation, language, status, created_at
		FROM questions
		WHERE id = $1
	`
	var q QuestionDTO
	err := r.db.QueryRow(ctx, qQuery, id).Scan(
		&q.ID, &q.QuestionText, &q.QuestionType, &q.Difficulty, &q.Explanation, &q.Language, &q.Status, &q.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrQuestionNotFound
		}
		return nil, err
	}

	// If player view, omit explanation until answered
	if !includeCorrect {
		q.Explanation = nil
	}

	// Fetch options
	optQuery := `
		SELECT id, option_label, option_text, is_correct, sort_order
		FROM question_options
		WHERE question_id = $1
		ORDER BY sort_order ASC
	`
	rows, err := r.db.Query(ctx, optQuery, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var o OptionDTO
		if err := rows.Scan(&o.ID, &o.OptionLabel, &o.OptionText, &o.IsCorrect, &o.SortOrder); err != nil {
			return nil, err
		}
		if !includeCorrect {
			o.IsCorrect = false
		}
		q.Options = append(q.Options, o)
	}

	return &q, nil
}

func (r *pgRepository) ListQuestions(ctx context.Context, filter QuestionFilter, includeCorrect bool) ([]QuestionDTO, int64, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}

	query := `
		SELECT DISTINCT q.id, q.question_text, q.question_type, q.difficulty, q.explanation, q.language, q.status, q.created_at
		FROM questions q
		LEFT JOIN exam_questions eq ON eq.question_id = q.id
		LEFT JOIN question_topics qt ON qt.question_id = q.id
		WHERE ($1::uuid IS NULL OR eq.exam_id = $1)
		  AND ($2::text IS NULL OR q.difficulty::text = $2)
		  AND ($3::text IS NULL OR q.status::text = $3)
		ORDER BY q.created_at DESC
		LIMIT $4 OFFSET $5
	`
	var diffStr *string
	if filter.Difficulty != nil {
		diffStr = filter.Difficulty
	}
	var statusStr *string
	if filter.Status != nil {
		statusStr = filter.Status
	}

	rows, err := r.db.Query(ctx, query, filter.ExamID, diffStr, statusStr, limit, filter.Offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var questions []QuestionDTO
	for rows.Next() {
		var q QuestionDTO
		if err := rows.Scan(&q.ID, &q.QuestionText, &q.QuestionType, &q.Difficulty, &q.Explanation, &q.Language, &q.Status, &q.CreatedAt); err != nil {
			return nil, 0, err
		}
		if !includeCorrect {
			q.Explanation = nil
		}
		questions = append(questions, q)
	}

	// For each question, load options
	for i := range questions {
		optRows, err := r.db.Query(ctx, "SELECT id, option_label, option_text, is_correct, sort_order FROM question_options WHERE question_id = $1 ORDER BY sort_order ASC", questions[i].ID)
		if err == nil {
			for optRows.Next() {
				var o OptionDTO
				if err := optRows.Scan(&o.ID, &o.OptionLabel, &o.OptionText, &o.IsCorrect, &o.SortOrder); err == nil {
					if !includeCorrect {
						o.IsCorrect = false
					}
					questions[i].Options = append(questions[i].Options, o)
				}
			}
			optRows.Close()
		}
	}

	return questions, int64(len(questions)), nil
}

func (r *pgRepository) GetRandomQuestionsForExam(ctx context.Context, examID uuid.UUID, count int, includeCorrect bool) ([]QuestionDTO, error) {
	query := `
		SELECT q.id, q.question_text, q.question_type, q.difficulty, q.explanation, q.language, q.status,
		       eq.marks, eq.negative_marks, eq.source_year
		FROM questions q
		INNER JOIN exam_questions eq ON eq.question_id = q.id
		WHERE eq.exam_id = $1 AND q.status = 'PUBLISHED'
		ORDER BY RANDOM()
		LIMIT $2
	`
	rows, err := r.db.Query(ctx, query, examID, count)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var questions []QuestionDTO
	for rows.Next() {
		var q QuestionDTO
		if err := rows.Scan(&q.ID, &q.QuestionText, &q.QuestionType, &q.Difficulty, &q.Explanation, &q.Language, &q.Status, &q.Marks, &q.NegativeMarks, &q.SourceYear); err != nil {
			return nil, err
		}
		if !includeCorrect {
			q.Explanation = nil
		}
		questions = append(questions, q)
	}

	// Load options for each question
	for i := range questions {
		optRows, err := r.db.Query(ctx, "SELECT id, option_label, option_text, is_correct, sort_order FROM question_options WHERE question_id = $1 ORDER BY sort_order ASC", questions[i].ID)
		if err != nil {
			return nil, err
		}
		for optRows.Next() {
			var o OptionDTO
			if err := optRows.Scan(&o.ID, &o.OptionLabel, &o.OptionText, &o.IsCorrect, &o.SortOrder); err != nil {
				optRows.Close()
				return nil, err
			}
			if !includeCorrect {
				o.IsCorrect = false
			}
			questions[i].Options = append(questions[i].Options, o)
		}
		optRows.Close()
	}

	return questions, nil
}

func (r *pgRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status string) error {
	query := `UPDATE questions SET status = $1, updated_at = now() WHERE id = $2`
	_, err := r.db.Exec(ctx, query, status, id)
	return err
}

func (r *pgRepository) BulkImport(ctx context.Context, items []BulkImportItem) (*BulkImportResponse, error) {
	resp := &BulkImportResponse{
		TotalProcessed: len(items),
	}
	if len(items) == 0 {
		return resp, nil
	}

	type qRow struct {
		id          uuid.UUID
		text        string
		qType       string
		diff        string
		explanation string
	}

	type optRow struct {
		id         uuid.UUID
		questionID uuid.UUID
		label      string
		text       string
		isCorrect  bool
		sortOrder  int
	}

	type eqRow struct {
		examID        uuid.UUID
		questionID    uuid.UUID
		marks         float64
		negativeMarks float64
		sourceYear    string
	}

	var questions []qRow
	var options []optRow
	var examQuestions []eqRow

	examCache := make(map[string]uuid.UUID)

	for i, item := range items {
		rowNum := strconv.Itoa(i + 1)

		if strings.TrimSpace(item.QuestionText) == "" {
			resp.Errors = append(resp.Errors, "Row "+rowNum+": question_text cannot be empty")
			continue
		}

		if len(item.Options) < 2 {
			resp.Errors = append(resp.Errors, "Row "+rowNum+": question must have at least 2 options")
			continue
		}

		hasCorrect := false
		for _, opt := range item.Options {
			if opt.IsCorrect {
				hasCorrect = true
				break
			}
		}
		if !hasCorrect {
			resp.Errors = append(resp.Errors, "Row "+rowNum+": question must have at least one correct option")
			continue
		}

		// Resolve exam ID with caching
		examID, found := examCache[item.ExamCode]
		if !found {
			err := r.db.QueryRow(ctx, "SELECT id FROM exams WHERE name ILIKE $1 OR category ILIKE $1 LIMIT 1", "%"+item.ExamCode+"%").Scan(&examID)
			if err != nil {
				resp.Errors = append(resp.Errors, "Row "+rowNum+": Exam not found matching "+item.ExamCode)
				continue
			}
			examCache[item.ExamCode] = examID
		}

		qID := uuid.New()
		qType := item.QuestionType
		if qType == "" {
			qType = "MCQ_SINGLE"
		}
		difficulty := item.Difficulty
		if difficulty == "" {
			difficulty = "MEDIUM"
		}
		marks := item.Marks
		if marks == 0 {
			marks = 2.00
		}

		questions = append(questions, qRow{
			id:          qID,
			text:        item.QuestionText,
			qType:       qType,
			diff:        difficulty,
			explanation: item.Explanation,
		})

		for idx, opt := range item.Options {
			sortOrder := opt.SortOrder
			if sortOrder == 0 {
				sortOrder = idx + 1
			}
			options = append(options, optRow{
				id:         uuid.New(),
				questionID: qID,
				label:      opt.OptionLabel,
				text:       opt.OptionText,
				isCorrect:  opt.IsCorrect,
				sortOrder:  sortOrder,
			})
		}

		examQuestions = append(examQuestions, eqRow{
			examID:        examID,
			questionID:    qID,
			marks:         marks,
			negativeMarks: item.NegativeMarks,
			sourceYear:    item.SourceYear,
		})
	}

	if len(questions) == 0 {
		return resp, nil
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to start database transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// 1. Bulk insert questions in batches
	const qBatchSize = 200
	for i := 0; i < len(questions); i += qBatchSize {
		end := i + qBatchSize
		if end > len(questions) {
			end = len(questions)
		}
		chunk := questions[i:end]

		var sb strings.Builder
		sb.WriteString("INSERT INTO questions (id, question_text, question_type, difficulty, explanation, language, status) VALUES ")
		args := make([]interface{}, 0, len(chunk)*5)
		for j, q := range chunk {
			if j > 0 {
				sb.WriteString(", ")
			}
			base := j * 5
			fmt.Fprintf(&sb, "($%d, $%d, $%d, $%d, $%d, 'en', 'PUBLISHED')", base+1, base+2, base+3, base+4, base+5)
			args = append(args, q.id, q.text, q.qType, q.diff, q.explanation)
		}

		if _, err := tx.Exec(ctx, sb.String(), args...); err != nil {
			return nil, fmt.Errorf("failed to bulk insert questions: %w", err)
		}
	}

	// 2. Bulk insert options in batches
	const optBatchSize = 500
	for i := 0; i < len(options); i += optBatchSize {
		end := i + optBatchSize
		if end > len(options) {
			end = len(options)
		}
		chunk := options[i:end]

		var sb strings.Builder
		sb.WriteString("INSERT INTO question_options (id, question_id, option_label, option_text, is_correct, sort_order) VALUES ")
		args := make([]interface{}, 0, len(chunk)*6)
		for j, o := range chunk {
			if j > 0 {
				sb.WriteString(", ")
			}
			base := j * 6
			fmt.Fprintf(&sb, "($%d, $%d, $%d, $%d, $%d, $%d)", base+1, base+2, base+3, base+4, base+5, base+6)
			args = append(args, o.id, o.questionID, o.label, o.text, o.isCorrect, o.sortOrder)
		}

		if _, err := tx.Exec(ctx, sb.String(), args...); err != nil {
			return nil, fmt.Errorf("failed to bulk insert options: %w", err)
		}
	}

	// 3. Bulk insert exam_questions in batches
	const eqBatchSize = 200
	for i := 0; i < len(examQuestions); i += eqBatchSize {
		end := i + eqBatchSize
		if end > len(examQuestions) {
			end = len(examQuestions)
		}
		chunk := examQuestions[i:end]

		var sb strings.Builder
		sb.WriteString("INSERT INTO exam_questions (exam_id, question_id, marks, negative_marks, source_year) VALUES ")
		args := make([]interface{}, 0, len(chunk)*5)
		for j, eq := range chunk {
			if j > 0 {
				sb.WriteString(", ")
			}
			base := j * 5
			fmt.Fprintf(&sb, "($%d, $%d, $%d, $%d, $%d)", base+1, base+2, base+3, base+4, base+5)
			args = append(args, eq.examID, eq.questionID, eq.marks, eq.negativeMarks, eq.sourceYear)
		}
		sb.WriteString(" ON CONFLICT (exam_id, question_id) DO NOTHING")

		if _, err := tx.Exec(ctx, sb.String(), args...); err != nil {
			return nil, fmt.Errorf("failed to bulk link exam questions: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("transaction commit failed: %w", err)
	}

	resp.TotalImported = len(questions)
	return resp, nil
}

