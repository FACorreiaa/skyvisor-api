package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ResendMailer delivers alerts through the Resend HTTP API. It is selected by
// New when a Resend API key is configured, taking precedence over SMTP.
type ResendMailer struct {
	apiKey string
	from   string
	http   *http.Client
	base   string
}

func NewResend(apiKey, from string) ResendMailer {
	return ResendMailer{
		apiKey: apiKey,
		from:   from,
		http:   &http.Client{Timeout: 10 * time.Second},
		base:   "https://api.resend.com",
	}
}

func (m ResendMailer) SendAlert(ctx context.Context, alert Alert) error {
	if alert.To == "" {
		return nil
	}
	payload, err := json.Marshal(map[string]any{
		"from":    m.from,
		"to":      []string{alert.To},
		"subject": alert.Subject,
		"text":    alert.Body,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.base+"/emails", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := m.http.Do(req)
	if err != nil {
		return fmt.Errorf("resend send: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("resend send returned %d: %s", resp.StatusCode, body)
	}
	return nil
}
