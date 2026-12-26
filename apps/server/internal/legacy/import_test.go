package legacy

import (
	"context"
	_ "embed"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo-online/server/internal/postgres"
	"simo-online/server/internal/testdb"
)

//go:embed testdata/old_schema.sql
var oldSchema string

//go:embed testdata/old_data.sql
var oldRows string

const zone = "Asia/Ho_Chi_Minh"

// open returns a new database and, in its "old" schema, one of the old app.
func open(t *testing.T) (source, target *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	target = testdb.Open(t)
	_, err := target.Exec(ctx, "CREATE SCHEMA old")
	require.NoError(t, err)
	cfg := target.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = "old"
	source, err = pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(source.Close)
	for _, script := range []string{oldSchema, oldRows} {
		_, err := source.Exec(ctx, script)
		require.NoError(t, err)
	}
	return source, target
}

// texts reads rows of one text column.
func texts(t *testing.T, pool *pgxpool.Pool, sql string) []string {
	t.Helper()
	rows, err := postgres.Column[string](context.Background(), pool, sql)
	require.NoError(t, err)
	return rows
}

func TestImport(t *testing.T) {
	source, target := open(t)
	ctx := context.Background()

	trial, err := Import(ctx, source, target, "", zone, false)
	require.NoError(t, err)
	require.Len(t, trial, 2)
	assert.Empty(t, texts(t, target, `SELECT email FROM users`), "a trial run keeps nothing")

	reports, err := Import(ctx, source, target, "", zone, true)
	require.NoError(t, err)
	assert.Empty(t, reports[0].Skipped)
	assert.Equal(t, "no Google account", reports[1].Skipped)

	assert.Equal(t, []string{"en"}, texts(t, target, `SELECT language FROM users`))
	assert.Equal(t, []string{
		"Ngân hàng bank #0E8294 true false 13532.00",
		"Tiền mặt money #4CAF50 false false 1085.00",
		"Ví đã xóa wallet #5F6C78 false true -62.00",
	}, texts(t, target, `SELECT concat_ws(' ', name, icon, color, CASE WHEN is_default THEN 'true' ELSE 'false' END,
		CASE WHEN archived_at IS NULL THEN 'false' ELSE 'true' END, balance)
		FROM wallets JOIN wallet_balances ON wallet_id = id ORDER BY archived_at NULLS FIRST, sort_order`))
	assert.ElementsMatch(t, []string{"expense Ăn uống food", "income Lương tag"},
		texts(t, target, `SELECT concat_ws(' ', kind, name, icon) FROM categories`), "equal names are merged")
	assert.Equal(t, []string{"2026-01 300.00"},
		texts(t, target, `SELECT to_char(effective_month, 'YYYY-MM') || ' ' || amount FROM category_limits`))
	assert.Equal(t, []string{
		"Cơm week 1 {7} - 2027-01-03 Tiền mặt",
		"Nhà month 1 - 31 2027-01-31 Ngân hàng",
		"Xe day 1 {1,5} - 2027-01-01 Ngân hàng",
	}, texts(t, target, `SELECT concat_ws(' ', name, frequency, every, COALESCE(weekdays::text, '-'), COALESCE(month_day::text, '-'), next_run_on,
		(SELECT w.name FROM wallets w WHERE w.id = wallet_id)) FROM recurring_rules ORDER BY name`))

	assert.Equal(t, []string{"expense 65.00 45+20 Ăn uống rule", "income 9000.00 Lương", "expense 12.00 Ăn uống", "expense 40.00", "expense 5.00"},
		texts(t, target, `SELECT concat_ws(' ', t.kind, t.amount, t.formula, c.name, CASE WHEN recurring_rule_id IS NOT NULL THEN 'rule' END)
		FROM transactions t LEFT JOIN categories c ON c.id = t.category_id ORDER BY occurred_on`))
	assert.Equal(t, []string{"2026-02-11 Ngân hàng"}, texts(t, target, `SELECT concat_ws(' ', occurred_on, w.name) FROM transactions t
		JOIN wallets w ON w.id = t.wallet_id WHERE note = 'Phí chuyển tiền'`), "a transfer fee becomes spending from the source wallet")
	assert.Equal(t, []string{"2026-02-11", "2026-02-11"}, texts(t, target, `SELECT occurred_on::text FROM wallet_transfers`),
		"a transfer at 01:30 in Vietnam belongs to the next day")

	assert.Equal(t, []string{"Bình false 200.00", "Nam false 120.00", "Vay nợ cũ true -77.00"},
		texts(t, target, `SELECT concat_ws(' ', name, CASE WHEN archived_at IS NULL THEN 'false' ELSE 'true' END, balance)
		FROM debt_people JOIN debt_balances ON person_id = id ORDER BY name`))
	assert.Equal(t, []string{"Bình Ngân hàng", "Nam Tiền mặt", "Nam -", "Vay nợ cũ Ngân hàng"},
		texts(t, target, `SELECT concat_ws(' ', p.name, COALESCE(w.name, '-')) FROM debt_entries e
		JOIN debt_people p ON p.id = e.person_id LEFT JOIN wallets w ON w.id = e.wallet_id ORDER BY p.name, e.occurred_on, e.amount DESC`),
		"each payment gets the wallet of its transaction")
	assert.Equal(t, []string{"450.00"}, texts(t, target, `SELECT saved::text FROM goal_progress`))

	again, err := Import(ctx, source, target, "OLD@example.test", zone, true)
	require.NoError(t, err)
	require.Len(t, again, 1)
	assert.NotEmpty(t, again[0].Skipped, "a second run changes nothing")
}

func TestImportReplacesStarterData(t *testing.T) {
	source, target := open(t)
	ctx := context.Background()
	_, err := target.Exec(ctx, `INSERT INTO users (google_sub, email) VALUES ('google-1', 'old@example.test')`)
	require.NoError(t, err)
	_, err = target.Exec(ctx, `INSERT INTO categories (user_id, kind, name, icon, color) SELECT id, 'expense', 'Ăn uống', 'food', '#E0531A' FROM users`)
	require.NoError(t, err)
	reports, err := Import(ctx, source, target, "old@example.test", zone, true)
	require.NoError(t, err)
	assert.Empty(t, reports[0].Skipped)
	assert.Len(t, texts(t, target, `SELECT name FROM categories`), 2)
}

func TestLook(t *testing.T) {
	assert.Equal(t, "car", icon("directions_bus", "tag"))
	assert.Equal(t, "tag", icon("rocket", "tag"))
	assert.Equal(t, "#4CAF50", color("#ff4caf50", defaultColor))
	assert.Equal(t, defaultColor, color("red", defaultColor))
}
