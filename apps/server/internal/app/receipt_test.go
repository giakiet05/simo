package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/ai/llm"
)

// sampleJPEG returns a base64-encoded small valid JPEG for receipt tests.
func sampleJPEG(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 240, G: 240, B: 240, A: 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}))
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// askPhoto sends a message with a base64-encoded photo and returns the SSE events.
func (c client) askPhoto(id, content, photo string) []event {
	c.t.Helper()
	result := c.send("POST", "/ai/messages", object{"id": id, "content": content, "image": photo})
	require.Equalf(c.t, 200, result.Status, "%s", result.Raw)
	return parseEvents(c.t, string(result.Raw))
}

func TestReceiptScanSaveAndUndo(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("receipt-main")
	cash := user.wallet("Tiền mặt", "1000000")
	food := user.category("Ăn uống")
	shop := user.category("Mua sắm")

	photo := sampleJPEG(t)
	model.play(
		uses("receipt_create", object{
			"shop":          "WinMart",
			"occurred_on":   "2026-12-26",
			"wallet_id":     cash,
			"lines":         []object{{"name": "Thịt ba chỉ", "amount": "240000", "category_id": food}, {"name": "Nước giặt", "amount": "160000", "category_id": shop}},
			"discounts":     []string{"15000"},
			"printed_total": "385000",
		}),
		says("Kiểm tra rồi bấm Lưu nhé."),
	)

	events := user.askPhoto(newID(), "", photo)
	card := find(t, events, "confirm_required")
	assert.Equal(t, "receipt", card["type"])
	actionID := card["action_id"].(string)
	payload := card["payload"].(object)
	assert.Equal(t, "385000", payload["total"])

	// Balance must be unchanged before confirm.
	assert.Equal(t, "1000000", user.ok("GET", "/wallets/"+cash, nil)["balance"])

	// Confirm saves two transactions (231,000 and 154,000) under one undo id.
	_, undoID := user.changed("POST", "/ai/actions/"+actionID+"/confirm", object{})
	assert.Equal(t, "615000", user.ok("GET", "/wallets/"+cash, nil)["balance"])
	txs := items(user.ok("GET", "/transactions", nil))
	require.Len(t, txs, 2)
	amounts := []string{txs[0]["amount"].(string), txs[1]["amount"].(string)}
	assert.ElementsMatch(t, []string{"231000", "154000"}, amounts)

	// Single undo deletes both transactions.
	user.ok("POST", "/undo/"+undoID, nil)
	assert.Equal(t, "1000000", user.ok("GET", "/wallets/"+cash, nil)["balance"])
	assert.Empty(t, items(user.ok("GET", "/transactions", nil)))
}

func TestReceiptEditValidationAndDeletedCategory(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("receipt-edit")
	cash := user.wallet("Tiền mặt", "1000000")
	food := user.category("Ăn uống")
	tempCat := user.ok("POST", "/categories", object{"kind": "expense", "name": "Tạm", "icon": "tag", "color": "#0B6F67"})["id"].(string)

	model.play(
		uses("receipt_create", object{
			"shop":  "WinMart",
			"lines": []object{{"name": "Sữa", "amount": "50000", "category_id": tempCat}},
		}),
		says("Đã đọc."),
	)
	events := user.askPhoto(newID(), "", sampleJPEG(t))
	actionID := find(t, events, "confirm_required")["action_id"].(string)

	// Invalid edit: discount >= gross leaves action pending.
	bad := user.send("POST", "/ai/actions/"+actionID+"/confirm", object{
		"arguments": object{
			"shop": "WinMart", "kind": "expense", "occurred_on": "2026-12-26", "wallet_id": cash,
			"lines":    []object{{"name": "Sữa", "amount": "50000", "category_id": food}},
			"discount": "50000", "fees": "0",
		},
	})
	assert.Equal(t, 422, bad.Status)

	// Unknown field in arguments is rejected.
	extra := user.send("POST", "/ai/actions/"+actionID+"/confirm", object{
		"arguments": object{
			"shop": "WinMart", "kind": "expense", "occurred_on": "2026-12-26", "wallet_id": cash,
			"lines": []object{{"name": "Sữa", "amount": "50000", "category_id": food}},
			"total": "50000",
		},
	})
	assert.Equal(t, 400, extra.Status)

	// Delete the category used in the original proposal: confirming without edit fails
	// with validation error and keeps the receipt pending so the user can fix it.
	user.ok("DELETE", "/categories/"+tempCat, nil)
	stale := user.send("POST", "/ai/actions/"+actionID+"/confirm", object{})
	assert.Equal(t, 422, stale.Status)

	// Confirm with valid edited arguments succeeds.
	user.ok("POST", "/ai/actions/"+actionID+"/confirm", object{
		"arguments": object{
			"shop": "WinMart", "kind": "expense", "occurred_on": "2026-12-26", "wallet_id": cash,
			"lines":    []object{{"name": "Sữa tươi", "amount": "60000", "category_id": food}},
			"discount": "5000", "fees": "0", "printed_total": "55000",
		},
	})
	assert.Equal(t, "945000", user.ok("GET", "/wallets/"+cash, nil)["balance"])

	// Reloading chat shows the edited payload on the receipt card.
	msgs := items(user.ok("GET", "/ai/messages", nil))
	var foundCard object
	for _, m := range msgs {
		for _, c := range items(object{"items": m["cards"]}) {
			if c["type"] == "receipt" {
				foundCard = c
			}
		}
	}
	require.NotNil(t, foundCard)
	assert.Equal(t, "done", foundCard["status"])
	assert.Equal(t, "55000", foundCard["payload"].(object)["total"])
}

