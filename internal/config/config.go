// Package config loads settings from the environment, with a .env file
// loaded first if one exists.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port               string
	BaseURL            string // where this server is reached, e.g. http://localhost:3000
	ClientURL          string // where to send the browser after login
	DatabaseURL        string
	SessionSecret      []byte
	GitHubClientID     string
	GitHubClientSecret string
}

// Secure reports whether cookies should carry the Secure flag.
func (c Config) Secure() bool { return strings.HasPrefix(c.BaseURL, "https://") }

func Load() (Config, error) {
	_ = godotenv.Load() // a missing .env is fine; real env vars still apply

	c := Config{
		Port:               getenv("PORT", "3000"),
		BaseURL:            strings.TrimRight(getenv("BASE_URL", "http://localhost:3000"), "/"),
		ClientURL:          strings.TrimRight(getenv("CLIENT_URL", "http://localhost:5173"), "/"),
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		SessionSecret:      []byte(os.Getenv("SESSION_SECRET")),
		GitHubClientID:     os.Getenv("GITHUB_CLIENT_ID"),
		GitHubClientSecret: os.Getenv("GITHUB_CLIENT_SECRET"),
	}

	var errs []error
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if len(c.SessionSecret) < 32 {
		errs = append(errs, errors.New("SESSION_SECRET must be at least 32 bytes (try: openssl rand -hex 32)"))
	}
	if c.GitHubClientID == "" || c.GitHubClientSecret == "" {
		errs = append(errs, errors.New("GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET are required"))
	}
	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	return c, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
