package leaderboard

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	GetGlobalLeaderboard(ctx context.Context, limit, offset int) ([]GlobalLeaderboardEntry, error)
	GetExamLeaderboard(ctx context.Context, examID uuid.UUID, limit, offset int) ([]ExamLeaderboardEntry, error)
	GetUserAnalytics(ctx context.Context, userID uuid.UUID) (*UserAnalyticsResponse, error)
	GetTopicAnalytics(ctx context.Context, userID uuid.UUID) ([]TopicAnalyticsItem, error)
}

type pgRepository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) Repository {
	return &pgRepository{db: db}
}

func (r *pgRepository) GetGlobalLeaderboard(ctx context.Context, limit, offset int) ([]GlobalLeaderboardEntry, error) {
	if limit <= 0 {
		limit = 20
	}

	query := `
		SELECT u.id, u.name, u.avatar_url, ux.total_xp, ux.current_level
		FROM user_xp ux
		INNER JOIN users u ON u.id = ux.user_id
		ORDER BY ux.total_xp DESC
		LIMIT $1 OFFSET $2
	`
	rows, err := r.db.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []GlobalLeaderboardEntry
	rank := offset + 1
	for rows.Next() {
		var e GlobalLeaderboardEntry
		e.Rank = rank
		rank++
		if err := rows.Scan(&e.UserID, &e.Name, &e.AvatarURL, &e.XP, &e.Level); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}

	return entries, nil
}

func (r *pgRepository) GetExamLeaderboard(ctx context.Context, examID uuid.UUID, limit, offset int) ([]ExamLeaderboardEntry, error) {
	if limit <= 0 {
		limit = 20
	}

	query := `
		SELECT ur.user_id, u.name, u.avatar_url, ur.rating, ur.total_battles, ur.wins, ur.win_streak
		FROM user_ratings ur
		INNER JOIN users u ON u.id = ur.user_id
		WHERE ur.exam_id = $1
		ORDER BY ur.rating DESC
		LIMIT $2 OFFSET $3
	`
	rows, err := r.db.Query(ctx, query, examID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []ExamLeaderboardEntry
	rank := offset + 1
	for rows.Next() {
		var e ExamLeaderboardEntry
		e.Rank = rank
		rank++
		if err := rows.Scan(&e.UserID, &e.Name, &e.AvatarURL, &e.Rating, &e.TotalBattles, &e.Wins, &e.WinStreak); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}

	return entries, nil
}

func (r *pgRepository) GetUserAnalytics(ctx context.Context, userID uuid.UUID) (*UserAnalyticsResponse, error) {
	// Aggregate ratings stats
	query := `
		SELECT 
			COALESCE(SUM(total_battles), 0),
			COALESCE(SUM(wins), 0),
			COALESCE(SUM(losses), 0),
			COALESCE(SUM(draws), 0)
		FROM user_ratings
		WHERE user_id = $1
	`
	var (
		totalBattles int
		wins         int
		losses       int
		draws        int
	)
	_ = r.db.QueryRow(ctx, query, userID).Scan(&totalBattles, &wins, &losses, &draws)

	winRate := 0.0
	if totalBattles > 0 {
		winRate = (float64(wins) / float64(totalBattles)) * 100.0
	}

	// Accuracy & Average Response Time from battle_answers
	ansQuery := `
		SELECT 
			COUNT(*),
			COALESCE(SUM(CASE WHEN is_correct THEN 1 ELSE 0 END), 0),
			COALESCE(AVG(response_time_ms), 0)
		FROM battle_answers
		WHERE user_id = $1
	`
	var (
		totalAnswered int
		correctCount  int
		avgResponseMS float64
	)
	_ = r.db.QueryRow(ctx, ansQuery, userID).Scan(&totalAnswered, &correctCount, &avgResponseMS)

	accuracy := 0.0
	if totalAnswered > 0 {
		accuracy = (float64(correctCount) / float64(totalAnswered)) * 100.0
	}

	// Total XP
	var (
		totalXP int
		level   int
	)
	_ = r.db.QueryRow(ctx, "SELECT total_xp, current_level FROM user_xp WHERE user_id = $1", userID).Scan(&totalXP, &level)

	return &UserAnalyticsResponse{
		TotalBattles:      totalBattles,
		Wins:              wins,
		Losses:            losses,
		Draws:             draws,
		WinRatePercent:    winRate,
		AverageResponseMS: int(avgResponseMS),
		OverallAccuracy:   accuracy,
		TotalXPEarned:     totalXP,
		CurrentLevel:      level,
	}, nil
}

func (r *pgRepository) GetTopicAnalytics(ctx context.Context, userID uuid.UUID) ([]TopicAnalyticsItem, error) {
	query := `
		SELECT 
			t.id, t.name, s.name,
			COUNT(ba.id),
			SUM(CASE WHEN ba.is_correct THEN 1 ELSE 0 END)
		FROM battle_answers ba
		INNER JOIN question_topics qt ON qt.question_id = ba.question_id
		INNER JOIN topics t ON t.id = qt.topic_id
		INNER JOIN subjects s ON s.id = t.subject_id
		WHERE ba.user_id = $1
		GROUP BY t.id, t.name, s.name
		ORDER BY COUNT(ba.id) DESC
	`
	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var topics []TopicAnalyticsItem
	for rows.Next() {
		var item TopicAnalyticsItem
		if err := rows.Scan(&item.TopicID, &item.TopicName, &item.SubjectName, &item.TotalAnswered, &item.CorrectCount); err != nil {
			return nil, err
		}
		if item.TotalAnswered > 0 {
			item.AccuracyPercent = (float64(item.CorrectCount) / float64(item.TotalAnswered)) * 100.0
		}
		// Weak topic flag if accuracy < 50%
		if item.AccuracyPercent < 50.0 && item.TotalAnswered >= 3 {
			item.IsWeakTopic = true
		}
		topics = append(topics, item)
	}

	return topics, nil
}

