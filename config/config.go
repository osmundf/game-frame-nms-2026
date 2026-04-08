package config

import (
	"fmt"
	"os"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	Port             string
	OAuthProviderURL string // OIDC discovery URL, e.g. https://accounts.google.com
	ClientID         string
	ClientSecret     string
	RedirectURL      string // OAuth callback URL
	JWTSecret        string
	CouchDBURL       string
	CouchDBUser      string
	CouchDBPass      string
	FrontendURL      string // Where to redirect after login/logout
}

// Load reads configuration from the environment.
// Required variables: OAUTH_PROVIDER_URL, OAUTH_CLIENT_ID, OAUTH_CLIENT_SECRET,
// OAUTH_REDIRECT_URL, JWT_SECRET.
func Load() (*Config, error) {
	required := []string{
		"OAUTH_PROVIDER_URL",
		"OAUTH_CLIENT_ID",
		"OAUTH_CLIENT_SECRET",
		"OAUTH_REDIRECT_URL",
		"JWT_SECRET",
	}
	for _, key := range required {
		if os.Getenv(key) == "" {
			return nil, fmt.Errorf("required environment variable %s is not set", key)
		}
	}

	return &Config{
		Port:             getEnv("PORT", "8080"),
		OAuthProviderURL: os.Getenv("OAUTH_PROVIDER_URL"),
		ClientID:         os.Getenv("OAUTH_CLIENT_ID"),
		ClientSecret:     os.Getenv("OAUTH_CLIENT_SECRET"),
		RedirectURL:      os.Getenv("OAUTH_REDIRECT_URL"),
		JWTSecret:        os.Getenv("JWT_SECRET"),
		CouchDBURL:       getEnv("COUCHDB_URL", "http://localhost:5984"),
		CouchDBUser:      getEnv("COUCHDB_USER", "admin"),
		CouchDBPass:      getEnv("COUCHDB_PASS", "password"),
		FrontendURL:      getEnv("FRONTEND_URL", "http://localhost:3000"),
	}, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
