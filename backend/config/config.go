package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv                string
	AppPort               string
	DatabaseURL           string
	SupabaseURL           string
	SupabasePublishableKey string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	supabaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/")
	supabaseKey := strings.TrimSpace(os.Getenv("SUPABASE_PUBLISHABLE_KEY"))
	if (supabaseURL == "") != (supabaseKey == "") {
		return nil, fmt.Errorf("set both SUPABASE_URL and SUPABASE_PUBLISHABLE_KEY to enable authentication")
	}
	if supabaseURL != "" {
		projectURL, err := url.Parse(supabaseURL)
		if err != nil || projectURL.Scheme != "https" || projectURL.Hostname() == "" ||
			projectURL.User != nil || projectURL.Path != "" || projectURL.RawQuery != "" || projectURL.Fragment != "" {
			return nil, fmt.Errorf("SUPABASE_URL must be an HTTPS project URL")
		}
	}

	return &Config{
		AppEnv:                 getEnv("APP_ENV", "development"),
		AppPort:                getEnv("APP_PORT", "8080"),
		DatabaseURL:            os.Getenv("DATABASE_URL"),
		SupabaseURL:            supabaseURL,
		SupabasePublishableKey: supabaseKey,
	}, nil
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)

	if value == "" {
		return fallback
	}

	return value
}
