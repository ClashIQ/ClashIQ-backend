package battle

import (
	"math"
)

const (
	BaseCorrectScore = 100.0
	MaxSpeedBonus    = 50.0
	KFactor          = 32.0
)

// CalculateSpeedBonus awards up to 50 extra points for fast, accurate answers.
func CalculateSpeedBonus(isCorrect bool, responseTimeMS int, durationSeconds int) float64 {
	if !isCorrect || responseTimeMS < 0 || durationSeconds <= 0 {
		return 0.0
	}

	totalDurationMS := float64(durationSeconds * 1000)
	timeFraction := float64(responseTimeMS) / totalDurationMS
	if timeFraction >= 1.0 {
		return 0.0
	}

	bonus := MaxSpeedBonus * (1.0 - timeFraction)
	return math.Round(bonus*100) / 100 // Round to 2 decimal places
}

// CalculateEloRatings updates both players' Elo ratings based on battle outcome.
// scoreA: 1.0 for A win, 0.5 for draw, 0.0 for B win.
func CalculateEloRatings(ratingA, ratingB int, scoreA float64) (deltaA, deltaB, newRatingA, newRatingB int) {
	expectedA := 1.0 / (1.0 + math.Pow(10, float64(ratingB-ratingA)/400.0))
	expectedB := 1.0 - expectedA

	scoreB := 1.0 - scoreA

	deltaA = int(math.Round(KFactor * (scoreA - expectedA)))
	deltaB = int(math.Round(KFactor * (scoreB - expectedB)))

	newRatingA = ratingA + deltaA
	newRatingB = ratingB + deltaB

	// Floor rating at 100 points
	if newRatingA < 100 {
		newRatingA = 100
	}
	if newRatingB < 100 {
		newRatingB = 100
	}

	return deltaA, deltaB, newRatingA, newRatingB
}

// DetermineWinner applies the 4-tier tie-breaking rules.
// Returns: winner (1 = P1, 2 = P2, 0 = Draw).
func DetermineWinner(p1Score, p2Score float64, p1Correct, p2Correct int, p1TotalTimeMS, p2TotalTimeMS int) int {
	// Rule 1: Highest total score
	if p1Score > p2Score {
		return 1
	}
	if p2Score > p1Score {
		return 2
	}

	// Rule 2: Most correct answers
	if p1Correct > p2Correct {
		return 1
	}
	if p2Correct > p1Correct {
		return 2
	}

	// Rule 3: Lowest total response time
	if p1TotalTimeMS < p2TotalTimeMS {
		return 1
	}
	if p2TotalTimeMS < p1TotalTimeMS {
		return 2
	}

	// Rule 4: Absolute Draw
	return 0
}
