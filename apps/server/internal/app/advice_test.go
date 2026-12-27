package app

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seedLimitHistory inserts 4 prior months of spending so PlanLimits has 3 full months.
func seedLimitHistory(user client, food, shop string) {
	now := time.Now().UTC()
	m := func(back int) string {
		return time.Date(now.Year(), now.Month()-time.Month(back), 10, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	user.spend("100000", "Seed oldest", object{"category_id": food, "occurred_on": m(4)})
	for i, amt := range []string{"3300000", "4200000", "4500000"} {
		user.spend(amt, "Food month", object{"category_id": food, "occurred_on": m(3 - i)})
	}
	for i, amt := range []string{"1400000", "2600000", "2800000"} {
		user.spend(amt, "Shop month", object{"category_id": shop, "occurred_on": m(3 - i)})
	}
}

func TestPurchaseCheckWritesNothing(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("advice-read")
	user.wallet("Ví chính", "38000000")
	userID := uuid.MustParse(user.ok("GET", "/me", nil)["id"].(string))

	var before int
	require.NoError(t, h.pool.QueryRow(context.Background(), `SELECT count(*) FROM change_sets WHERE user_id = $1`, userID).Scan(&before))

	for range 3 {
		model.play(uses("purchase_check", object{
			"name": "Laptop", "amount": "25000000", "income_amount": "18000000", "income_day": 5, "show": true,
		}), says("Chưa nên"))
		events := user.ask(newID(), "mua laptop 25 triệu được không")
		card := find(t, events, "card")
		assert.Equal(t, "purchase", card["type"])
	}

	var after int
	require.NoError(t, h.pool.QueryRow(context.Background(), `SELECT count(*) FROM change_sets WHERE user_id = $1`, userID).Scan(&after))
	assert.Equal(t, before, after)
}

func TestPurchaseCheckNeedIncomeEmitsNoCard(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("advice-need-income")
	user.wallet("Ví chính", "10000000")

	model.play(uses("purchase_check", object{"name": "Laptop", "amount": "25000000", "show": true}), says("Lương bạn bao nhiêu, ngày mấy?"))
	events := user.ask(newID(), "mua laptop 25 triệu được không")
	for _, ev := range events {
		assert.NotEqual(t, "card", ev.Name)
	}
}

func TestLimitPlanProposeConfirmUndoAndReplace(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("advice-limits")
	other := h.signIn("advice-limits-other")
	user.wallet("Ví chính", "30000000")
	food := user.category("Ăn uống")
	shop := user.category("Mua sắm")
	seedLimitHistory(user, food, shop)

	// 1. First proposal.
	model.play(uses("limit_plan", object{"save": "1000000"}), says("Đề xuất 1"))
	events1 := user.ask(newID(), "muốn dư thêm 1 triệu")
	confirm1 := find(t, events1, "confirm_required")
	assert.Equal(t, "limit_plan", confirm1["type"])
	action1 := confirm1["action_id"].(string)

	// 2. Another user cannot confirm action1 -> NOT_FOUND.
	res := other.send("POST", "/ai/actions/"+action1+"/confirm", nil)
	assert.Equal(t, http.StatusNotFound, res.Status)

	// 3. Second proposal cancels action1 automatically.
	model.play(uses("limit_plan", object{"save": "1000000", "keep_category_ids": []string{food}}), says("Đề xuất 2"))
	events2 := user.ask(newID(), "đừng đụng ăn uống")
	confirm2 := find(t, events2, "confirm_required")
	assert.Equal(t, "limit_plan", confirm2["type"])
	action2 := confirm2["action_id"].(string)

	var status1 string
	require.NoError(t, h.pool.QueryRow(context.Background(), `SELECT status FROM ai_actions WHERE id = $1`, action1).Scan(&status1))
	assert.Equal(t, "cancelled", status1)

	// 4. Confirming action2 twice concurrently: exactly one succeeds.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	var undoID string
	var mu sync.Mutex
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r := user.send("POST", "/ai/actions/"+action2+"/confirm", nil)
			codes[idx] = r.Status
			if r.Status == http.StatusOK {
				var body struct {
					UndoID string `json:"undo_id"`
				}
				require.NoError(t, json.Unmarshal(r.Body.Data, &body))
				mu.Lock()
				undoID = body.UndoID
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	assert.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, codes)
	require.NotEmpty(t, undoID)

	// Verify shop limit is set and food limit is still nil.
	cats := items(user.ok("GET", "/categories", nil))
	findLimit := func(id string) any {
		for _, c := range cats {
			if c["id"] == id {
				return c["limit"]
			}
		}
		return nil
	}
	assert.Nil(t, findLimit(food))
	assert.Equal(t, "1820000", findLimit(shop))

	// 5. Undo reverts all limits set by the batch.
	user.ok("POST", "/undo/"+undoID, nil)
	cats = items(user.ok("GET", "/categories", nil))
	assert.Nil(t, findLimit(shop))
}

func TestLimitPlanDeletedCategoryFailsAtomically(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("advice-deleted-cat")
	user.wallet("Ví chính", "30000000")
	food := user.category("Ăn uống")
	shop := user.category("Mua sắm")
	seedLimitHistory(user, food, shop)

	model.play(uses("limit_plan", object{"save": "1000000"}), says("Đề xuất"))
	events := user.ask(newID(), "cắt 1 triệu")
	actionID := find(t, events, "confirm_required")["action_id"].(string)

	// Delete one category before confirming.
	user.ok("DELETE", "/categories/"+shop, nil)

	res := user.send("POST", "/ai/actions/"+actionID+"/confirm", nil)
	assert.Equal(t, http.StatusUnprocessableEntity, res.Status)

	// Food must not have received a limit either.
	cats := items(user.ok("GET", "/categories", nil))
	for _, c := range cats {
		if c["id"] == food {
			assert.Nil(t, c["limit"])
		}
	}
}
