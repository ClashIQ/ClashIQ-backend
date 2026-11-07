package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppPort          string
	Environment      string
	DatabaseURL      string
	DBHost           string
	DBPort           string
	DBUser           string
	DBPassword       string
	DBName           string
	DBSSLMode        string
	DBMaxConns       int32
	DBMinConns       int32
	RedisURL         string
	RedisHost        string
	RedisPort        string
	RedisPassword    string
	RedisDB          int
	RedisTLS         bool
	JWTSecret        string
	JWTIssuer        string
	JWTAccessExpiry  time.Duration
	JWTRefreshExpiry time.Duration
	// SMTP (Free Email OTP - e.g. Gmail SMTP, Resend, Brevo)
	SMTPHost      string
	SMTPPort      string
	SMTPUsername  string
	SMTPPassword  string
	SMTPFromEmail string
	// Google OAuth (100% Free - Web & Mobile)
	GoogleClientID        string
	GoogleClientIDWeb     string
	GoogleClientIDAndroid string
	GoogleClientIDIOS     string
	// OTP Settings
	OTPExpiryDuration   time.Duration
	OTPCooldownDuration time.Duration
	EnableDevOTP        bool
	TestBypassOTP       string
}

// Load reads configuration from .env or environment variables.
func Load() *Config {
	_ = godotenv.Load(".env")
	env := getEnv("ENV", "development")

	return &Config{
		AppPort:             getEnv("PORT", "8080"),
		Environment:         env,
		DatabaseURL:         getEnv("DATABASE_URL", ""),
		DBHost:              getEnv("DB_HOST", "localhost"),
		DBPort:              getEnv("DB_PORT", "5432"),
		DBUser:              getEnv("DB_USER", "postgres"),
		DBPassword:          getEnv("DB_PASSWORD", "postgres"),
		DBName:              getEnv("DB_NAME", "examarena"),
		DBSSLMode:           getEnv("DB_SSLMODE", "disable"),
		DBMaxConns:          int32(getEnvAsInt("DB_MAX_CONNS", 25)),
		DBMinConns:          int32(getEnvAsInt("DB_MIN_CONNS", 5)),
		RedisURL:            getEnv("REDIS_URL", ""),
		RedisHost:           getEnv("REDIS_HOST", "localhost"),
		RedisPort:           getEnv("REDIS_PORT", "6379"),
		RedisPassword:       getEnv("REDIS_PASSWORD", ""),
		RedisDB:             getEnvAsInt("REDIS_DB", 0),
		RedisTLS:            getEnv("REDIS_TLS", "") == "true",
		JWTSecret:           getEnv("JWT_SECRET", "super-secret-examarena-key-change-in-production-12345"),
		JWTIssuer:           getEnv("JWT_ISSUER", "examarena-api"),
		JWTAccessExpiry:     time.Duration(getEnvAsInt("JWT_ACCESS_EXPIRY_MINUTES", 15)) * time.Minute,
		JWTRefreshExpiry:    time.Duration(getEnvAsInt("JWT_REFRESH_EXPIRY_DAYS", 7)) * 24 * time.Hour,
		SMTPHost:            getEnv("SMTP_HOST", ""),
		SMTPPort:            getEnv("SMTP_PORT", "587"),
		SMTPUsername:        getEnv("SMTP_USERNAME", ""),
		SMTPPassword:          getEnv("SMTP_PASSWORD", ""),
		SMTPFromEmail:         getEnv("SMTP_FROM_EMAIL", "noreply@examarena.com"),
		GoogleClientID:        getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientIDWeb:     getEnv("GOOGLE_CLIENT_ID_WEB", ""),
		GoogleClientIDAndroid: getEnv("GOOGLE_CLIENT_ID_ANDROID", ""),
		GoogleClientIDIOS:     getEnv("GOOGLE_CLIENT_ID_IOS", ""),
		OTPExpiryDuration:     time.Duration(getEnvAsInt("OTP_EXPIRY_MINUTES", 10)) * time.Minute,
		OTPCooldownDuration:   time.Duration(getEnvAsInt("OTP_COOLDOWN_SECONDS", 60)) * time.Second,
		EnableDevOTP:          getEnv("ENABLE_DEV_OTP", "true") == "true" || env == "development",
		TestBypassOTP:         getEnv("TEST_BYPASS_OTP", "123456"),
	}
}

// GetAllowedGoogleClientIDs collects all configured client IDs across web, android, and ios.
func (c *Config) GetAllowedGoogleClientIDs() []string {
	seen := make(map[string]bool)
	var ids []string
	add := func(val string) {
		for _, part := range strings.Split(val, ",") {
			trimmed := strings.TrimSpace(part)
			if trimmed != "" && !seen[trimmed] {
				seen[trimmed] = true
				ids = append(ids, trimmed)
			}
		}
	}

	add(c.GoogleClientID)
	add(c.GoogleClientIDWeb)
	add(c.GoogleClientIDAndroid)
	add(c.GoogleClientIDIOS)
	return ids
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func getEnvAsInt(key string, defaultVal int) int {
	valStr := getEnv(key, "")
	if val, err := strconv.Atoi(valStr); err == nil {
		return val
	}
	return defaultVal
}
