package battle

import (
	"testing"
)

func TestCalculateSpeedBonus(t *testing.T) {
	// If incorrect, speed bonus is 0
	if bonus := CalculateSpeedBonus(false, 1000, 30); bonus != 0 {
		t.Errorf("Expected 0 bonus for incorrect answer, got %f", bonus)
	}

	// If answered in 0 ms, bonus is max 50
	bonus := CalculateSpeedBonus(true, 0, 30)
	if bonus != 50.0 {
		t.Errorf("Expected 50.0 bonus for instant answer, got %f", bonus)
	}

	// If answered halfway (15s out of 30s), bonus should be 25
	halfBonus := CalculateSpeedBonus(true, 15000, 30)
	if halfBonus != 25.0 {
		t.Errorf("Expected 25.0 bonus for halfway answer, got %f", halfBonus)
	}

	// If answered at or after deadline, bonus should be 0
	lateBonus := CalculateSpeedBonus(true, 30000, 30)
	if lateBonus != 0.0 {
		t.Errorf("Expected 0.0 bonus for answer at deadline, got %f", lateBonus)
	}
}

func TestDetermineWinnerTieBreakers(t *testing.T) {
	// Rule 1: Highest total score wins
	winner := DetermineWinner(450.0, 420.0, 4, 4, 10000, 9000)
	if winner != 1 {
		t.Errorf("Expected P1 to win on score, got %d", winner)
	}

	// Rule 2: If scores tied, player with more correct answers wins
	winner = DetermineWinner(400.0, 400.0, 4, 3, 12000, 10000)
	if winner != 1 {
		t.Errorf("Expected P1 to win on correct count, got %d", winner)
	}

	// Rule 3: If scores and correct count tied, player with lowest total response time wins
	winner = DetermineWinner(400.0, 400.0, 4, 4, 8000, 11000)
	if winner != 1 {
		t.Errorf("Expected P1 to win on faster response time, got %d", winner)
	}

	// Rule 4: Absolute Draw
	winner = DetermineWinner(400.0, 400.0, 4, 4, 8000, 8000)
	if winner != 0 {
		t.Errorf("Expected Draw (0), got %d", winner)
	}
}

func TestCalculateEloRatings(t *testing.T) {
	// Equal rated players (1200 vs 1200), P1 wins
	deltaA, deltaB, newA, newB := CalculateEloRatings(1200, 1200, 1.0)
	if deltaA != 16 || deltaB != -16 {
		t.Errorf("Expected delta +16/-16 for equal rated match, got %d/%d", deltaA, deltaB)
	}
	if newA != 1216 || newB != 1184 {
		t.Errorf("Expected new ratings 1216/1184, got %d/%d", newA, newB)
	}

	// Draw between equal rated players -> delta 0
	deltaA, deltaB, _, _ = CalculateEloRatings(1200, 1200, 0.5)
	if deltaA != 0 || deltaB != 0 {
		t.Errorf("Expected delta 0 for draw, got %d/%d", deltaA, deltaB)
	}
}

