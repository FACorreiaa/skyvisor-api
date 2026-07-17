package trips

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/FACorreiaa/skyvisor-api/internal/domain"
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

func (s *PostgresStore) List(ctx context.Context, accountID string) ([]domain.Trip, error) {
	if strings.TrimSpace(accountID) == "" {
		return nil, ErrInvalidAccount
	}
	rows, err := s.pool.Query(ctx, `
		select
			t.id::text,
			t.name,
			coalesce(
				array_agg(tf.flight_number order by tf.position)
					filter (where tf.flight_number is not null),
				'{}'::text[]
			),
			t.starts_at,
			t.created_at
		from trips t
		left join trip_flights tf on tf.trip_id = t.id
		where t.account_id = $1
		group by t.id
		order by t.created_at desc, t.id desc
	`, accountID)
	if err != nil {
		return nil, fmt.Errorf("query trips: %w", err)
	}
	trips, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Trip, error) {
		var trip domain.Trip
		var startsAt *time.Time
		if err := row.Scan(&trip.ID, &trip.Name, &trip.Flights, &startsAt, &trip.CreatedAt); err != nil {
			return domain.Trip{}, err
		}
		if startsAt != nil {
			trip.StartsAt = startsAt.UTC()
		}
		return trip, nil
	})
	if err != nil {
		return nil, fmt.Errorf("collect trips: %w", err)
	}
	return trips, nil
}

func (s *PostgresStore) Create(ctx context.Context, accountID string, input domain.CreateTrip) (domain.Trip, error) {
	if strings.TrimSpace(accountID) == "" {
		return domain.Trip{}, ErrInvalidAccount
	}
	trip := newTrip(input, s.now())
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Trip{}, fmt.Errorf("begin create trip: %w", err)
	}
	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	var startsAt *time.Time
	if !trip.StartsAt.IsZero() {
		startsAt = &trip.StartsAt
	}
	_, err = tx.Exec(ctx, `
		insert into trips (id, account_id, name, starts_at, created_at)
		values ($1, $2, $3, $4, $5)
	`, trip.ID, accountID, trip.Name, startsAt, trip.CreatedAt)
	if err != nil {
		return domain.Trip{}, fmt.Errorf("insert trip: %w", err)
	}
	for position, flightNumber := range trip.Flights {
		_, err = tx.Exec(ctx, `
			insert into trip_flights (trip_id, position, flight_number)
			values ($1, $2, $3)
		`, trip.ID, position, flightNumber)
		if err != nil {
			return domain.Trip{}, fmt.Errorf("insert trip flight: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Trip{}, fmt.Errorf("commit create trip: %w", err)
	}
	return trip, nil
}

func (s *PostgresStore) Delete(ctx context.Context, accountID, id string) error {
	if strings.TrimSpace(accountID) == "" {
		return ErrInvalidAccount
	}
	tag, err := s.pool.Exec(ctx, `delete from trips where id = $1 and account_id = $2`, id, accountID)
	if err != nil {
		return fmt.Errorf("delete trip: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

var _ Store = (*PostgresStore)(nil)