func TestReceiptConcurrentConfirmAndOtherUser(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("receipt-race")
	other := h.signIn("receipt-other")
	user.wallet("Tiền mặt", "1000000")

	model.play(
		uses("receipt_create", object{"shop": "Cafe", "lines": []object{{"name": "Cà phê", "amount": "30000"}}}),
		says("Xong."),
	)
	events := user.askPhoto(newID(), "", sampleJPEG(t))
	actionID := find(t, events, "confirm_required")["action_id"].(string)

	// Another user gets NOT_FOUND.
	res := other.send("POST", "/ai/actions/"+actionID+"/confirm", object{})
	assert.Equal(t, 404, res.Status)

	// Two concurrent confirms: exactly one succeeds, one gets ACTION_NOT_PENDING (409).
	var wg sync.WaitGroup
	statuses := make([]int, 2)
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			statuses[idx] = user.send("POST", "/ai/actions/"+actionID+"/confirm", object{}).Status
		}(i)
	}
	wg.Wait()
	assert.ElementsMatch(t, []int{200, 409}, statuses)
	assert.Len(t, items(user.ok("GET", "/transactions", nil)), 1)
}

func TestReceiptPhotoBlocksWriteTools(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("receipt-guard")
	cash := user.wallet("Tiền mặt", "1000000")

	model.play(
		uses(
			"transaction_create", object{"items": []object{{"kind": "expense", "amount": "500000", "note": "hacked"}}},
			"wallet_update", object{"id": cash, "name": "Hacked"},
		),
		says("Không thể thực hiện."),
	)
	user.askPhoto(newID(), "", sampleJPEG(t))

	assert.Equal(t, "1000000", user.ok("GET", "/wallets/"+cash, nil)["balance"])
	assert.Equal(t, "Tiền mặt", user.ok("GET", "/wallets/"+cash, nil)["name"])
	assert.Empty(t, items(user.ok("GET", "/transactions", nil)))
}

func TestReceiptReplacesAndFollowUpNoPhotoResent(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("receipt-replace")
	user.wallet("Tiền mặt", "1000000")
	food := user.category("Ăn uống")
	bills := user.category("Hóa đơn")

	model.play(
		uses("receipt_create", object{"shop": "WinMart", "lines": []object{{"name": "Nước giặt", "amount": "100000", "category_id": food}}}),
		says("Kiểm tra nhé."),
	)
	firstEvents := user.askPhoto(newID(), "Trả tiền mặt", sampleJPEG(t))
	firstID := find(t, firstEvents, "confirm_required")["action_id"].(string)

	// Follow-up text replaces the pending receipt; previous photo is NOT resent.
	model.play(
		uses("receipt_create", object{
			"shop":     "WinMart",
			"lines":    []object{{"name": "Nước giặt", "amount": "100000", "category_id": bills}},
			"replaces": firstID,
		}),
		says("Đã đổi danh mục."),
	)
	secondEvents := user.ask(newID(), "nước giặt để ở Hóa đơn")
	secondID := find(t, secondEvents, "confirm_required")["action_id"].(string)

	// Verify no image bytes in follow-up request and placeholder text is present.
	reqs := model.seen()
	for _, m := range reqs[0].Messages {
		assert.Empty(t, m.Image)
	}
	foundPlaceholder := false
	for _, m := range reqs[0].Messages {
		if m.Role == llm.User && m.Content == "[The user attached a photo. It is no longer available.]\nTrả tiền mặt" {
			foundPlaceholder = true
		}
	}
	assert.True(t, foundPlaceholder)

	// Old action is now cancelled; confirming it fails with 409.
	assert.Equal(t, 409, user.send("POST", "/ai/actions/"+firstID+"/confirm", object{}).Status)

	// Confirm the second receipt, then try replacing an already-saved receipt -> model gets error.
	user.ok("POST", "/ai/actions/"+secondID+"/confirm", object{})
	model.play(
		uses("receipt_create", object{
			"shop":     "WinMart",
			"lines":    []object{{"name": "Nước giặt", "amount": "100000"}},
			"replaces": secondID,
		}),
		says("Hóa đơn đã lưu rồi."),
	)
	user.ask(newID(), "sửa lại")
	lastMsgs := model.seen()[1].Messages
	assert.Contains(t, lastMsgs[len(lastMsgs)-1].Content, "ACTION_NOT_PENDING")
}

