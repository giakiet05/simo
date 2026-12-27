package app

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/ai/llm"
)

// TestEveryToolWorks calls each tool once with valid arguments, so a wrong wiring or a
// schema that contradicts the service cannot go unnoticed.
func TestEveryToolWorks(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("tools")
	cash, bank := user.wallet("Tiền mặt", "5000000"), user.wallet("Ngân hàng", "20000000")
	food := user.category("Ăn uống")
	spent := user.spend("45000", "Cơm gà", object{"category_id": food})
	spare := user.spend("1000", "Thừa", nil)
	now := time.Now().UTC()
	for i, amt := range []string{"1500000", "1800000", "2200000", "2500000"} {
		day := time.Date(now.Year(), now.Month()-time.Month(4-i), 15, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		user.spend(amt, "Ăn tháng", object{"category_id": food, "occurred_on": day})
	}
	person := user.ok("POST", "/debt-people", object{"name": "Nam"})["id"].(string)
	debtEntry := user.ok("POST", "/debt-people/"+person+"/entries", object{"direction": "gave", "amount": "100000", "wallet_id": cash})["id"].(string)
	goal := user.ok("POST", "/goals", object{"name": "Xe", "icon": "car", "color": "#0B6F67", "target_amount": "30000000", "target_date": "2030-01-01"})["id"].(string)
	user.ok("POST", "/goals/"+goal+"/entries", object{"direction": "deposit", "amount": "500000"})
	goalEntry := items(object{"items": user.ok("GET", "/goals/"+goal, nil)["entries"]})[0]["id"].(string)
	rule := user.ok("POST", "/recurring-rules", object{"kind": "expense", "name": "Nhà", "amount": "3000000", "frequency": "month", "month_day": 5})["id"].(string)
	quick := user.ok("POST", "/quick-entries", object{"name": "Cà phê", "amount": "25000"})["id"].(string)
	transfer := user.ok("POST", "/transfers", object{"from_wallet_id": bank, "to_wallet_id": cash, "amount": "100000"})["id"].(string)
	adjustment := user.ok("POST", "/wallet-adjustments", object{"wallet_id": cash, "actual_balance": "4000000"})["id"].(string)
	mem := user.ok("POST", "/ai/memories", object{"content": "Lương về ngày 5"})["id"].(string)
	_, undoID := user.changed("PATCH", "/transactions/"+spent, object{"note": "Cơm gà xối mỡ"})
	look := object{"icon": "gift", "color": "#0B6F67"}
	with := func(base object, more object) object {
		result := object{}
		for _, part := range []object{base, more} {
			for key, value := range part {
				result[key] = value
			}
		}
		return result
	}
	show := object{"show": true}

	// In call order. A want of "confirm" means the tool must stop and ask.
	calls := []struct {
		name      string
		arguments object
		want      string
	}{
		{"undo", object{"undo_id": undoID}, "undone"},
		{"overview_view", show, "overview"},
		{"transaction_view", object{"show": true, "text": "com ga", "sort": "largest", "from": "2020-01-01"}, "transactions"},
		{"wallet_view", show, "wallets"},
		{"wallet_view", object{"show": true, "id": cash}, "wallet"},
		{"category_view", show, "categories"},
		{"category_view", object{"show": true, "id": food, "month": "2026-01"}, "categories"},
		{"limit_view", show, "limits"},
		{"debt_view", show, "debts"},
		{"debt_view", object{"show": true, "id": person}, "debt_person"},
		{"goal_view", show, "goals"},
		{"goal_view", object{"show": true, "id": goal}, "goals"},
		{"recurring_view", show, "recurring"},
		{"quick_view", show, "quick_entries"},
		{"transaction_create", object{"items": []object{{"kind": "income", "amount": "15000000", "note": "Lương"}}}, "transactions_saved"},
		{"transaction_update", object{"ids": []string{spent}, "amount": "55000", "category_id": nil}, "transaction_updated"},
		{"transaction_delete", object{"ids": []string{spare}}, "confirm"},
		{"receipt_create", object{"shop": "WinMart", "lines": []object{{"name": "Sữa tươi", "amount": "45000", "category_id": food}}}, "confirm"},
		{"wallet_create", with(look, object{"name": "Ví phụ", "initial_balance": "1000"}), "wallet_saved"},
		{"wallet_update", object{"id": bank, "name": "Techcombank"}, "wallet_saved"},
		{"wallet_adjust", object{"wallet_id": bank, "actual_balance": "19000000"}, "confirm"},
		{"wallet_adjustment_delete", object{"id": adjustment}, "confirm"},
		{"transfer_create", object{"from_wallet_id": bank, "to_wallet_id": cash, "amount": "200000"}, "transfer_saved"},
		{"transfer_update", object{"id": transfer, "amount": "150000", "note": "Rút ATM"}, "transfer_saved"},
		{"category_create", with(look, object{"kind": "expense", "name": "Thú cưng", "limit": "500000"}), "category_saved"},
		{"category_update", object{"id": food, "limit": "2000000"}, "category_saved"},
		{"debt_person_create", object{"name": "Hoàng"}, "changed"},
		{"debt_person_update", object{"id": person, "name": "Anh Nam"}, "changed"},
		{"debt_entry_create", object{"person_id": person, "direction": "received", "amount": "50000", "wallet_id": nil}, "debt_saved"},
		{"debt_entry_update", object{"id": debtEntry, "amount": "120000"}, "debt_saved"},
		{"goal_create", with(look, object{"name": "Du lịch", "target_amount": "9000000"}), "goal_saved"},
		{"goal_update", object{"id": goal, "target_date": nil}, "goal_saved"},
		{"goal_entry_create", object{"goal_id": goal, "direction": "deposit", "amount": "100000"}, "goal_saved"},
		{"recurring_create", object{"kind": "expense", "name": "Xe buýt", "amount": "7000", "frequency": "day", "weekdays": []int{1, 2, 3}}, "recurring_saved"},
		{"recurring_update", object{"id": rule, "is_active": false}, "recurring_saved"},
		{"recurring_run", object{"id": rule}, "transactions_saved"},
		{"quick_save", object{"name": "Trà đá", "amount": "5000"}, "changed"},
		{"quick_save", object{"id": quick, "name": "Cà phê sữa", "amount": "29000"}, "changed"},
		{"stats_query", object{"show": true, "from": "2020-01-01", "to": "2030-01-01", "kind": "expense", "group_by": "category"}, "stats"},
		{"stats_compare", object{"show": true, "kind": "expense"}, "comparison"},
		{"month_forecast", show, "month_forecast"},
		{"balance_forecast", show, "balance_forecast"},
		{"spending_anomalies", show, "anomalies"},
		{"recurring_detect", show, "repetitions"},
		{"goal_plan", show, "goal_plan"},
		{"scenario_simulate", object{"show": true, "changes": []object{{"type": "purchase", "amount": "5000000"}, {"type": "category_spending", "percent": -20}}}, "scenario"},
		{"purchase_check", object{"show": true, "name": "Tai nghe", "amount": "1000000", "income_amount": "18000000", "income_day": 5}, "purchase"},
		{"limit_plan", object{"save": "300000"}, "confirm"},
		{"calculate", object{"show": true, "expression": "(860000-60000)/4"}, "calculation"},
		{"screen_open", object{"screen": "wallets"}, "screen"},
		{"screen_open", object{"screen": "memories"}, "screen"},
		{"export_create", object{"format": "xlsx"}, "export"},
		{"choice_ask", object{"options": []object{{"label": "Tuấn Anh"}, {"label": "Tuấn IT", "detail": "Nợ 500k"}}}, "choices"},
		{"memory_save", object{"content": "Quẹt thẻ là ví Ngân hàng"}, "memory_saved"},
		{"memory_save", object{"id": mem, "content": "Lương về ngày 10"}, "memory_saved"},
		{"memory_delete", object{"id": mem}, "memory_deleted"},
		{"transfer_delete", object{"id": transfer}, "confirm"},
		{"debt_entry_delete", object{"id": debtEntry}, "confirm"},
		{"goal_entry_delete", object{"id": goalEntry}, "confirm"},
		{"quick_delete", object{"id": quick}, "confirm"},
		{"recurring_delete", object{"id": rule}, "confirm"},
		{"debt_person_delete", object{"id": person}, "confirm"},
		{"goal_delete", object{"id": goal}, "confirm"},
		{"category_delete", object{"id": food}, "confirm"},
		{"wallet_delete", object{"id": bank}, "confirm"},
	}
	covered := map[string]bool{}
	var offered []llm.Tool
	for _, call := range calls {
		covered[call.name] = true
		model.play(uses(call.name, call.arguments), says("ok"))
		events := user.ask(newID(), "gọi "+call.name)
		requests := model.seen()
		offered = requests[0].Tools
		last := requests[len(requests)-1].Messages
		answer := last[len(last)-1].Content
		if call.want != "confirm" {
			require.Truef(t, events[2].Name == "card", "%s: %s", call.name, answer)
			assert.Equal(t, call.want, find(t, events, "card")["type"], call.name)
			continue
		}
		require.Truef(t, events[2].Name == "confirm_required", "%s: %s", call.name, answer)
		user.ok("POST", "/ai/actions/"+find(t, events, "confirm_required")["action_id"].(string)+"/confirm", nil)
	}
	size := 0
	for _, tool := range offered {
		assert.Truef(t, covered[tool.Name], "%s is not tested", tool.Name)
		encoded, err := json.Marshal(tool.Schema)
		require.NoError(t, err)
		size += len(encoded) + len(tool.Description) + len(tool.Name)
	}
	t.Logf("%d tools, %d bytes of definitions", len(offered), size)
	// Every change went through the shared services and left nothing half done.
	var dangling int
	require.NoError(t, h.pool.QueryRow(context.Background(), `SELECT count(*) FROM ai_actions WHERE status <> 'done' AND user_id = $1`,
		uuid.MustParse(user.ok("GET", "/me", nil)["id"].(string))).Scan(&dangling))
	assert.Zero(t, dangling)
}
