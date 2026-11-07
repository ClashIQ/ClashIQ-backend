package notifier

import (
	"context"
	"testing"
)

func TestMockEmailSender(t *testing.T) {
	sender := NewEmailSender("", "", "", "", "")
	if sender == nil {
		t.Fatal("Expected sender instance")
	}

	err := sender.SendOTP(context.Background(), "test@example.com", "123456", "Email Verification")
	if err != nil {
		t.Fatalf("Expected mock SendOTP to succeed, got %v", err)
	}

	err = sender.SendEmail(context.Background(), "test@example.com", "Subject", "<h1>Test</h1>", "Test")
	if err != nil {
		t.Fatalf("Expected mock SendEmail to succeed, got %v", err)
	}
}

