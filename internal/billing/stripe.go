package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var ErrNotConfigured = errors.New("stripe billing is not configured")
var ErrInvalidWebhook = errors.New("invalid stripe webhook signature")

// Config holds Stripe Checkout settings. When SecretKey is empty the service
// is disabled and only dev activation may apply.
type Config struct {
	SecretKey      string
	WebhookSecret  string
	PriceID        string
	SuccessURL     string
	CancelURL      string
	DevMode        bool
	HTTPClient     *http.Client
}

type Service struct {
	cfg Config
}

func New(cfg Config) *Service {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Service{cfg: cfg}
}

func (s *Service) Configured() bool {
	return s != nil && s.cfg.SecretKey != "" && s.cfg.PriceID != "" && s.cfg.SuccessURL != "" && s.cfg.CancelURL != ""
}

func (s *Service) DevMode() bool {
	return s != nil && s.cfg.DevMode
}

type CheckoutSession struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// CreateCheckoutSession starts a Stripe Checkout subscription for Pro.
// clientReferenceID must be the SkyVisor account ID.
func (s *Service) CreateCheckoutSession(ctx context.Context, accountID, customerEmail, existingCustomerID string) (CheckoutSession, error) {
	if !s.Configured() {
		return CheckoutSession{}, ErrNotConfigured
	}
	form := url.Values{}
	form.Set("mode", "subscription")
	form.Set("success_url", s.cfg.SuccessURL)
	form.Set("cancel_url", s.cfg.CancelURL)
	form.Set("client_reference_id", accountID)
	form.Set("line_items[0][price]", s.cfg.PriceID)
	form.Set("line_items[0][quantity]", "1")
	form.Set("metadata[account_id]", accountID)
	form.Set("subscription_data[metadata][account_id]", accountID)
	if existingCustomerID != "" {
		form.Set("customer", existingCustomerID)
	} else if customerEmail != "" {
		form.Set("customer_email", customerEmail)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.stripe.com/v1/checkout/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return CheckoutSession{}, err
	}
	req.SetBasicAuth(s.cfg.SecretKey, "")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		return CheckoutSession{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return CheckoutSession{}, fmt.Errorf("stripe checkout failed: %s", strings.TrimSpace(string(body)))
	}
	var session CheckoutSession
	if err := json.Unmarshal(body, &session); err != nil {
		return CheckoutSession{}, err
	}
	if session.URL == "" {
		return CheckoutSession{}, errors.New("stripe checkout session missing url")
	}
	return session, nil
}

// WebhookEvent is the subset of Stripe events we act on.
type WebhookEvent struct {
	Type string `json:"type"`
	Data struct {
		Object json.RawMessage `json:"object"`
	} `json:"data"`
}

type CheckoutCompleted struct {
	AccountID      string
	CustomerID     string
	SubscriptionID string
}

type SubscriptionDeleted struct {
	AccountID      string
	SubscriptionID string
	CustomerID     string
}

func (s *Service) ParseWebhook(payload []byte, signatureHeader string) (WebhookEvent, error) {
	if s == nil || s.cfg.WebhookSecret == "" {
		return WebhookEvent{}, ErrNotConfigured
	}
	if err := verifyStripeSignature(payload, signatureHeader, s.cfg.WebhookSecret, time.Now()); err != nil {
		return WebhookEvent{}, err
	}
	var event WebhookEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return WebhookEvent{}, err
	}
	return event, nil
}

func ParseCheckoutCompleted(raw json.RawMessage) (CheckoutCompleted, error) {
	var object struct {
		ClientReferenceID string `json:"client_reference_id"`
		Customer          string `json:"customer"`
		Subscription      string `json:"subscription"`
		Metadata          struct {
			AccountID string `json:"account_id"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(raw, &object); err != nil {
		return CheckoutCompleted{}, err
	}
	accountID := object.Metadata.AccountID
	if accountID == "" {
		accountID = object.ClientReferenceID
	}
	if accountID == "" {
		return CheckoutCompleted{}, errors.New("checkout session missing account id")
	}
	return CheckoutCompleted{
		AccountID:      accountID,
		CustomerID:     object.Customer,
		SubscriptionID: object.Subscription,
	}, nil
}

func ParseSubscriptionDeleted(raw json.RawMessage) (SubscriptionDeleted, error) {
	var object struct {
		ID       string `json:"id"`
		Customer string `json:"customer"`
		Metadata struct {
			AccountID string `json:"account_id"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(raw, &object); err != nil {
		return SubscriptionDeleted{}, err
	}
	return SubscriptionDeleted{
		AccountID:      object.Metadata.AccountID,
		SubscriptionID: object.ID,
		CustomerID:     object.Customer,
	}, nil
}

func verifyStripeSignature(payload []byte, header, secret string, now time.Time) error {
	var timestamp string
	var signatures []string
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		switch key {
		case "t":
			timestamp = value
		case "v1":
			signatures = append(signatures, value)
		}
	}
	if timestamp == "" || len(signatures) == 0 {
		return ErrInvalidWebhook
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ErrInvalidWebhook
	}
	if now.Unix()-ts > 300 || ts-now.Unix() > 300 {
		return ErrInvalidWebhook
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	for _, signature := range signatures {
		if hmac.Equal([]byte(expected), []byte(signature)) {
			return nil
		}
	}
	return ErrInvalidWebhook
}
