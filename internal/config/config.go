package config

import (
	"errors"
	"net/url"
	"os"
	"strings"
	"time"
)

type Config struct {
	Address     string
	DatabaseURL string
	// AutoMigrate runs golang-migrate on API process start when true.
	// Default false: production uses the Helm migrate Job; set true locally.
	AutoMigrate           bool
	OIDCIssuerURL         string
	OIDCAudience          string
	AviationstackKey      string
	GoogleAPIKey          string
	GenAIModel            string
	AssistantProvider     string // "gemini", "openrouter", or "" when disabled
	AssistantModel        string
	OpenRouterAPIKey      string
	OpenRouterBaseURL     string
	StripeSecretKey       string
	StripeWebhookSecret   string
	StripePriceID         string
	StripeSuccessURL      string
	StripeCancelURL       string
	StripePortalReturnURL string
	StripeAllowPromoCodes bool
	BillingDevMode        bool
	WatchPollInterval     time.Duration
	SMTPHost              string
	SMTPPort              string
	SMTPUsername          string
	SMTPPassword          string
	SMTPFrom              string
	ResendAPIKey          string
	APNSKeyPath           string
	APNSKeyPEM            string
	APNSKeyID             string
	APNSTeamID            string
	APNSTopic             string
	APNSProduction        bool
	WebhookSigningKey     string
	ReadHeaderTimeout     time.Duration
	ReadTimeout           time.Duration
	WriteTimeout          time.Duration
	IdleTimeout           time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		Address:               value("ADDR", "127.0.0.1:8080"),
		DatabaseURL:           os.Getenv("DATABASE_URL"),
		AutoMigrate:           envTruthy("AUTO_MIGRATE"),
		OIDCIssuerURL:         os.Getenv("OIDC_ISSUER_URL"),
		OIDCAudience:          os.Getenv("OIDC_AUDIENCE"),
		AviationstackKey:      os.Getenv("AVIATIONSTACK_API_KEY"),
		GoogleAPIKey:          os.Getenv("GOOGLE_API_KEY"),
		GenAIModel:            value("GENAI_MODEL", "gemini-2.5-flash"),
		StripeSecretKey:       os.Getenv("STRIPE_SECRET_KEY"),
		StripeWebhookSecret:   os.Getenv("STRIPE_WEBHOOK_SECRET"),
		StripePriceID:         os.Getenv("STRIPE_PRICE_ID"),
		StripeSuccessURL:      value("STRIPE_SUCCESS_URL", "http://127.0.0.1:6969/watches?upgraded=1"),
		StripeCancelURL:       value("STRIPE_CANCEL_URL", "http://127.0.0.1:6969/watches?checkout=cancelled"),
		StripePortalReturnURL: value("STRIPE_PORTAL_RETURN_URL", "http://127.0.0.1:6969/settings"),
		StripeAllowPromoCodes: os.Getenv("STRIPE_ALLOW_PROMO_CODES") == "true" || os.Getenv("STRIPE_ALLOW_PROMO_CODES") == "1",
		BillingDevMode:        os.Getenv("BILLING_DEV_MODE") == "true" || os.Getenv("BILLING_DEV_MODE") == "1",
		WatchPollInterval:     45 * time.Second,
		SMTPHost:              os.Getenv("SMTP_HOST"),
		ResendAPIKey:          os.Getenv("RESEND_API_KEY"),
		SMTPPort:              value("SMTP_PORT", "587"),
		SMTPUsername:          os.Getenv("SMTP_USERNAME"),
		SMTPPassword:          os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:              os.Getenv("SMTP_FROM"),
		APNSKeyPath:           os.Getenv("APNS_KEY_PATH"),
		APNSKeyPEM:            os.Getenv("APNS_KEY_PEM"),
		APNSKeyID:             os.Getenv("APNS_KEY_ID"),
		APNSTeamID:            os.Getenv("APNS_TEAM_ID"),
		APNSTopic:             os.Getenv("APNS_TOPIC"),
		APNSProduction:        os.Getenv("APNS_PRODUCTION") == "true" || os.Getenv("APNS_PRODUCTION") == "1",
		WebhookSigningKey:     os.Getenv("WEBHOOK_SIGNING_KEY"),
		ReadHeaderTimeout:     5 * time.Second,
		ReadTimeout:           10 * time.Second,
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
	if err := resolveAssistant(&cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// resolveAssistant picks the AI provider. Explicit ASSISTANT_PROVIDER wins;
// otherwise the provider whose API key is present is used (OpenRouter first).
func resolveAssistant(cfg *Config) error {
	cfg.OpenRouterAPIKey = os.Getenv("OPENROUTER_API_KEY")
	cfg.OpenRouterBaseURL = value("OPENROUTER_BASE_URL", "https://openrouter.ai/api/v1")

	provider := os.Getenv("ASSISTANT_PROVIDER")
	if provider == "" {
		switch {
		case cfg.OpenRouterAPIKey != "":
			provider = "openrouter"
		case cfg.GoogleAPIKey != "":
			provider = "gemini"
		default:
			return nil
		}
	}
	switch provider {
	case "gemini":
		if cfg.GoogleAPIKey == "" {
			return errors.New("ASSISTANT_PROVIDER=gemini requires GOOGLE_API_KEY")
		}
		cfg.AssistantModel = value("ASSISTANT_MODEL", cfg.GenAIModel)
	case "openrouter":
		if cfg.OpenRouterAPIKey == "" {
			return errors.New("ASSISTANT_PROVIDER=openrouter requires OPENROUTER_API_KEY")
		}
		cfg.AssistantModel = value("ASSISTANT_MODEL", "google/gemini-2.5-flash")
	default:
		return errors.New("ASSISTANT_PROVIDER must be gemini or openrouter")
	}
	cfg.AssistantProvider = provider
	return nil
}

func value(key, fallback string) string {
	if current := os.Getenv(key); current != "" {
		return current
	}
	return fallback
}

// envTruthy is true for 1/true/yes/on (case-insensitive). Empty is false.
func envTruthy(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
