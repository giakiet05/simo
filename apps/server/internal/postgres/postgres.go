// Package postgres opens the database, runs migrations and holds query helpers.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Querier runs statements on a pool or inside a transaction.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Pool is a Querier that can also start transactions.
type Pool interface {
	Querier
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Open connects to the database and checks that it answers.
func Open(ctx context.Context, url string, maxConnections int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("DATABASE_URL is not a valid connection string")
	}
	cfg.MaxConns = maxConnections
	// Undo compares row snapshots as text, so timestamps must always print the same way.
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// Migrate applies pending SQL files in name order, one transaction for all.
//
// An advisory lock keeps two starting servers from applying the same file.
func Migrate(ctx context.Context, pool Pool, files fs.FS) error {
	return InTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7466001)`); err != nil {
			return fmt.Errorf("lock migrations: %w", err)
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
			name TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
			return fmt.Errorf("create migration table: %w", err)
		}
		applied, err := Column[string](ctx, tx, `SELECT name FROM schema_migrations`)
		if err != nil {
			return err
		}
		names, err := fs.Glob(files, "*.sql")
		if err != nil {
			return fmt.Errorf("list migrations: %w", err)
		}
		slices.Sort(names)
		for _, name := range names {
			if slices.Contains(applied, name) {
				continue
			}
			script, err := fs.ReadFile(files, name)
			if err != nil {
				return fmt.Errorf("read migration %s: %w", name, err)
			}
			if _, err := tx.Exec(ctx, string(script)); err != nil {
				return fmt.Errorf("apply migration %s: %w", name, err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
				return fmt.Errorf("record migration %s: %w", name, err)
			}
		}
		return nil
	})
}

// InTx runs fn in a transaction and rolls back when it returns an error or panics.
func InTx(ctx context.Context, pool Pool, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, fn)
}

// All reads every row into structs matched by db tags.
func All[T any](ctx context.Context, q Querier, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByName[T])
	if err != nil {
		return nil, fmt.Errorf("read rows: %w", err)
	}
	if items == nil {
		items = []T{}
	}
	return items, nil
}

// One reads a single row into a struct. It returns pgx.ErrNoRows when nothing matches.
func One[T any](ctx context.Context, q Querier, sql string, args ...any) (T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		var zero T
		return zero, fmt.Errorf("query: %w", err)
	}
	item, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[T])
	if err != nil {
		return item, fmt.Errorf("read row: %w", err)
	}
	return item, nil
}

// Column reads a single column.
func Column[T any](ctx context.Context, q Querier, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowTo[T])
	if err != nil {
		return nil, fmt.Errorf("read column: %w", err)
	}
	return items, nil
}

// Scalar reads one value.
func Scalar[T any](ctx context.Context, q Querier, sql string, args ...any) (T, error) {
	var value T
	if err := q.QueryRow(ctx, sql, args...).Scan(&value); err != nil {
		return value, fmt.Errorf("read value: %w", err)
	}
	return value, nil
}

// NotFound reports that a query returned no row.
func NotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// Constraint returns the violated constraint name, or "" for other errors.
func Constraint(err error) string {
	var failure *pgconn.PgError
	if errors.As(err, &failure) && len(failure.Code) == 5 && failure.Code[:2] == "23" {
		return failure.ConstraintName
	}
	return ""
}
