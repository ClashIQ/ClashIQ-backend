package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/examarena/backend/internal/config"
	"github.com/examarena/backend/pkg/database"
	"github.com/google/uuid"
)

type QuestionOptionImport struct {
	Label     string `json:"label"`
	Text      string `json:"text"`
	IsCorrect bool   `json:"is_correct"`
}

type QuestionPaperItem struct {
	ExamCode      string                 `json:"exam_code"`
	Subject       string                 `json:"subject"`
	Topic         string                 `json:"topic"`
	Section       string                 `json:"section"`
	SourceYear    string                 `json:"source_year"`
	QuestionType  string                 `json:"question_type"`
	Difficulty    string                 `json:"difficulty"`
	QuestionText  string                 `json:"question_text"`
	Marks         float64                `json:"marks"`
	NegativeMarks float64                `json:"negative_marks"`
	Options       []QuestionOptionImport `json:"options"`
	Explanation   string                 `json:"explanation"`
}

func main() {
	filePath := flag.String("file", "", "Path to the JSON question paper file")
	flag.Parse()

	if *filePath == "" {
		log.Fatal("Usage: go run cmd/importer/main.go --file=path/to/paper.json")
	}

	data, err := os.ReadFile(*filePath)
	if err != nil {
		log.Fatalf("Failed to read question paper file: %v", err)
	}

	var questions []QuestionPaperItem
	if err := json.Unmarshal(data, &questions); err != nil {
		log.Fatalf("Invalid JSON structure in question paper: %v", err)
	}

	log.Printf("Loaded %d questions from %s. Connecting to database...", len(questions), *filePath)

	cfg := config.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pool, err := database.NewPostgresPool(ctx, database.Config{
		URL:      cfg.DatabaseURL,
		Host:     cfg.DBHost,
		Port:     cfg.DBPort,
		User:     cfg.DBUser,
		Password: cfg.DBPassword,
		DBName:   cfg.DBName,
		SSLMode:  cfg.DBSSLMode,
	})
	if err != nil {
		log.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}
	defer pool.Close()

	// Begin atomic transaction
	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Fatalf("Failed to start database transaction: %v", err)
	}
	defer tx.Rollback(ctx)

	importedCount := 0
	for i, q := range questions {
		// Validation
		if strings.TrimSpace(q.QuestionText) == "" {
			log.Fatalf("Row %d: question_text cannot be empty", i+1)
		}
		if q.QuestionType == "" {
			q.QuestionType = "MCQ_SINGLE"
		}
		if q.Difficulty == "" {
			q.Difficulty = "MEDIUM"
		}
		if q.Marks == 0 {
			q.Marks = 2.00
		}

		// 1. Resolve or find exam_id by name or code
		var examID uuid.UUID
		examQuery := `SELECT id FROM exams WHERE name ILIKE $1 OR category ILIKE $1 LIMIT 1`
		err := tx.QueryRow(ctx, examQuery, "%"+q.ExamCode+"%").Scan(&examID)
		if err != nil {
			log.Fatalf("Row %d: exam not found matching '%s'", i+1, q.ExamCode)
		}

		// 2. Resolve Subject (upsert)
		var subjectID uuid.UUID
		subjectQuery := `
			INSERT INTO subjects (name, description)
			VALUES ($1, $1)
			ON CONFLICT DO NOTHING;
		`
		_, _ = tx.Exec(ctx, subjectQuery, q.Subject)
		_ = tx.QueryRow(ctx, `SELECT id FROM subjects WHERE name = $1 LIMIT 1`, q.Subject).Scan(&subjectID)

		// 3. Resolve Topic (upsert)
		var topicID uuid.UUID
		if q.Topic != "" && subjectID != uuid.Nil {
			topicQuery := `
				INSERT INTO topics (subject_id, name)
				VALUES ($1, $2)
				ON CONFLICT DO NOTHING;
			`
			_, _ = tx.Exec(ctx, topicQuery, subjectID, q.Topic)
			_ = tx.QueryRow(ctx, `SELECT id FROM topics WHERE subject_id = $1 AND name = $2 LIMIT 1`, subjectID, q.Topic).Scan(&topicID)
		}

		// 4. Insert Question
		var questionID uuid.UUID
		insertQQuery := `
			INSERT INTO questions (question_text, question_type, difficulty, explanation, language, status)
			VALUES ($1, $2, $3, $4, 'en', 'PUBLISHED')
			RETURNING id
		`
		err = tx.QueryRow(ctx, insertQQuery, q.QuestionText, q.QuestionType, q.Difficulty, q.Explanation).Scan(&questionID)
		if err != nil {
			log.Fatalf("Row %d: failed to insert question: %v", i+1, err)
		}

		// 5. Insert Options
		for sortOrder, opt := range q.Options {
			insertOptQuery := `
				INSERT INTO question_options (question_id, option_label, option_text, is_correct, sort_order)
				VALUES ($1, $2, $3, $4, $5)
			`
			_, err = tx.Exec(ctx, insertOptQuery, questionID, opt.Label, opt.Text, opt.IsCorrect, sortOrder+1)
			if err != nil {
				log.Fatalf("Row %d: failed to insert option %s: %v", i+1, opt.Label, err)
			}
		}

		// 6. Link to Exam (exam_questions junction table)
		insertExamQQuery := `
			INSERT INTO exam_questions (exam_id, question_id, marks, negative_marks, source_year)
			VALUES ($1, $2, $3, $4, $5)
		`
		_, err = tx.Exec(ctx, insertExamQQuery, examID, questionID, q.Marks, q.NegativeMarks, q.SourceYear)
		if err != nil {
			log.Fatalf("Row %d: failed to link question to exam: %v", i+1, err)
		}

		// 7. Link to Topic if available
		if topicID != uuid.Nil {
			insertTopicQQuery := `
				INSERT INTO question_topics (question_id, topic_id)
				VALUES ($1, $2)
				ON CONFLICT DO NOTHING
			`
			_, _ = tx.Exec(ctx, insertTopicQQuery, questionID, topicID)
		}

		importedCount++
	}

	if err := tx.Commit(ctx); err != nil {
		log.Fatalf("Transaction commit failed: %v", err)
	}

	fmt.Printf("\n Successfully imported %d questions with answers and explanations into PostgreSQL!\n", importedCount)
}

