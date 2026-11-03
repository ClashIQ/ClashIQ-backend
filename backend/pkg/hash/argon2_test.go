package hash

import (
	"testing"
)

func TestArgon2PasswordHashing(t *testing.T) {
	password := "SecretPass123!"

	hashStr, err := GenerateFromPassword(password)
	if err != nil {
		t.Fatalf("Failed to generate hash: %v", err)
	}

	if len(hashStr) == 0 {
		t.Fatal("Generated hash is empty")
	}

	// Verify correct password matches
	match, err := ComparePasswordAndHash(password, hashStr)
	if err != nil {
		t.Fatalf("Error comparing password: %v", err)
	}
	if !match {
		t.Errorf("Expected password to match hash, but it did not")
	}

	// Verify incorrect password fails
	wrongMatch, err := ComparePasswordAndHash("WrongPassword!", hashStr)
	if err != nil {
		t.Fatalf("Error comparing wrong password: %v", err)
	}
	if wrongMatch {
		t.Errorf("Expected wrong password to not match, but it matched")
	}
}

func TestArgon2MalformedHash(t *testing.T) {
	_, err := ComparePasswordAndHash("pass", "malformed$hash$string")
	if err == nil {
		t.Errorf("Expected error for malformed hash, got nil")
	}
}

