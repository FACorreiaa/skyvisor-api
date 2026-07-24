package datarights

import (
	"errors"
	"testing"
	"time"
)

func TestRegistryFailsClosed(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)
	registry, err := NewRegistry(nil)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if _, err := registry.Require("aviationstack", "flights", PurposeRawStorage, now); !errors.Is(err, ErrNotPermitted) {
		t.Fatalf("unreviewed provider error = %v", err)
	}
}

func TestRegistrySeparatesStorageDerivationAndTraining(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)
	registry, err := NewRegistry([]Policy{{
		Provider: "provider", Product: "flights", PolicyVersion: "contract-2",
		ReviewedBy: "legal@example.com", ReviewedAt: now.Add(-time.Hour),
		AllowRawStorage: true, AllowDerivedData: true,
	}})
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if _, err := registry.Require("provider", "flights", PurposeRawStorage, now); err != nil {
		t.Fatalf("raw storage should be allowed: %v", err)
	}
	if _, err := registry.Require("provider", "flights", PurposeModelTraining, now); !errors.Is(err, ErrNotPermitted) {
		t.Fatalf("training error = %v", err)
	}
}

func TestAllowedPolicyRequiresReviewEvidence(t *testing.T) {
	t.Parallel()
	_, err := NewRegistry([]Policy{{Provider: "provider", Product: "flights", AllowRawStorage: true}})
	if err == nil {
		t.Fatal("expected incomplete legal review to fail")
	}
}
