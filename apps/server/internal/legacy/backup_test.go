package legacy

import (
	"context"
	_ "embed"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/testdb"
)

//go:embed testdata/backup.json
var backup []byte

func TestImportBackup(t *testing.T) {
	target := testdb.Open(t)
	ctx := context.Background()

	_, err := ImportBackup(ctx, target, backup, "me@example.test", zone, true)
	require.ErrorIs(t, err, ErrNoAccount)
	_, err = target.Exec(ctx, `INSERT INTO users (google_sub, email, display_name) VALUES ('google-1', 'me@example.test', 'Me'), ('google-2', 'other@example.test', 'Other')`)
	require.NoError(t, err)

	_, err = ImportBackup(ctx, target, backup, "me@example.test", zone, false)
	require.NoError(t, err)
	assert.Empty(t, texts(t, target, `SELECT name FROM wallets`), "a trial run keeps nothing")

	report, err := ImportBackup(ctx, target, backup, "ME@example.test", zone, true)
	require.NoError(t, err)
	assert.Empty(t, report.Skipped)
	require.Len(t, report.Warnings, 1)
	assert.Contains(t, report.Warnings[0], "Ngân hàng", "a stored balance that the records do not explain is reported")

	assert.Equal(t, []string{"Me dark"}, texts(t, target, `SELECT DISTINCT display_name || ' ' || theme FROM users JOIN wallets ON user_id = users.id`))
	assert.Equal(t, []string{"Ngân hàng 13750.00 default out", "Tiền mặt 1005.50"}, texts(t, target, `
		SELECT concat_ws(' ', name, balance, CASE WHEN is_default THEN 'default' END, CASE WHEN exclude_from_total THEN 'out' END)
		FROM wallets JOIN wallet_balances ON wallet_id = id ORDER BY name`))
	assert.Equal(t, []string{"2026-01-01 300.00"}, texts(t, target, `SELECT concat_ws(' ', effective_month, amount) FROM category_limits`))
	assert.Equal(t, []string{"2026-02-01 income 9000.00 Lương", "2026-02-02 expense 44.50 Cơm Ăn uống 40+4.5 rule"}, texts(t, target, `
		SELECT concat_ws(' ', t.occurred_on, t.kind, t.amount, t.note, c.name, t.formula, CASE WHEN recurring_rule_id IS NOT NULL THEN 'rule' END)
		FROM transactions t LEFT JOIN categories c ON c.id = t.category_id ORDER BY occurred_on`))
	assert.Equal(t, []string{"2026-02-11"}, texts(t, target, `SELECT occurred_on::text FROM wallet_transfers`), "a time with a zone moves to the day at home")
	assert.Equal(t, []string{"Nam 200.00"}, texts(t, target, `SELECT name || ' ' || balance FROM debt_people JOIN debt_balances ON person_id = id`))
	assert.Equal(t, []string{"400.00"}, texts(t, target, `SELECT saved::text FROM goal_progress`))
	assert.Equal(t, []string{"Cơm {1,5} 2027-01-01"}, texts(t, target, `SELECT concat_ws(' ', name, weekdays, next_run_on) FROM recurring_rules`))

	again, err := ImportBackup(ctx, target, backup, "me@example.test", zone, true)
	require.NoError(t, err)
	assert.NotEmpty(t, again.Skipped, "a second run changes nothing")
}

func TestImportBackupRefusesOtherFiles(t *testing.T) {
	for _, text := range []string{`{`, `{}`, `{"app": "other", "version": 1, "data": {}}`, `{"app": "simo", "version": 2, "data": {}}`} {
		_, err := parseBackup([]byte(text))
		assert.Error(t, err, text)
	}
	target := testdb.Open(t)
	_, err := target.Exec(context.Background(), `INSERT INTO users (google_sub, email) VALUES ('google-1', 'me@example.test')`)
	require.NoError(t, err)
	broken := strings.ReplaceAll(string(backup), "2026-02-01", "yesterday")
	_, err = ImportBackup(context.Background(), target, []byte(broken), "me@example.test", zone, true)
	require.ErrorContains(t, err, "yesterday")
	assert.Empty(t, texts(t, target, `SELECT name FROM wallets`))
}
