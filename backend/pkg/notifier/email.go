package notifier

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"net/smtp"
	"strings"
)

type EmailSender interface {
	SendEmail(ctx context.Context, to, subject, htmlBody, textBody string) error
	SendOTP(ctx context.Context, toEmail, otp, purpose string) error
}

type SMTPEmailSender struct {
	Host      string
	Port      string
	Username  string
	Password  string
	FromEmail string
}

func NewEmailSender(host, port, username, password, fromEmail string) EmailSender {
	if strings.TrimSpace(host) == "" {
		log.Println("ℹ️ SMTPEmailSender not configured; utilizing local MockEmailSender (OTPs logged to console)")
		return &MockEmailSender{}
	}
	return &SMTPEmailSender{
		Host:      host,
		Port:      port,
		Username:  username,
		Password:  password,
		FromEmail: fromEmail,
	}
}

func (s *SMTPEmailSender) SendEmail(ctx context.Context, to, subject, htmlBody, textBody string) error {
	addr := fmt.Sprintf("%s:%s", s.Host, s.Port)

	headers := make(map[string]string)
	headers["From"] = s.FromEmail
	headers["To"] = to
	headers["Subject"] = subject
	headers["MIME-Version"] = "1.0"
	headers["Content-Type"] = `text/html; charset="UTF-8"`

	var message strings.Builder
	for k, v := range headers {
		message.WriteString(fmt.Sprintf("%s: %s\r\n", k, v))
	}
	message.WriteString("\r\n")
	if htmlBody != "" {
		message.WriteString(htmlBody)
	} else {
		message.WriteString(textBody)
	}

	auth := smtp.PlainAuth("", s.Username, s.Password, s.Host)

	// If port is 465, use direct TLS connection; otherwise dial and try STARTTLS
	if s.Port == "465" {
		tlsConfig := &tls.Config{
			ServerName: s.Host,
		}
		conn, err := tls.Dial("tcp", addr, tlsConfig)
		if err != nil {
			return fmt.Errorf("tls dial failed: %w", err)
		}
		defer conn.Close()

		client, err := smtp.NewClient(conn, s.Host)
		if err != nil {
			return fmt.Errorf("smtp client creation failed: %w", err)
		}
		defer client.Close()

		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth failed: %w", err)
		}
		if err := client.Mail(s.FromEmail); err != nil {
			return err
		}
		if err := client.Rcpt(to); err != nil {
			return err
		}
		w, err := client.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(message.String())); err != nil {
			return err
		}
		return w.Close()
	}

	// Dial TCP with timeout
	dialer := net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("smtp dial failed: %w", err)
	}
	defer conn.Close()

	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return fmt.Errorf("smtp client creation failed: %w", err)
	}
	defer client.Close()

	if ok, _ := client.Extension("STARTTLS"); ok {
		tlsConfig := &tls.Config{
			ServerName: s.Host,
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("starttls failed: %w", err)
		}
	}

	if s.Username != "" && s.Password != "" {
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth failed: %w", err)
		}
	}

	if err := client.Mail(s.FromEmail); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}

	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(message.String())); err != nil {
		return err
	}
	return w.Close()
}

func (s *SMTPEmailSender) SendOTP(ctx context.Context, toEmail, otp, purpose string) error {
	subject := fmt.Sprintf("ExamArena - Your Verification Code: %s", otp)
	htmlBody := fmt.Sprintf(`
	<!DOCTYPE html>
	<html>
	<head><style>body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif; background-color: #0f172a; color: #f8fafc; padding: 24px; } .card { background-color: #1e293b; border-radius: 12px; padding: 32px; max-width: 480px; margin: 0 auto; border: 1px solid #334155; } .otp { font-size: 32px; letter-spacing: 6px; font-weight: bold; color: #38bdf8; text-align: center; margin: 24px 0; padding: 12px; background-color: #0f172a; border-radius: 8px; border: 1px dashed #38bdf8; } .footer { margin-top: 24px; font-size: 12px; color: #94a3b8; text-align: center; }</style></head>
	<body>
		<div class="card">
			<h2 style="color: #38bdf8; margin-top: 0;">ExamArena Verification</h2>
			<p>Hello,</p>
			<p>Your one-time passcode for <strong>%s</strong> is:</p>
			<div class="otp">%s</div>
			<p>This passcode is valid for 10 minutes. For your security, do not share this code with anyone.</p>
			<div class="footer">&copy; ExamArena Gaming Platform. If you did not request this, please ignore this email.</div>
		</div>
	</body>
	</html>
	`, purpose, otp)

	textBody := fmt.Sprintf("Your ExamArena verification code for %s is %s. Valid for 10 minutes.", purpose, otp)
	return s.SendEmail(ctx, toEmail, subject, htmlBody, textBody)
}

// MockEmailSender logs outgoing emails to console for local testing without SMTP server.
type MockEmailSender struct{}

func (m *MockEmailSender) SendEmail(ctx context.Context, to, subject, htmlBody, textBody string) error {
	log.Printf("[DEV EMAIL MOCK] 📬 Sending Email to: %s | Subject: %s", to, subject)
	return nil
}

func (m *MockEmailSender) SendOTP(ctx context.Context, toEmail, otp, purpose string) error {
	log.Printf("================================================================")
	log.Printf("🔐 [DEV EMAIL OTP] To: %s", toEmail)
	log.Printf("👉 Passcode: %s (Purpose: %s)", otp, purpose)
	log.Printf("================================================================")
	return nil
}

