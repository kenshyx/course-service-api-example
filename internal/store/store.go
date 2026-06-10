// Package store implements the data-access layer on top of PostgreSQL. Every
// tenant-scoped operation runs inside a transaction that first binds the
// current provider to a transaction-local setting, which the database's Row
// Level Security policies use to filter rows. This makes tenant isolation a
// property of the database engine rather than something each query must
// remember to enforce.
package store

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"course-service/internal/domain"
	"course-service/internal/tenant"
)

//go:embed migrations/001_init.sql
var schemaSQL string

// Store wraps a pgx connection pool and exposes tenant-scoped CRUD operations.
type Store struct {
	pool *pgxpool.Pool
}

// New returns a Store backed by the given pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Migrate applies the schema, indexes and RLS policies. The migration is
// idempotent, so it is safe to run on every startup in development.
func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, schemaSQL); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}

// inTx begins a transaction, binds the current tenant to the transaction-local
// `app.current_tenant` setting, runs fn, and commits. The setting is scoped to
// the transaction (third argument to set_config is true), so it is cleared
// automatically when the transaction ends and can never leak to another request
// reusing the pooled connection.
//
// If no provider identity is present in the context the call fails closed,
// before touching the database.
func (s *Store) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	providerID, ok := tenant.ProviderID(ctx)
	if !ok {
		return domain.ErrNotFound
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op

	if _, err := tx.Exec(ctx, "SELECT set_config('app.current_tenant', $1, true)", providerID); err != nil {
		return fmt.Errorf("bind tenant context: %w", err)
	}

	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// providerID is a small helper for INSERTs that must stamp the owning tenant.
// It is only ever called from within inTx, where the presence of the provider
// has already been verified.
func providerID(ctx context.Context) string {
	id, _ := tenant.ProviderID(ctx)
	return id
}

// translateError maps low-level pgx/PostgreSQL errors onto the domain's
// sentinel errors so the rest of the application never has to know driver
// specifics.
func translateError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			return domain.ErrConflict
		case "23503": // foreign_key_violation
			return domain.ErrInvalidReference
		}
	}
	return err
}
