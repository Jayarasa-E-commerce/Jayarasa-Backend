package config

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv                 string
	AppPort                string
	AppOrigin              string
	DatabaseURL            string
	SupabaseURL            string
	SupabasePublishableKey string
	SupabaseSecretKey      string
	SessionEncryptionKey   []byte
	ProductPhotoDir        string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	supabaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/")
	supabaseKey := strings.TrimSpace(os.Getenv("SUPABASE_PUBLISHABLE_KEY"))
	supabaseSecretKey := strings.TrimSpace(os.Getenv("SUPABASE_SECRET_KEY"))
	if (supabaseURL == "") != (supabaseKey == "") {
		return nil, fmt.Errorf("set both SUPABASE_URL and SUPABASE_PUBLISHABLE_KEY to enable authentication")
	}
	if supabaseSecretKey != "" && supabaseKey == "" {
		return nil, fmt.Errorf("SUPABASE_SECRET_KEY requires SUPABASE_URL and SUPABASE_PUBLISHABLE_KEY")
	}
	if supabaseURL != "" {
		projectURL, err := url.Parse(supabaseURL)
		if err != nil || projectURL.Scheme != "https" || projectURL.Hostname() == "" ||
			projectURL.User != nil || projectURL.Path != "" || projectURL.RawQuery != "" || projectURL.Fragment != "" {
			return nil, fmt.Errorf("SUPABASE_URL must be an HTTPS project URL")
		}
	}
	appOrigin, err := parseAppOrigin(getEnv("APP_ORIGIN", "http://localhost:5173"))
	if err != nil {
		return nil, err
	}
	var sessionKey []byte
	if encoded := strings.TrimSpace(os.Getenv("SESSION_ENCRYPTION_KEY")); encoded != "" {
		sessionKey, err = base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(sessionKey) != 32 {
			return nil, fmt.Errorf("SESSION_ENCRYPTION_KEY must be a base64-encoded 32-byte key")
		}
	}

	return &Config{
		AppEnv:                 getEnv("APP_ENV", "development"),
		AppPort:                getEnv("APP_PORT", "8080"),
		AppOrigin:              appOrigin,
		DatabaseURL:            databaseURL,
		SupabaseURL:            supabaseURL,
		SupabasePublishableKey: supabaseKey,
		SupabaseSecretKey:      supabaseSecretKey,
		SessionEncryptionKey:   sessionKey,
		ProductPhotoDir:        getEnv("PRODUCT_PHOTO_DIR", "var/product-photos"),
	}, nil
}

func parseAppOrigin(value string) (string, error) {
	origin, err := url.Parse(strings.TrimSpace(value))
	if err != nil || origin.Hostname() == "" || origin.User != nil ||
		(origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" {
		return "", fmt.Errorf("APP_ORIGIN must be the storefront origin, without a path, query, or fragment")
	}
	hostname := strings.ToLower(origin.Hostname())
	if origin.Scheme != "https" && (origin.Scheme != "http" || (hostname != "localhost" && hostname != "127.0.0.1" && hostname != "::1")) {
		return "", fmt.Errorf("APP_ORIGIN must use HTTPS except on localhost")
	}
	host := strings.ToLower(origin.Host)
	if origin.Scheme == "https" && origin.Port() == "443" {
		host = strings.TrimSuffix(host, ":443")
	} else if origin.Scheme == "http" && origin.Port() == "80" {
		host = strings.TrimSuffix(host, ":80")
	}
	return origin.Scheme + "://" + host, nil
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)

	if value == "" {
		return fallback
	}

	return value
}
