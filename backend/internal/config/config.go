package config

import (
	"os"
	"strconv"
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
}

// Load reads configuration from .env or environment variables.
func Load() *Config {
	_ = godotenv.Load(".env")

	return &Config{
		AppPort:          getEnv("PORT", "8080"),
		Environment:      getEnv("ENV", "development"),
		DatabaseURL:      getEnv("DATABASE_URL", ""),
		DBHost:           getEnv("DB_HOST", "localhost"),
		DBPort:           getEnv("DB_PORT", "5432"),
		DBUser:           getEnv("DB_USER", "postgres"),
		DBPassword:       getEnv("DB_PASSWORD", "postgres"),
		DBName:           getEnv("DB_NAME", "examarena"),
		DBSSLMode:        getEnv("DB_SSLMODE", "disable"),
		DBMaxConns:       int32(getEnvAsInt("DB_MAX_CONNS", 25)),
		DBMinConns:       int32(getEnvAsInt("DB_MIN_CONNS", 5)),
		RedisURL:         getEnv("REDIS_URL", ""),
		RedisHost:        getEnv("REDIS_HOST", "localhost"),
		RedisPort:        getEnv("REDIS_PORT", "6379"),
		RedisPassword:    getEnv("REDIS_PASSWORD", ""),
		RedisDB:          getEnvAsInt("REDIS_DB", 0),
		RedisTLS:         getEnv("REDIS_TLS", "") == "true",
		JWTSecret:        getEnv("JWT_SECRET", "super-secret-examarena-key-change-in-production-12345"),
		JWTIssuer:        getEnv("JWT_ISSUER", "examarena-api"),
		JWTAccessExpiry:  time.Duration(getEnvAsInt("JWT_ACCESS_EXPIRY_MINUTES", 15)) * time.Minute,
		JWTRefreshExpiry: time.Duration(getEnvAsInt("JWT_REFRESH_EXPIRY_DAYS", 7)) * 24 * time.Hour,
	}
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
