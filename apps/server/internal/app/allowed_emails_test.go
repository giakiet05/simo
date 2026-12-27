package app

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/config"
)

// Only listed people may come in, also when they signed in before the list existed.
func TestAllowedEmails(t *testing.T) {
	open := start(t)
	owner, guest := open.signIn("owner"), open.signIn("guest")

	cfg := config.Config{
		DevLogin: true, WebOrigins: []string{webOrigin}, GoogleClientIDs: []string{"test"}, ClientIPHeader: clientIPHeader,
		AllowedEmails: []string{"Owner@Example.test"},
	}
	server, err := NewWithModel(cfg, open.pool, slog.Default(), nil)
	require.NoError(t, err)
	closed := harness{t: t, app: server, pool: open.pool}
	owner.harness, guest.harness = closed, closed

	owner.ok("GET", "/me", nil)
	closed.signIn("owner").ok("GET", "/me", nil)

	guest.fails("UNAUTHENTICATED", "GET", "/me", nil)
	anonymous := client{harness: closed}
	for _, email := range []string{"guest@example.test", "stranger@example.test", "owner@example.test.evil.test"} {
		anonymous.fails("NOT_INVITED", "POST", "/auth/google", object{"id_token": "dev:" + email, "platform": "mobile"})
	}
	var accounts int
	require.NoError(t, open.pool.QueryRow(t.Context(), `SELECT count(*) FROM users`).Scan(&accounts))
	assert.Equal(t, 2, accounts, "a refused person must not get an account")
}
