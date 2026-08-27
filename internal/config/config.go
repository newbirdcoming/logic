package config

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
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

type fileConfig struct {
	Server struct {
		Addr string `yaml:"addr"`
	} `yaml:"server"`
	Database struct {
		DSN string `yaml:"dsn"`
	} `yaml:"database"`
	Redis struct {
		Addr     string `yaml:"addr"`
		Password string `yaml:"password"`
		DB       int    `yaml:"db"`
	} `yaml:"redis"`
	Auth struct {
		JWTSecret       string `yaml:"jwt_secret"`
		AccessTokenTTL  string `yaml:"access_token_ttl"`
		RefreshTokenTTL string `yaml:"refresh_token_ttl"`
		BcryptCost      int    `yaml:"bcrypt_cost"`
	} `yaml:"auth"`
	Log struct {
		Level       string `yaml:"level"`
		Development bool   `yaml:"development"`
	} `yaml:"log"`
}

func Load() (Config, error) {
	configPath := "configs/config.yaml"
	fs := flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&configPath, "config", getEnv("CONFIG_PATH", configPath), "path to config yaml")
	_ = fs.Parse(os.Args[1:])

	cfg := Config{
		HTTPAddr:        ":8080",
		DSN:             "logic:logic@tcp(127.0.0.1:3306)/logic?parseTime=true&loc=UTC&charset=utf8mb4",
		RedisAddr:       "127.0.0.1:6379",
		RedisPassword:   "",
		RedisDB:         0,
		JWTSecret:       "dev-change-me-in-production",
		AccessTokenTTL:  10 * time.Minute,
		RefreshTokenTTL: 30 * 24 * time.Hour,
		BcryptCost:      12,
		LogLevel:        "info",
		LogDevelopment:  true,
	}

	if configPath != "" {
		if err := loadFile(configPath, &cfg); err != nil {
			if !os.IsNotExist(err) {
				return Config{}, fmt.Errorf("load config %s: %w", configPath, err)
			}
		}
	}

	applyEnv(&cfg)

	if cfg.JWTSecret == "" || cfg.JWTSecret == "dev-change-me-in-production" {
		if os.Getenv("ALLOW_INSECURE_JWT") != "true" && !cfg.LogDevelopment {
			return Config{}, fmt.Errorf("JWT_SECRET must be set in non-development mode")
		}
	}
	if cfg.DSN == "" {
		return Config{}, fmt.Errorf("database dsn is required")
	}
	if cfg.RedisAddr == "" {
		return Config{}, fmt.Errorf("redis addr is required")
	}
	return cfg, nil
}

func loadFile(path string, cfg *Config) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var fc fileConfig
	if err := yaml.Unmarshal(raw, &fc); err != nil {
		return err
	}

	if fc.Server.Addr != "" {
		cfg.HTTPAddr = fc.Server.Addr
	}
	if fc.Database.DSN != "" {
		cfg.DSN = fc.Database.DSN
	}
	if fc.Redis.Addr != "" {
		cfg.RedisAddr = fc.Redis.Addr
	}
	cfg.RedisPassword = fc.Redis.Password
	cfg.RedisDB = fc.Redis.DB
	if fc.Auth.JWTSecret != "" {
		cfg.JWTSecret = fc.Auth.JWTSecret
	}
	if fc.Auth.AccessTokenTTL != "" {
		d, err := time.ParseDuration(fc.Auth.AccessTokenTTL)
		if err != nil {
			return fmt.Errorf("auth.access_token_ttl: %w", err)
		}
		cfg.AccessTokenTTL = d
	}
	if fc.Auth.RefreshTokenTTL != "" {
		d, err := time.ParseDuration(fc.Auth.RefreshTokenTTL)
		if err != nil {
			return fmt.Errorf("auth.refresh_token_ttl: %w", err)
		}
		cfg.RefreshTokenTTL = d
	}
	if fc.Auth.BcryptCost > 0 {
		cfg.BcryptCost = fc.Auth.BcryptCost
	}
	if fc.Log.Level != "" {
		cfg.LogLevel = fc.Log.Level
	}
	cfg.LogDevelopment = fc.Log.Development
	return nil
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("HTTP_ADDR"); v != "" {
		cfg.HTTPAddr = v
	}
	if v := os.Getenv("DB_DSN"); v != "" {
		cfg.DSN = v
	}
	if v := os.Getenv("REDIS_ADDR"); v != "" {
		cfg.RedisAddr = v
	}
	if v := os.Getenv("REDIS_PASSWORD"); v != "" {
		cfg.RedisPassword = v
	}
	if v := os.Getenv("REDIS_DB"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.RedisDB = n
		}
	}
	if v := os.Getenv("JWT_SECRET"); v != "" {
		cfg.JWTSecret = v
	}
	if v := os.Getenv("ACCESS_TOKEN_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.AccessTokenTTL = d
		}
	}
	if v := os.Getenv("REFRESH_TOKEN_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.RefreshTokenTTL = d
		}
	}
	if v := os.Getenv("BCRYPT_COST"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.BcryptCost = n
		}
	}
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		cfg.LogLevel = v
	}
	if v := os.Getenv("LOG_DEV"); v != "" {
		cfg.LogDevelopment = v == "true" || v == "1"
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
