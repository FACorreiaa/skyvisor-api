package config

import (
	"errors"
	"net/url"
	"os"
	"time"
)

type Config struct {
	Address           string
	DatabaseURL       string
	OIDCIssuerURL     string
	OIDCAudience      string
	AviationstackKey  string
	GoogleAPIKey      string
	GenAIModel        string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		Address:           value("ADDR", "127.0.0.1:8080"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		OIDCIssuerURL:     os.Getenv("OIDC_ISSUER_URL"),
		OIDCAudience:      os.Getenv("OIDC_AUDIENCE"),
		AviationstackKey:  os.Getenv("AVIATIONSTACK_API_KEY"),
		GoogleAPIKey:      os.Getenv("GOOGLE_API_KEY"),
		GenAIModel:        value("GENAI_MODEL", "gemini-2.5-flash"),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		// Streaming responses such as SSE manage their own lifecycle, so an
		// absolute server write deadline would terminate healthy connections.
		WriteTimeout: 0,
		IdleTimeout:  60 * time.Second,
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if cfg.OIDCIssuerURL == "" {
		return Config{}, errors.New("OIDC_ISSUER_URL is required")
	}
	issuer, err := url.Parse(cfg.OIDCIssuerURL)
	if err != nil || issuer.Scheme != "https" || issuer.Host == "" || issuer.User != nil || issuer.RawQuery != "" || issuer.Fragment != "" {
		return Config{}, errors.New("OIDC_ISSUER_URL must be an absolute HTTPS URL")
	}
	if cfg.OIDCAudience == "" {
		return Config{}, errors.New("OIDC_AUDIENCE is required")
	}
	return cfg, nil
}

func value(key, fallback string) string {
	if current := os.Getenv(key); current != "" {
		return current
	}
	return fallback
}
