package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr        string
	DSN             string
	RedisAddr       string
	RedisPassword   string
	RedisDB         int
	JWTSecret       string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	BcryptCost      int
	LogLevel        string
	LogDevelopment  bool
}

// Load reads configuration from environment variables.
// Locally it loads `.env` first (does not override already-set vars).
func Load() (Config, error) {
	_ = godotenv.Load()
	if p := os.Getenv("ENV_FILE"); p != "" {
		_ = godotenv.Load(p)
	}

	cfg := Config{
		HTTPAddr:        getEnv("HTTP_ADDR", ":8080"),
		DSN:             getEnv("DB_DSN", "logic:logic@tcp(127.0.0.1:3306)/logic?parseTime=true&loc=UTC&charset=utf8mb4"),
		RedisAddr:       getEnv("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:   getEnv("REDIS_PASSWORD", ""),
		RedisDB:         getIntEnv("REDIS_DB", 0),
		JWTSecret:       getEnv("JWT_SECRET", "dev-change-me-in-production"),
		AccessTokenTTL:  getDurationEnv("ACCESS_TOKEN_TTL", 10*time.Minute),
		RefreshTokenTTL: getDurationEnv("REFRESH_TOKEN_TTL", 30*24*time.Hour),
		BcryptCost:      getIntEnv("BCRYPT_COST", 12),
		LogLevel:        getEnv("LOG_LEVEL", "info"),
		LogDevelopment:  getBoolEnv("LOG_DEV", true),
	}

	if cfg.JWTSecret == "" || cfg.JWTSecret == "dev-change-me-in-production" {
		if os.Getenv("ALLOW_INSECURE_JWT") != "true" && !cfg.LogDevelopment {
			return Config{}, fmt.Errorf("JWT_SECRET must be set when LOG_DEV=false")
		}
	}
	if cfg.DSN == "" {
		return Config{}, fmt.Errorf("DB_DSN is required")
	}
	if cfg.RedisAddr == "" {
		return Config{}, fmt.Errorf("REDIS_ADDR is required")
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getIntEnv(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getDurationEnv(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

func getBoolEnv(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return v == "true" || v == "1"
}
