package pats

import (
	"context"
	"errors"
	"log/slog"
	"time"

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

func (s *PostgresStore) Create(ctx context.Context, input CreateInput) (CreateResult, error) {
	plaintext, err := newPlaintext()
	if err != nil {
		return CreateResult{}, err
	}
	now := s.now().UTC()
	var expires *time.Time
	if input.TTL > 0 {
		e := now.Add(input.TTL)
		expires = &e
	}
	var id string
	err = s.pool.QueryRow(ctx, `
		insert into personal_access_tokens (account_id, issuer, subject, name, token_hash, created_at, expires_at)
		values ($1, $2, $3, $4, $5, $6, $7)
		returning id
	`, input.AccountID, input.Issuer, input.Subject, input.Name, hash(plaintext), now, expires).Scan(&id)
	if err != nil {
		return CreateResult{}, err
	}
	return CreateResult{
		Token:     Token{ID: id, Name: input.Name, CreatedAt: now, ExpiresAt: expires},
		Plaintext: plaintext,
	}, nil
}

func (s *PostgresStore) List(ctx context.Context, accountID string) ([]Token, error) {
	rows, err := s.pool.Query(ctx, `
		select id, name, created_at, expires_at, last_used_at, revoked_at
		from personal_access_tokens
		where account_id = $1
		order by created_at desc
	`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Token
	for rows.Next() {
		var t Token
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt, &t.RevokedAt); err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

func (s *PostgresStore) Revoke(ctx context.Context, accountID, tokenID string) error {
	tag, err := s.pool.Exec(ctx, `
		update personal_access_tokens
		set revoked_at = $3
		where id = $1 and account_id = $2 and revoked_at is null
	`, tokenID, accountID, s.now().UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) Authenticate(ctx context.Context, plaintext string) (Identity, error) {
	var (
		id       string
		identity Identity
		expires  *time.Time
		revoked  *time.Time
	)
	err := s.pool.QueryRow(ctx, `
		select id, issuer, subject, expires_at, revoked_at
		from personal_access_tokens
		where token_hash = $1
	`, hash(plaintext)).Scan(&id, &identity.Issuer, &identity.Subject, &expires, &revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return Identity{}, ErrInvalid
	}
	if err != nil {
		return Identity{}, err
	}
	now := s.now().UTC()
	if revoked != nil || (expires != nil && now.After(*expires)) {
		return Identity{}, ErrInvalid
	}
	if _, err := s.pool.Exec(ctx, `
		update personal_access_tokens set last_used_at = $2 where id = $1
	`, id, now); err != nil {
		slog.WarnContext(ctx, "update pat last_used_at", "error", err)
	}
	return identity, nil
}
