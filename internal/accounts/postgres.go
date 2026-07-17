package accounts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool, now: time.Now}
}

func (s *PostgresStore) Resolve(ctx context.Context, identity Identity) (Account, error) {
	if err := identity.validate(); err != nil {
		return Account{}, err
	}
	account, err := s.lookup(ctx, identity)
	if err == nil {
		return account, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Account{}, fmt.Errorf("look up identity: %w", err)
	}

	created := Account{ID: uuid.NewString(), CreatedAt: s.now().UTC()}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Account{}, fmt.Errorf("begin account creation: %w", err)
	}
	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	if _, err := tx.Exec(ctx, `
		insert into accounts (id, created_at) values ($1, $2)
	`, created.ID, created.CreatedAt); err != nil {
		return Account{}, fmt.Errorf("insert account: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		insert into identities (issuer, subject, account_id, created_at)
		values ($1, $2, $3, $4)
		on conflict (issuer, subject) do nothing
	`, identity.Issuer, identity.Subject, created.ID, created.CreatedAt)
	if err != nil {
		return Account{}, fmt.Errorf("insert identity: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// A concurrent request linked this identity first; discard our account.
		account, err := s.lookup(ctx, identity)
		if err != nil {
			return Account{}, fmt.Errorf("look up concurrent identity: %w", err)
		}
		return account, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return Account{}, fmt.Errorf("commit account creation: %w", err)
	}
	return created, nil
}

func (s *PostgresStore) lookup(ctx context.Context, identity Identity) (Account, error) {
	var account Account
	err := s.pool.QueryRow(ctx, `
		select a.id::text, a.created_at
		from identities i
		join accounts a on a.id = i.account_id
		where i.issuer = $1 and i.subject = $2
	`, identity.Issuer, identity.Subject).Scan(&account.ID, &account.CreatedAt)
	if err != nil {
		return Account{}, err
	}
	return account, nil
}

var _ Store = (*PostgresStore)(nil)
