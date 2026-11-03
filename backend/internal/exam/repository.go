package exam

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrExamNotFound = errors.New("exam not found")

type Repository interface {
	ListActiveExams(ctx context.Context) ([]ExamDTO, error)
	GetExamByID(ctx context.Context, id uuid.UUID) (*ExamDTO, error)
	GetExamSubjects(ctx context.Context, examID uuid.UUID) ([]SubjectDTO, error)
	GetExamSections(ctx context.Context, examID uuid.UUID) ([]SectionDTO, error)
}

type pgRepository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) Repository {
	return &pgRepository{db: db}
}

func (r *pgRepository) ListActiveExams(ctx context.Context) ([]ExamDTO, error) {
	query := `
		SELECT id, name, category, COALESCE(description, ''), status
		FROM exams
		WHERE status = 'ACTIVE'
		ORDER BY category ASC, name ASC
	`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var exams []ExamDTO
	for rows.Next() {
		var e ExamDTO
		if err := rows.Scan(&e.ID, &e.Name, &e.Category, &e.Description, &e.Status); err != nil {
			return nil, err
		}
		exams = append(exams, e)
	}

	return exams, nil
}

func (r *pgRepository) GetExamByID(ctx context.Context, id uuid.UUID) (*ExamDTO, error) {
	query := `
		SELECT id, name, category, COALESCE(description, ''), status
		FROM exams
		WHERE id = $1
	`
	var e ExamDTO
	err := r.db.QueryRow(ctx, query, id).Scan(&e.ID, &e.Name, &e.Category, &e.Description, &e.Status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrExamNotFound
		}
		return nil, err
	}
	return &e, nil
}

func (r *pgRepository) GetExamSubjects(ctx context.Context, examID uuid.UUID) ([]SubjectDTO, error) {
	query := `
		SELECT s.id, s.name, COALESCE(s.description, '')
		FROM subjects s
		INNER JOIN exam_subjects es ON es.subject_id = s.id
		WHERE es.exam_id = $1
		ORDER BY s.name ASC
	`
	rows, err := r.db.Query(ctx, query, examID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subjects []SubjectDTO
	for rows.Next() {
		var s SubjectDTO
		if err := rows.Scan(&s.ID, &s.Name, &s.Description); err != nil {
			return nil, err
		}
		subjects = append(subjects, s)
	}
	return subjects, nil
}

func (r *pgRepository) GetExamSections(ctx context.Context, examID uuid.UUID) ([]SectionDTO, error) {
	query := `
		SELECT id, exam_id, name, COALESCE(description, ''), sort_order
		FROM exam_sections
		WHERE exam_id = $1
		ORDER BY sort_order ASC
	`
	rows, err := r.db.Query(ctx, query, examID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sections []SectionDTO
	for rows.Next() {
		var s SectionDTO
		if err := rows.Scan(&s.ID, &s.ExamID, &s.Name, &s.Description, &s.SortOrder); err != nil {
			return nil, err
		}
		sections = append(sections, s)
	}
	return sections, nil
}

