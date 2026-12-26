package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestMoneyNeverOutgrowsItsType fills an account to the limit. Beyond it every way of
// writing money is refused, and everything can still be read and deleted.
func TestMoneyNeverOutgrowsItsType(t *testing.T) {
	h := start(t)
	c := h.signIn("kiet")
	cash, bank := c.wallet("Cash", "999999999999"), c.wallet("Bank", "0")
	c.fails("VALIDATION_FAILED amount OUT_OF_RANGE", "POST", "/transactions", object{"kind": "income", "amount": "1000000000", "wallet_id": cash})
	c.fails("VALIDATION_FAILED initial_balance OUT_OF_RANGE", "POST", "/wallets", object{"name": "Big", "icon": "bank", "color": "#0B6F67", "initial_balance": "1000000000000"})

	fill := func(count int) {
		h.exec(`INSERT INTO transactions (user_id, kind, amount, wallet_id, occurred_on)
			SELECT user_id, 'income', 999999999, id, now()::date FROM wallets, generate_series(1, $2::int) WHERE id = $1::text::uuid`, bank, count)
	}
	fill(98998)
	assert.Equal(t, "98997999901002", c.balance(bank))
	page := c.ok("GET", "/transactions?limit=1", nil)
	assert.Equal(t, "98997999901002", page["summary"].(object)["income"])

	// Correcting a balance far above one trillion needs a difference of the same size.
	body := object{"wallet_id": bank, "actual_balance": "5"}
	c.fails("VALIDATION_FAILED amount TOTAL_TOO_LARGE", "POST", "/wallet-adjustments", body)
	h.exec(`DELETE FROM transactions WHERE id IN (SELECT id FROM transactions LIMIT 50000)`)
	_, undoID := c.changed("POST", "/wallet-adjustments", body)
	assert.Equal(t, "5", c.balance(bank))
	c.undo(undoID)

	fill(50000)
	last := c.ok("POST", "/transactions", object{"kind": "income", "amount": "999999999", "wallet_id": cash})["id"].(string)
	_, deleted := c.changed("DELETE", "/transactions/"+last, nil)
	fill(2)
	for path, body := range map[string]object{
		"/transactions":    {"kind": "income", "amount": "999999999", "wallet_id": cash},
		"/transfers":       {"from_wallet_id": cash, "to_wallet_id": bank, "amount": "999999999"},
		"/recurring-rules": {"kind": "income", "name": "Rent", "amount": "999999999", "frequency": "day", "wallet_id": cash},
		"/goals":           {"name": "House", "icon": "home", "color": "#0B6F67", "target_amount": "999999999999"},
	} {
		c.fails("VALIDATION_FAILED amount TOTAL_TOO_LARGE", "POST", path, body)
	}
	c.fails("VALIDATION_FAILED amount TOTAL_TOO_LARGE", "POST", "/undo/"+deleted, nil)
	for _, path := range []string{"/overview?month=" + month(0), "/transactions", "/wallets", "/wallets/" + bank, "/recurring-rules"} {
		c.ok("GET", path, nil)
	}
}
