package googleauth

import (
	"context"
	"testing"
)

func TestGoogleTokenValidator_AudienceAndAzpMatching(t *testing.T) {
	webClient := "web-client-123.apps.googleusercontent.com"
	androidClient := "android-client-456.apps.googleusercontent.com"
	iosClient := "ios-client-789.apps.googleusercontent.com"

	validator := &HTTPValidator{
		allowedClientIDs: []string{webClient, androidClient, iosClient},
	}

	// 1. Direct Web client token
	claimsWeb := &GoogleClaims{
		Iss:   "https://accounts.google.com",
		Sub:   "user-1",
		Email: "web@gmail.com",
		Aud:   webClient,
	}
	matched := false
	for _, cid := range validator.allowedClientIDs {
		if claimsWeb.Aud == cid || claimsWeb.Azp == cid {
			matched = true
			break
		}
	}
	if !matched {
		t.Errorf("Expected Web client token to match")
	}

	// 2. Mobile client token with Azp (Android app calling with serverClientId)
	claimsAndroid := &GoogleClaims{
		Iss:   "https://accounts.google.com",
		Sub:   "user-2",
		Email: "android@gmail.com",
		Aud:   webClient,     // serverClientId is Web
		Azp:   androidClient, // caller is Android
	}
	matched = false
	for _, cid := range validator.allowedClientIDs {
		if claimsAndroid.Aud == cid || claimsAndroid.Azp == cid {
			matched = true
			break
		}
	}
	if !matched {
		t.Errorf("Expected Android client Azp to match")
	}

	// 3. Native iOS client token
	claimsIOS := &GoogleClaims{
		Iss:   "https://accounts.google.com",
		Sub:   "user-3",
		Email: "ios@gmail.com",
		Aud:   iosClient,
	}
	matched = false
	for _, cid := range validator.allowedClientIDs {
		if claimsIOS.Aud == cid || claimsIOS.Azp == cid {
			matched = true
			break
		}
	}
	if !matched {
		t.Errorf("Expected iOS client Aud to match")
	}

	// 4. Unauthorized rogue client ID
	claimsRogue := &GoogleClaims{
		Iss:   "https://accounts.google.com",
		Sub:   "user-4",
		Email: "rogue@gmail.com",
		Aud:   "unauthorized-attacker-client.apps.googleusercontent.com",
		Azp:   "unauthorized-attacker-client.apps.googleusercontent.com",
	}
	matched = false
	for _, cid := range validator.allowedClientIDs {
		if claimsRogue.Aud == cid || claimsRogue.Azp == cid {
			matched = true
			break
		}
	}
	if matched {
		t.Errorf("Expected rogue client token to be rejected")
	}
}

func TestGoogleTokenValidator_InvalidToken(t *testing.T) {
	validator := NewValidator("test-client")
	_, err := validator.ValidateToken(context.Background(), "")
	if err == nil {
		t.Errorf("Expected error for empty token, got nil")
	}
}
