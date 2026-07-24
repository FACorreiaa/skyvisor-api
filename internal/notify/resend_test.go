package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResendMailerSendsAlert(t *testing.T) {
	t.Parallel()
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/emails" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer re_test_key" {
			t.Errorf("missing bearer, got %q", r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	mailer := NewResend("re_test_key", "SkyVisor <alerts@skyvisor.app>")
	mailer.base = server.URL
	err := mailer.SendAlert(context.Background(), Alert{
		To:      "traveler@example.com",
		Subject: "TP1363 gate changed",
		Body:    "New gate: 12A",
	})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if got["from"] != "SkyVisor <alerts@skyvisor.app>" || got["subject"] != "TP1363 gate changed" {
		t.Fatalf("unexpected payload: %v", got)
	}
}

func TestResendMailerErrorsOnFailure(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"invalid key"}`, http.StatusUnauthorized)
	}))
	defer server.Close()

	mailer := NewResend("bad", "alerts@skyvisor.app")
	mailer.base = server.URL
	if err := mailer.SendAlert(context.Background(), Alert{To: "x@example.com"}); err == nil {
		t.Fatal("expected error on 401")
	}
}

func TestNewPrefersResendOverSMTP(t *testing.T) {
	t.Parallel()
	m := New(Config{Host: "smtp.example.com", From: "a@b.c", ResendAPIKey: "re_key"})
	if _, ok := m.(ResendMailer); !ok {
		t.Fatalf("want ResendMailer, got %T", m)
	}
}
