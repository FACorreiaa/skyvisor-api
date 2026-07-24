// Package pats issues and authenticates long-lived personal access tokens
// (PATs) for the remote MCP connector. Tokens look like svr_pat_<random>;
// only a SHA-256 hash is persisted and the plaintext is returned exactly once.
package pats

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// Prefix identifies PAT bearer tokens so the API auth middleware can route
// them away from OIDC JWT verification.
const Prefix = "svr_pat_"

var (
	ErrNotFound = errors.New("personal access token not found")
	ErrInvalid  = errors.New("personal access token is invalid, revoked, or expired")
)

// Token is the persisted metadata for one PAT. The plaintext never appears
// here; CreateResult carries it once.
type Token struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

// CreateResult pairs the stored metadata with the one-time plaintext.
type CreateResult struct {
	Token     Token  `json:"token"`
	Plaintext string `json:"plaintext"`
}

// Identity is the snapshot of the owning identity, matching what the OIDC
// verifier would produce so account resolution behaves identically.
type Identity struct {
	Issuer  string
	Subject string
}

// CreateInput describes a new token. A zero TTL means no expiry.
type CreateInput struct {
	AccountID string
	Issuer    string
	Subject   string
	Name      string
	TTL       time.Duration
}

type Store interface {
	Create(context.Context, CreateInput) (CreateResult, error)
	List(ctx context.Context, accountID string) ([]Token, error)
	Revoke(ctx context.Context, accountID, tokenID string) error
	// Authenticate resolves a plaintext token to its owning identity,
	// updating last_used_at. Returns ErrInvalid for unknown, revoked, or
	// expired tokens.
	Authenticate(ctx context.Context, plaintext string) (Identity, error)
}

// IsPAT reports whether a bearer token is shaped like a PAT.
func IsPAT(token string) bool {
	return strings.HasPrefix(token, Prefix)
}

func newPlaintext() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return Prefix + hex.EncodeToString(buf), nil
}

func hash(plaintext string) []byte {
	sum := sha256.Sum256([]byte(plaintext))
	return sum[:]
}
