package notifier

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type SMSSender interface {
	SendSMS(ctx context.Context, toPhone, message string) error
	SendOTP(ctx context.Context, toPhone, otp, purpose string) error
}

type TwilioSMSSender struct {
	AccountSID string
	AuthToken  string
	FromNumber string
	HTTPClient *http.Client
}

func NewSMSSender(accountSID, authToken, fromNumber string) SMSSender {
	if strings.TrimSpace(accountSID) == "" || strings.TrimSpace(authToken) == "" {
		log.Println("ℹ️ Twilio SMS not configured; utilizing local MockSMSSender (OTPs logged to console)")
		return &MockSMSSender{}
	}
	return &TwilioSMSSender{
		AccountSID: accountSID,
		AuthToken:  authToken,
		FromNumber: fromNumber,
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *TwilioSMSSender) SendSMS(ctx context.Context, toPhone, message string) error {
	endpoint := fmt.Sprintf("https://api.twilio.com/2010-04-01/Accounts/%s/Messages.json", s.AccountSID)

	data := url.Values{}
	data.Set("To", toPhone)
	data.Set("From", s.FromNumber)
	data.Set("Body", message)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(data.Encode()))
	if err != nil {
		return fmt.Errorf("failed to build twilio request: %w", err)
	}

	req.SetBasicAuth(s.AccountSID, s.AuthToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("twilio dispatch error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("twilio api error (status %d): %s", resp.StatusCode, string(bodyBytes))
	}

	return nil
}

func (s *TwilioSMSSender) SendOTP(ctx context.Context, toPhone, otp, purpose string) error {
	msg := fmt.Sprintf("Your ExamArena verification code is %s. Valid for 10 minutes. Do not share it with anyone.", otp)
	return s.SendSMS(ctx, toPhone, msg)
}

// MockSMSSender logs outgoing SMS to console for local testing without Twilio credentials.
type MockSMSSender struct{}

func (m *MockSMSSender) SendSMS(ctx context.Context, toPhone, message string) error {
	log.Printf("[DEV SMS MOCK] 📱 Sending SMS to: %s | Message: %s", toPhone, message)
	return nil
}

func (m *MockSMSSender) SendOTP(ctx context.Context, toPhone, otp, purpose string) error {
	log.Printf("================================================================")
	log.Printf("📱 [DEV SMS OTP] To: %s", toPhone)
	log.Printf("👉 Passcode: %s (Purpose: %s)", otp, purpose)
	log.Printf("================================================================")
	return nil
}

