package accounts

import (
	"context"
	"errors"
	"testing"
)

func TestMemoryStoreResolve(t *testing.T) {
	t.Parallel()
	store := NewMemoryStore()
	ctx := context.Background()

	alice := Identity{Issuer: "https://issuer.test", Subject: "oidc|alice"}
	first, err := store.Resolve(ctx, alice)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if first.ID == "" {
		t.Fatal("Resolve() returned an empty account ID")
	}

	second, err := store.Resolve(ctx, alice)
	if err != nil {
		t.Fatalf("Resolve(existing) error = %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("Resolve(existing) ID = %q, want %q", second.ID, first.ID)
	}

	other, err := store.Resolve(ctx, Identity{Issuer: "https://issuer.test", Subject: "oidc|bob"})
	if err != nil {
		t.Fatalf("Resolve(other) error = %v", err)
	}
	if other.ID == first.ID {
		t.Fatal("different identities resolved to the same account")
	}

	sameSubjectOtherIssuer, err := store.Resolve(ctx, Identity{Issuer: "https://other-issuer.test", Subject: "oidc|alice"})
	if err != nil {
		t.Fatalf("Resolve(other issuer) error = %v", err)
	}
	if sameSubjectOtherIssuer.ID == first.ID {
		t.Fatal("identities from different issuers resolved to the same account")
	}

	for _, invalid := range []Identity{
		{},
		{Issuer: "https://issuer.test"},
		{Subject: "oidc|alice"},
		{Issuer: "   ", Subject: "oidc|alice"},
	} {
		if _, err := store.Resolve(ctx, invalid); !errors.Is(err, ErrInvalidIdentity) {
			t.Fatalf("Resolve(%#v) error = %v, want ErrInvalidIdentity", invalid, err)
		}
	}
}
