// Package testdb gives each integration test its own migrated database.
package testdb

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"simo-online/server/internal/postgres"
	"simo-online/server/migrations"
)

// Open creates a database on the server named by TEST_DATABASE_URL and drops it when
// the test ends. Without the variable the test is skipped, except in CI, where a
// silently skipped suite would hide failures.
func Open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	server := os.Getenv("TEST_DATABASE_URL")
	if server == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL is required in CI")
		}
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	name := "simo_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	execute(t, server, "CREATE DATABASE "+name)
	target, err := url.Parse(server)
	require.NoError(t, err)
	target.Path = "/" + name
	pool, err := postgres.Open(ctx, target.String(), 8)
	require.NoError(t, err)
	t.Cleanup(func() {
		pool.Close()
		execute(t, server, "DROP DATABASE "+name+" WITH (FORCE)")
	})
	require.NoError(t, postgres.Migrate(ctx, pool, migrations.Files))
	return pool
}

func execute(t *testing.T, server, statement string) {
	t.Helper()
	ctx := context.Background()
	connection, err := pgx.Connect(ctx, server)
	require.NoError(t, err)
	defer func() { require.NoError(t, connection.Close(ctx)) }()
	_, err = connection.Exec(ctx, statement)
	require.NoError(t, err)
}
