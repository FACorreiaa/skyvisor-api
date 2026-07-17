package accounts

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

var ErrInvalidIdentity = errors.New("identity issuer and subject are required")

// Identity is one external OIDC identity (issuer + subject pair). Several
// identities may map to the same internal account.
type Identity struct {
	Issuer  string
	Subject string
}

// Account is the internal, provider-independent owner of trips, billing, and
// entitlements. Its ID is the only identifier other tables may reference.
type Account struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
}

type Store interface {
	// Resolve returns the account linked to the identity, creating both on
	// first sight. It is safe to call concurrently for the same identity.
	Resolve(context.Context, Identity) (Account, error)
}

func (i Identity) validate() error {
	if strings.TrimSpace(i.Issuer) == "" || strings.TrimSpace(i.Subject) == "" {
		return ErrInvalidIdentity
	}
	return nil
}

type MemoryStore struct {
	mu       sync.Mutex
	accounts map[Identity]Account
	now      func() time.Time
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{accounts: make(map[Identity]Account), now: time.Now}
}

func (s *MemoryStore) Resolve(_ context.Context, identity Identity) (Account, error) {
	if err := identity.validate(); err != nil {
		return Account{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if account, ok := s.accounts[identity]; ok {
		return account, nil
	}
	account := Account{ID: uuid.NewString(), CreatedAt: s.now().UTC()}
	s.accounts[identity] = account
	return account, nil
}

type accountContextKey struct{}

func WithAccount(ctx context.Context, account Account) context.Context {
	return context.WithValue(ctx, accountContextKey{}, account)
}

func FromContext(ctx context.Context) (Account, bool) {
	account, ok := ctx.Value(accountContextKey{}).(Account)
	return account, ok && account.ID != ""
}

var _ Store = (*MemoryStore)(nil)