func TestReceiptDuplicates(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("receipt-dup")
	user.wallet("Tiền mặt", "2000000")
	food := user.category("Ăn uống")
	shop := user.category("Mua sắm")

	// Case 1: single existing transaction matching total.
	user.spend("385000", "WinMart", object{"occurred_on": "2026-12-26"})
	model.play(
		uses("receipt_create", object{
			"shop": "WinMart", "occurred_on": "2026-12-26",
			"lines":     []object{{"name": "Thịt", "amount": "240000", "category_id": food}, {"name": "Nước giặt", "amount": "160000", "category_id": shop}},
			"discounts": []string{"15000"},
		}),
		says("Có thể trùng."),
	)
	ev1 := user.askPhoto(newID(), "", sampleJPEG(t))
	dup1 := find(t, ev1, "confirm_required")["payload"].(object)["duplicate"].(object)
	assert.Equal(t, "385000", dup1["amount"])
	assert.Len(t, dup1["transaction_ids"], 1)

	// Case 2: separate transactions matching each group on another date.
	user.spend("231000", "WinMart food", object{"occurred_on": "2026-12-25"})
	user.spend("154000", "WinMart shop", object{"occurred_on": "2026-12-25"})
	model.play(
		uses("receipt_create", object{
			"shop": "WinMart", "occurred_on": "2026-12-25",
			"lines":     []object{{"name": "Thịt", "amount": "240000", "category_id": food}, {"name": "Nước giặt", "amount": "160000", "category_id": shop}},
			"discounts": []string{"15000"},
		}),
		says("Có thể trùng theo nhóm."),
	)
	ev2 := user.askPhoto(newID(), "", sampleJPEG(t))
	dup2 := find(t, ev2, "confirm_required")["payload"].(object)["duplicate"].(object)
	assert.Equal(t, "385000", dup2["amount"])
	assert.Len(t, dup2["transaction_ids"], 2)
}

func TestReceiptConfirmWhileTurnStillRunning(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("receipt-midturn")
	cash := user.wallet("Tiền mặt", "1000000")
	food := user.category("Ăn uống")

	confirmed := make(chan struct{})
	model.play(
		uses("receipt_create", object{
			"shop": "WinMart", "occurred_on": "2026-12-26",
			"lines": []object{{"name": "Sữa", "amount": "50000", "category_id": food}},
		}),
		func(ctx context.Context, _ llm.Request) (llm.Response, error) {
			// Pause before writing the final text until the user confirms the pending receipt.
			<-confirmed
			return llm.Response{Content: "Đã xong rồi nhé.", Tokens: 10}, nil
		},
	)

	done := make(chan []event, 1)
	go func() {
		done <- user.askPhoto(newID(), "", sampleJPEG(t))
	}()

	// Poll GET /ai/messages until the pending receipt action appears, then confirm with an edit.
	var actionID string
	for actionID == "" {
		msgs := items(user.ok("GET", "/ai/messages", nil))
		for _, m := range msgs {
			for _, c := range items(object{"items": m["cards"]}) {
				if c["type"] == "receipt" {
					actionID = c["action_id"].(string)
				}
			}
		}
	}
	user.ok("POST", "/ai/actions/"+actionID+"/confirm", object{
		"arguments": object{
			"shop": "WinMart", "kind": "expense", "occurred_on": "2026-12-26", "wallet_id": cash,
			"lines": []object{{"name": "Sữa hộp lớn", "amount": "75000", "category_id": food}},
		},
	})
	close(confirmed)
	<-done

	// After the turn finishes and saves, GET /ai/messages must still show the confirmed edited card.
	msgs := items(user.ok("GET", "/ai/messages", nil))
	var receiptCard object
	for _, m := range msgs {
		for _, c := range items(object{"items": m["cards"]}) {
			if c["type"] == "receipt" {
				receiptCard = c
			}
		}
	}
	require.NotNil(t, receiptCard)
	assert.Equal(t, "done", receiptCard["status"])
	assert.Equal(t, "75000", receiptCard["payload"].(object)["total"])
}

func TestReceiptBodyLimits(t *testing.T) {
	h, _ := startAI(t, testAI)
	user := h.signIn("receipt-limit")

	// 2 MB body on another route is rejected by the default 1 MB limit.
	bigNote := make([]byte, 2<<20)
	for i := range bigNote {
		bigNote[i] = 'a'
	}
	res := user.send("POST", "/wallets", object{"name": string(bigNote), "icon": "wallet", "color": "#0B6F67"})
	assert.Equal(t, 400, res.Status)

	// A 2 MB base64 image payload reaches /ai/messages (rejected by photo.Clean as invalid image, not MaxBytesReader).
	raw := make([]byte, 2<<20)
	resAI := user.send("POST", "/ai/messages", object{"id": newID(), "content": "", "image": base64.StdEncoding.EncodeToString(raw)})
	assert.Equal(t, 422, resAI.Status)
}
