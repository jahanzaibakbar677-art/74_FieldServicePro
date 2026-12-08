// Package config loads runtime settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all runtime settings.
type Config struct {
	HTTPAddr    string
	StoreDriver string // "postgres" or "memory"
	DatabaseURL string
	JWTSecret   string
	TokenTTL    time.Duration
	SeedDemo    bool
}

// Load reads and validates configuration from the environment.
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:    getenv("HTTP_ADDR", ":8080"),
		StoreDriver: getenv("STORE_DRIVER", "postgres"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
	}
	ttl, err := time.ParseDuration(getenv("JWT_TTL", "8h"))
	if err != nil {
		return Config{}, fmt.Errorf("JWT_TTL: %w", err)
	}
	cfg.TokenTTL = ttl

	seed, err := strconv.ParseBool(getenv("SEED_DEMO", "false"))
	if err != nil {
		return Config{}, fmt.Errorf("SEED_DEMO: %w", err)
	}
	cfg.SeedDemo = seed

	switch cfg.StoreDriver {
	case "postgres":
		if cfg.DatabaseURL == "" {
			return Config{}, errors.New("DATABASE_URL is required when STORE_DRIVER=postgres")
		}
	case "memory":
	default:
		return Config{}, fmt.Errorf("STORE_DRIVER must be 'postgres' or 'memory', got %q", cfg.StoreDriver)
	}
	if len(cfg.JWTSecret) < 16 {
		return Config{}, errors.New("JWT_SECRET must be set to at least 16 characters")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
