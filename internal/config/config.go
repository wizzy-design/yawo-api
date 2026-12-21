package config

import (
	"errors"
	"os"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Port          string
	DatabaseURL   string
	JWTSecret     string
	UploadDir     string
	AllowedOrigin string
	DefaultCity   string
	Location      *time.Location
}

func Load() (*Config, error) {
	// Ignore error if .env is absent; real env vars may already be set.
	_ = godotenv.Load()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return nil, errors.New("JWT_SECRET is required")
	}

	tzName := getEnv("TIMEZONE", "Africa/Lagos")
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return nil, err
	}

	return &Config{
		Port:          getEnv("PORT", "8080"),
		DatabaseURL:   dbURL,
		JWTSecret:     jwtSecret,
		UploadDir:     getEnv("UPLOAD_DIR", "./uploads"),
		AllowedOrigin: getEnv("ALLOWED_ORIGIN", "*"),
		DefaultCity:   getEnv("DEFAULT_CITY", "jos"),
		Location:      loc,
	}, nil
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
