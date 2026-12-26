package migrations_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/postgres"
	"simo/server/internal/testdb"
	"simo/server/migrations"
)

// TestGeneratedIDs checks the shape and order of uuidv7() on servers that lack a built-in one.
func TestGeneratedIDs(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	before := time.Now().Add(-time.Minute)
	ids, err := postgres.Column[uuid.UUID](ctx, pool, `SELECT uuidv7() FROM generate_series(1, 2000)`)
	require.NoError(t, err)
	seen := map[uuid.UUID]bool{}
	for index, id := range ids {
		require.Equal(t, uuid.Version(7), id.Version())
		require.Equal(t, uuid.RFC4122, id.Variant())
		require.False(t, seen[id])
		seen[id] = true
		if index > 0 {
			require.LessOrEqual(t, bytes.Compare(ids[index-1][:8], id[:8]), 0, "later IDs sort later")
		}
	}
	seconds, nanoseconds := ids[0].Time().UnixTime()
	assert.WithinRange(t, time.Unix(seconds, nanoseconds), before, time.Now().Add(time.Minute))
}

// TestTransferFeesBecomeSpending upgrades a database that still has fees and budgets.
func TestTransferFeesBecomeSpending(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t)
	run := func(script string) {
		t.Helper()
		_, err := pool.Exec(ctx, script)
		require.NoError(t, err)
	}
	file := func(name string) string {
		t.Helper()
		data, err := migrations.Files.ReadFile(name)
		require.NoError(t, err)
		return string(data)
	}
	balances := func() []string {
		t.Helper()
		rows, err := postgres.Column[string](ctx, pool, `SELECT balance::text FROM wallet_balances JOIN wallets w ON w.id = wallet_id ORDER BY w.name`)
		require.NoError(t, err)
		return rows
	}

	run(`DROP SCHEMA public CASCADE; CREATE SCHEMA public`)
	run(file("0000_uuidv7.sql"))
	run(file("0001_init.sql"))
	run(`
		INSERT INTO users (id, google_sub, email) VALUES ('00000000-0000-0000-0000-000000000001', 'g', 'a@example.test');
		INSERT INTO wallets (id, user_id, name, icon, color, initial_balance) VALUES
			('00000000-0000-0000-0000-00000000000a', '00000000-0000-0000-0000-000000000001', 'A', 'bank', '#0B6F67', 1000),
			('00000000-0000-0000-0000-00000000000b', '00000000-0000-0000-0000-000000000001', 'B', 'money', '#0B6F67', 0);
		INSERT INTO wallet_transfers (user_id, from_wallet_id, to_wallet_id, amount, fee, occurred_on) VALUES
			('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-00000000000a', '00000000-0000-0000-0000-00000000000b', 300, 5, '2026-02-10'),
			('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-00000000000b', '00000000-0000-0000-0000-00000000000a', 50, 0, '2026-02-11');
		INSERT INTO budgets (user_id, effective_month, amount) VALUES ('00000000-0000-0000-0000-000000000001', '2026-02-01', 9);
		INSERT INTO change_sets (user_id, source, operation, changes) VALUES
			('00000000-0000-0000-0000-000000000001', 'app', 'budget.set', '[{"table": "budgets", "key": ["2026-02-01"]}]'),
			('00000000-0000-0000-0000-000000000001', 'app', 'wallet.create', '[{"table": "wallets", "key": ["x"]}]')`)
	before := balances()
	run(file("0002_transfers_and_limits.sql"))

	assert.Equal(t, []string{"745.00", "250.00"}, before)
	assert.Equal(t, before, balances(), "no balance may change")
	fees, err := postgres.Column[string](ctx, pool, `SELECT concat_ws(' ', t.kind, t.amount, t.note, w.name, t.occurred_on) FROM transactions t JOIN wallets w ON w.id = t.wallet_id`)
	require.NoError(t, err)
	assert.Equal(t, []string{"expense 5.00 Phí chuyển tiền A 2026-02-10"}, fees)
	kept, err := postgres.Column[string](ctx, pool, `SELECT operation FROM change_sets`)
	require.NoError(t, err)
	assert.Equal(t, []string{"wallet.create"}, kept, "only changes that can still be undone stay")

	run(`
		UPDATE wallets SET is_default = TRUE WHERE name = 'B';
		INSERT INTO quick_entries (user_id, name, amount, wallet_id) VALUES
			('00000000-0000-0000-0000-000000000001', 'Tea', 10, NULL),
			('00000000-0000-0000-0000-000000000001', 'Rice', 45, '00000000-0000-0000-0000-00000000000a');
		INSERT INTO recurring_rules (user_id, kind, name, amount, frequency, next_run_on) VALUES
			('00000000-0000-0000-0000-000000000001', 'expense', 'Bus', 7, 'day', '2026-03-01')`)
	run(file("0003_real_wallets.sql"))
	used, err := postgres.Column[string](ctx, pool, `SELECT e.name || ' ' || w.name FROM
		(SELECT name, wallet_id FROM quick_entries UNION ALL SELECT name, wallet_id FROM recurring_rules) e
		JOIN wallets w ON w.id = e.wallet_id ORDER BY 1`)
	require.NoError(t, err)
	assert.Equal(t, []string{"Bus B", "Rice A", "Tea B"}, used, "a missing wallet becomes the default one")
}
