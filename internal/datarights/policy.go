// Package datarights provides the fail-closed policy boundary that every
// future archive, derived dataset, export, and training pipeline must call.
package datarights

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type Purpose string

const (
	PurposeRawStorage     Purpose = "raw_storage"
	PurposeDerivedData    Purpose = "derived_data"
	PurposeModelTraining  Purpose = "model_training"
	PurposeRedistribution Purpose = "redistribution"
)

var ErrNotPermitted = errors.New("provider data purpose is not permitted")

// Policy is a reviewed provider contract decision. Allowed purposes require a
// review identity, policy version, and review time; missing providers deny all.
type Policy struct {
	Provider            string
	Product             string
	PolicyVersion       string
	ReviewedBy          string
	ReviewedAt          time.Time
	ExpiresAt           time.Time
	AllowRawStorage     bool
	AllowDerivedData    bool
	AllowModelTraining  bool
	AllowRedistribution bool
}

func (p Policy) Validate() error {
	if strings.TrimSpace(p.Provider) == "" || strings.TrimSpace(p.Product) == "" {
		return errors.New("provider and product are required")
	}
	if p.anyAllowed() && (strings.TrimSpace(p.PolicyVersion) == "" || strings.TrimSpace(p.ReviewedBy) == "" || p.ReviewedAt.IsZero()) {
		return errors.New("allowed purposes require policy version, reviewer, and review time")
	}
	if !p.ExpiresAt.IsZero() && !p.ReviewedAt.IsZero() && !p.ExpiresAt.After(p.ReviewedAt) {
		return errors.New("policy expiry must follow review time")
	}
	return nil
}

func (p Policy) Allows(purpose Purpose, now time.Time) bool {
	if err := p.Validate(); err != nil || (!p.ExpiresAt.IsZero() && !now.Before(p.ExpiresAt)) {
		return false
	}
	switch purpose {
	case PurposeRawStorage:
		return p.AllowRawStorage
	case PurposeDerivedData:
		return p.AllowDerivedData
	case PurposeModelTraining:
		return p.AllowModelTraining
	case PurposeRedistribution:
		return p.AllowRedistribution
	default:
		return false
	}
}

func (p Policy) anyAllowed() bool {
	return p.AllowRawStorage || p.AllowDerivedData || p.AllowModelTraining || p.AllowRedistribution
}

// Registry is immutable after construction and safe for concurrent reads.
type Registry struct {
	policies map[string]Policy
}

func NewRegistry(policies []Policy) (*Registry, error) {
	registry := &Registry{policies: make(map[string]Policy, len(policies))}
	for _, policy := range policies {
		if err := policy.Validate(); err != nil {
			return nil, fmt.Errorf("validate data-rights policy: %w", err)
		}
		key := policyKey(policy.Provider, policy.Product)
		if _, exists := registry.policies[key]; exists {
			return nil, fmt.Errorf("duplicate data-rights policy for %s/%s", policy.Provider, policy.Product)
		}
		registry.policies[key] = policy
	}
	return registry, nil
}

func (r *Registry) Require(provider, product string, purpose Purpose, now time.Time) (Policy, error) {
	if r == nil {
		return Policy{}, fmt.Errorf("%w: registry is not configured", ErrNotPermitted)
	}
	policy, ok := r.policies[policyKey(provider, product)]
	if !ok || !policy.Allows(purpose, now) {
		return Policy{}, fmt.Errorf("%w: %s/%s for %s", ErrNotPermitted, provider, product, purpose)
	}
	return policy, nil
}

func policyKey(provider, product string) string {
	return strings.ToLower(strings.TrimSpace(provider)) + "/" + strings.ToLower(strings.TrimSpace(product))
}
