package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

func TestOIDCVerifier(t *testing.T) {
	t.Parallel()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}
	key := jose.JSONWebKey{Key: &privateKey.PublicKey, KeyID: "test-key", Algorithm: string(jose.RS256), Use: "sig"}

	var issuer string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                                issuer,
				"jwks_uri":                              issuer + "/jwks",
				"authorization_endpoint":                issuer + "/authorize",
				"token_endpoint":                        issuer + "/token",
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/jwks":
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{key}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	issuer = server.URL

	verifier, err := newOIDCVerifier(context.Background(), issuer, "skyvisor-api", server.Client())
	if err != nil {
		t.Fatalf("create verifier: %v", err)
	}

	tests := []struct {
		name      string
		audience  string
		expiresAt time.Time
		wantError bool
	}{
		{name: "valid identity", audience: "skyvisor-api", expiresAt: time.Now().Add(time.Hour)},
		{name: "wrong audience", audience: "another-api", expiresAt: time.Now().Add(time.Hour), wantError: true},
		{name: "expired token", audience: "skyvisor-api", expiresAt: time.Now().Add(-time.Hour), wantError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rawToken := signedToken(t, privateKey, issuer, tt.audience, tt.expiresAt)
			principal, err := verifier.Verify(context.Background(), rawToken)
			if tt.wantError {
				if err == nil {
					t.Fatal("Verify() expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("Verify() error = %v", err)
			}
			if principal.Subject != "oidc|traveler" || principal.Email != "traveler@example.com" {
				t.Fatalf("principal = %#v", principal)
			}
		})
	}
}

func signedToken(t *testing.T, privateKey *rsa.PrivateKey, issuer, audience string, expiresAt time.Time) string {
	t.Helper()
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: privateKey},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "test-key"),
	)
	if err != nil {
		t.Fatalf("create signer: %v", err)
	}
	rawToken, err := jwt.Signed(signer).Claims(map[string]any{
		"iss":            issuer,
		"sub":            "oidc|traveler",
		"aud":            audience,
		"iat":            time.Now().Add(-time.Minute).Unix(),
		"exp":            expiresAt.Unix(),
		"email":          "traveler@example.com",
		"email_verified": true,
		"name":           "Traveler",
	}).Serialize()
	if err != nil {
		t.Fatalf("serialize token: %v", err)
	}
	return rawToken
}
