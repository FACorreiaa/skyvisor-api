package push

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"testing"
	"time"
)

func TestSignES256JWT(t *testing.T) {
	t.Parallel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	token, err := signES256JWT(key, "KEYID12345", "TEAMID1234", time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatalf("signES256JWT: %v", err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("jwt parts = %d, want 3", len(parts))
	}
	if parts[0] == "" || parts[1] == "" || parts[2] == "" {
		t.Fatalf("empty jwt segment: %q", token)
	}
}

func TestParsePKCS8ECPrivateKey(t *testing.T) {
	t.Parallel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	parsed, err := parsePKCS8ECPrivateKey(pemBytes)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.Curve != elliptic.P256() {
		t.Fatalf("curve = %v", parsed.Curve)
	}
}

func TestNewAPNSRequiresConfig(t *testing.T) {
	t.Parallel()
	if _, err := NewAPNS(Config{}); err == nil {
		t.Fatal("expected ErrNotConfigured")
	}
}
