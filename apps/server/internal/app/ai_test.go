package app

import (
	"context"
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"simo/server/internal/ai/llm"
	"simo/server/internal/config"
)

// step scripts one model answer from the request it receives.
type step func(ctx context.Context, request llm.Request) (llm.Response, error)

// script is a model that plays steps in order and repeats the last one.
type script struct {
	mu       sync.Mutex
	steps    []step
	requests []llm.Request
}

// Complete implements llm.Client.
func (s *script) Complete(ctx context.Context, request llm.Request, onText func(string)) (llm.Response, error) {
	s.mu.Lock()
	current := s.steps[0]
	if len(s.steps) > 1 {
		s.steps = s.steps[1:]
	}
	s.requests = append(s.requests, request)
	s.mu.Unlock()
	response, err := current(ctx, request)
	if response.Content != "" {
		onText(response.Content)
	}
	return response, err
}

func (s *script) play(steps ...step) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.steps, s.requests = steps, nil
}

func (s *script) seen() []llm.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]llm.Request{}, s.requests...)
}

func says(text string) step {
	return func(context.Context, llm.Request) (llm.Response, error) {
		return llm.Response{Content: text, Tokens: 10}, nil
	}
}

func fails(message string) step {
	return func(context.Context, llm.Request) (llm.Response, error) { return llm.Response{}, errors.New(message) }
}

// uses calls tools given as name, arguments, name, arguments...
func uses(calls ...any) step {
	return func(context.Context, llm.Request) (llm.Response, error) {
		response := llm.Response{Tokens: 10}
		for index := 0; index < len(calls); index += 2 {
			arguments, err := json.Marshal(calls[index+1])
			if err != nil {
				return response, err
			}
			response.ToolCalls = append(response.ToolCalls, llm.ToolCall{ID: "c" + strconv.Itoa(index), Name: calls[index].(string), Arguments: arguments})
		}
		return response, nil
	}
}

var testAI = config.AI{Enabled: true, MaxConcurrent: 8, TurnTimeout: 20 * time.Second, MessagesPerMin: 100, DailyTokens: 1_000_000}

func startAI(t *testing.T, cfg config.AI) (harness, *script) {
	t.Helper()
	model := &script{}
	return startWith(t, cfg, model), model
}

type event struct {
	Name string
	Data object
}

// ask sends a message and returns the decoded event stream.
func (c client) ask(id, content string) []event {
	c.t.Helper()
	result := c.send("POST", "/ai/messages", object{"id": id, "content": content})
	require.Equalf(c.t, 200, result.Status, "%s", result.Raw)
	return parseEvents(c.t, string(result.Raw))
}

func parseEvents(t *testing.T, raw string) []event {
	t.Helper()
	var events []event
	for block := range strings.SplitSeq(strings.TrimSpace(raw), "\n\n") {
		name, data, _ := strings.Cut(block, "\ndata: ")
		item := event{Name: strings.TrimPrefix(name, "event: ")}
		require.NoError(t, json.Unmarshal([]byte(data), &item.Data), block)
		events = append(events, item)
	}
	return events
}

func eventNames(events []event) string {
	list := make([]string, len(events))
	for index, item := range events {
		list[index] = item.Name
	}
	return strings.Join(list, " ")
}

func find(t *testing.T, events []event, name string) object {
	t.Helper()
	for _, item := range events {
		if item.Name == name {
			return item.Data
		}
	}
	t.Fatalf("no %s event in %s", name, eventNames(events))
	return nil
}

func (c client) count(path string) int { return len(items(c.ok("GET", path, nil))) }

func newID() string { return uuid.NewString() }

func TestAssistantRecordsAndUndoes(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("ai")
	momo := user.wallet("MoMo", "100000")
	food := user.category("Ăn uống")
	model.play(uses("transaction_create", object{"items": []object{
		{"kind": "expense", "amount": "45000", "note": "Cơm gà", "wallet_id": momo, "category_id": food},
		{"kind": "expense", "amount": "20000", "note": "Gửi xe", "wallet_id": momo},
	}}), says("Đã ghi hai khoản."))
	id := newID()
	events := user.ask(id, "Cơm gà 45k, gửi xe 20k momo")
	assert.Equal(t, "started tool_started card text_delta done", eventNames(events))
	card := find(t, events, "card")
	assert.Equal(t, "transactions_saved", card["type"])
	assert.Equal(t, "65000", card["payload"].(object)["total"])
	assert.Equal(t, "35000", user.balance(momo))

	// The model saw the reference data, the question last and the result of its call.
	requests := model.seen()
	require.Len(t, requests, 2)
	assert.Contains(t, requests[0].Messages[1].Content, momo)
	assert.Equal(t, "Cơm gà 45k, gửi xe 20k momo", requests[0].Messages[len(requests[0].Messages)-1].Content)
	last := requests[1].Messages[len(requests[1].Messages)-1]
	assert.Equal(t, llm.ToolRole, last.Role)
	assert.Contains(t, last.Content, `"undo_id"`)
	assert.NotContains(t, last.Content, `"color"`)

	// Sending the same message again replays the answer and records nothing.
	assert.Equal(t, "started card text_delta done", eventNames(user.ask(id, "Cơm gà 45k, gửi xe 20k momo")))
	assert.Len(t, model.seen(), 2)
	assert.Equal(t, 2, user.count("/transactions"))
	user.fails("ID_CONFLICT", "POST", "/ai/messages", object{"id": id, "content": "khác"})

	user.undo(card["undo_id"].(string))
	assert.Equal(t, "100000", user.balance(momo))
	history := items(user.ok("GET", "/ai/messages", nil))
	require.Len(t, history, 2)
	assert.Equal(t, "assistant", history[0]["role"])
	stored := history[0]["cards"].([]any)[0].(object)
	assert.Equal(t, "undone", stored["status"])
	assert.Nil(t, stored["undo_id"])
	assert.Len(t, items(user.ok("GET", "/ai/messages?q=com+ga", nil)), 1)

	// The next turn is told what happened to the earlier change.
	model.play(says("Rồi."))
	user.ask(newID(), "xong chưa")
	var context strings.Builder
	for _, message := range model.seen()[0].Messages {
		context.WriteString(message.Content)
	}
	assert.Contains(t, context.String(), "[now: undone]")

	// Deleting the chat leaves nothing to remember, but keeps the recorded money.
	user.ok("DELETE", "/ai/messages", nil)
	assert.Equal(t, 0, user.count("/ai/messages"))
	user.ask(newID(), "chào")
	assert.Len(t, model.seen()[1].Messages, 4)
}

func TestAssistantDeletesTheChat(t *testing.T) {
	limited := testAI
	limited.DailyTokens = 30
	h, model := startAI(t, limited)
	user, stranger := h.signIn("clear"), h.signIn("kept")
	user.wallet("Tiền mặt", "0")
	model.play(says("Chào."))
	stranger.ask(newID(), "chào")
	model.play(uses("transaction_create", object{"items": []object{{"amount": "5000"}}}), says("Đã ghi."))
	card := find(t, user.ask(newID(), "5k"), "card")

	user.ok("DELETE", "/ai/messages", nil)
	assert.Equal(t, 0, user.count("/ai/messages"))
	assert.Equal(t, 2, stranger.count("/ai/messages"))
	assert.Equal(t, 1, user.count("/transactions"))
	user.undo(card["undo_id"].(string))
	assert.Equal(t, 0, user.count("/transactions"))

	// 20 of 30 tokens were used before. Deleting again and again must not forget them.
	user.ok("DELETE", "/ai/messages", nil)
	model.play(says("Chào."))
	user.ask(newID(), "chào")
	user.ok("DELETE", "/ai/messages", nil)
	assert.Equal(t, 429, user.send("POST", "/ai/messages", object{"id": newID(), "content": "nữa"}).Status)
}

func TestAssistantTellsWhereItsMemoryStarts(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("memory")
	from := func() any { return user.ok("GET", "/ai/messages", nil)["remembered_from"] }
	assert.Nil(t, from())
	model.play(says("ok"))
	var questions []string
	for range 10 {
		questions = append(questions, newID())
		user.ask(questions[len(questions)-1], "hỏi "+strconv.Itoa(len(questions)))
	}
	assert.Nil(t, from(), "everything is remembered")
	user.ask(newID(), "hỏi 11")
	assert.Equal(t, questions[1], from())

	// The next question really is sent with that one, and with nothing older.
	model.play(says("ok"))
	user.ask(newID(), "hỏi 12")
	sent := model.seen()[0].Messages
	assert.Equal(t, "hỏi 2", sent[2].Content)
	assert.Equal(t, questions[2], from())
}

// TestAssistantRequestsShareTheirBeginning protects the discount for cached tokens: one
// changing word at the start would make every question pay the full price again.
func TestAssistantRequestsShareTheirBeginning(t *testing.T) {
	h, model := startAI(t, testAI)
	ask := func(user client) llm.Request {
		model.play(says("ok"))
		user.ask(newID(), "hỏi")
		return model.seen()[0]
	}
	first, second := h.signIn("first"), h.signIn("second")
	first.wallet("Tiền mặt", "0")
	before := ask(first)
	first.spend("10000", "x", nil)
	after, other := ask(first), ask(second)

	assert.Equal(t, before.Messages[:2], after.Messages[:2])
	assert.True(t, before.Messages[0].Reusable && before.Messages[1].Reusable)
	assert.Equal(t, before.Messages[0], other.Messages[0])
	assert.Equal(t, before.Tools, other.Tools)
	for _, message := range before.Messages[:2] {
		assert.NotContains(t, message.Content, "Now:")
	}
	assert.Contains(t, after.Messages[len(after.Messages)-2].Content, "Now:")
}

func TestAssistantAsksBeforeDeleting(t *testing.T) {
	h, model := startAI(t, testAI)
	user, stranger := h.signIn("owner"), h.signIn("stranger")
	user.wallet("Tiền mặt", "0")
	id := user.spend("25000", "Cà phê", nil)
	propose := func() string {
		model.play(uses("transaction_delete", object{"ids": []string{id}}), says("Bạn xác nhận nhé."))
		card := find(t, user.ask(newID(), "xóa cà phê"), "confirm_required")
		assert.Equal(t, "pending", card["status"])
		assert.Equal(t, "transaction_delete", card["payload"].(object)["operation"])
		return card["action_id"].(string)
	}
	first := propose()
	assert.Equal(t, 1, user.count("/transactions"))
	stranger.fails("NOT_FOUND", "POST", "/ai/actions/"+first+"/confirm", nil)
	assert.Equal(t, "cancelled", user.ok("POST", "/ai/actions/"+first+"/cancel", nil)["status"])
	user.fails("ACTION_NOT_PENDING", "POST", "/ai/actions/"+first+"/confirm", nil)
	assert.Equal(t, 1, user.count("/transactions"))

	second := propose()
	_, undoID := user.changed("POST", "/ai/actions/"+second+"/confirm", nil)
	assert.Equal(t, 0, user.count("/transactions"))
	user.fails("ACTION_NOT_PENDING", "POST", "/ai/actions/"+second+"/confirm", nil)
	user.undo(undoID)
	assert.Equal(t, 1, user.count("/transactions"))

	// A record that is gone by the time the user agrees is refused.
	third := propose()
	user.ok("DELETE", "/transactions/"+id, nil)
	user.fails("NOT_FOUND", "POST", "/ai/actions/"+third+"/confirm", nil)
	user.fails("ACTION_NOT_PENDING", "POST", "/ai/actions/"+third+"/confirm", nil)
}

func TestAssistantAsksBeforeManyChanges(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("bulk")
	user.wallet("Tiền mặt", "0")
	food := user.category("Ăn uống")
	var ids []string
	for range 6 {
		ids = append(ids, user.spend("10000", "x", nil))
	}
	change := func(ids ...string) object { return object{"ids": ids, "category_id": food} }
	model.play(uses("transaction_update", change(ids...)), says("Chờ bạn."))
	card := find(t, user.ask(newID(), "đổi hết"), "confirm_required")
	assert.Equal(t, "Ăn uống", card["payload"].(object)["preview"].(object)["set"].(object)["category"])
	assert.Equal(t, 0, user.count("/transactions?category_id="+food))
	user.ok("POST", "/ai/actions/"+card["action_id"].(string)+"/confirm", nil)
	assert.Equal(t, 6, user.count("/transactions?category_id="+food))

	// Splitting the change into small calls does not avoid the question.
	model.play(uses("transaction_update", object{"ids": ids[:4], "category_id": nil}, "transaction_update", object{"ids": ids[4:], "category_id": nil}), says("Xong một phần."))
	events := user.ask(newID(), "bỏ danh mục")
	assert.Equal(t, "started tool_started card tool_started confirm_required text_delta done", eventNames(events))
}

func TestAssistantChangesTransfersWithOtherTransactions(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("mixed")
	cash, bank := user.wallet("Tiền mặt", "0"), user.wallet("Ngân hàng", "500000")
	food := user.category("Ăn uống")
	spent := user.spend("10000", "x", nil)
	transfer := user.ok("POST", "/transfers", object{"from_wallet_id": bank, "to_wallet_id": cash, "amount": "100000"})["id"].(string)
	both := []string{spent, transfer}

	model.play(uses("transaction_update", object{"ids": both, "occurred_on": "2026-01-02"}), says("Xong."))
	card := find(t, user.ask(newID(), "đổi ngày cả hai"), "card")
	assert.Equal(t, "transactions_saved", card["type"])
	assert.Equal(t, 2, user.count("/transactions?from=2026-01-02&to=2026-01-02"))

	// A transfer has no category, so nothing changes.
	model.play(uses("transaction_update", object{"ids": both, "category_id": food}), says("Không được."))
	assert.NotContains(t, eventNames(user.ask(newID(), "đổi danh mục cả hai")), "card")
	assert.Equal(t, 0, user.count("/transactions?category_id="+food))

	// Other fields of one transfer belong to transfer_update.
	model.play(uses("transaction_update", object{"ids": []string{transfer}, "amount": "5"}), says("Không được."))
	assert.NotContains(t, eventNames(user.ask(newID(), "sửa số tiền")), "card")

	model.play(uses("transaction_delete", object{"ids": both}), says("Chờ bạn."))
	card = find(t, user.ask(newID(), "xóa cả hai"), "confirm_required")
	rows := items(card["payload"].(object)["preview"].(object))
	assert.Equal(t, "transfer", rows[1]["kind"])
	assert.Equal(t, "Tiền mặt", rows[1]["to_wallet_name"])
	user.ok("POST", "/ai/actions/"+card["action_id"].(string)+"/confirm", nil)
	assert.Equal(t, 0, user.count("/transactions"))
}

func TestAssistantNamesUncategorizedInTheAppLanguage(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("unnamed")
	user.wallet("Tiền mặt", "0")
	user.spend("10000", "x", nil)
	for language, want := range map[string]string{"vi": "Chưa phân loại", "en": "Uncategorized"} {
		user.ok("PATCH", "/me", object{"language": language})
		model.play(uses("stats_query", object{"show": true, "from": "2020-01-01", "to": "2030-01-01", "kind": "expense", "group_by": "category"}), says("ok"))
		result := find(t, user.ask(newID(), "tiêu vào đâu"), "card")["payload"].(object)["result"].(object)
		assert.Equal(t, want, items(object{"items": result["groups"]})[0]["key"])
	}
}

func TestAssistantAdjustmentUsesTheShownBalance(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("adjust")
	bank := user.wallet("VietinBank", "500000")
	adjust := uses("wallet_adjust", object{"wallet_id": bank, "actual_balance": "450000"})
	model.play(adjust, says("Chờ bạn."))
	card := find(t, user.ask(newID(), "ví còn 450k"), "confirm_required")
	assert.Equal(t, "-50000", card["payload"].(object)["preview"].(object)["delta"])
	user.spend("10000", "", object{"wallet_id": bank})
	result := user.send("POST", "/ai/actions/"+card["action_id"].(string)+"/confirm", nil)
	assert.GreaterOrEqual(t, result.Status, 400)
	assert.Equal(t, "490000", user.balance(bank))
	model.play(adjust, says("Chờ bạn."))
	card = find(t, user.ask(newID(), "ví còn 450k"), "confirm_required")
	user.ok("POST", "/ai/actions/"+card["action_id"].(string)+"/confirm", nil)
	assert.Equal(t, "450000", user.balance(bank))
}

func TestAssistantHandlesBadToolCalls(t *testing.T) {
	h, model := startAI(t, testAI)
	user, stranger := h.signIn("bad"), h.signIn("other")
	user.wallet("Tiền mặt", "0")
	stranger.wallet("Tiền mặt", "0")
	secret := stranger.spend("99000", "Bí mật", nil)
	good := object{"items": []object{{"kind": "expense", "amount": "5000"}}}
	model.play(
		uses("nope", object{}, "transaction_view", object{"show": true, "user_id": newID()}, "transaction_create", object{"items": []object{{"kind": "expense"}}}),
		uses("transaction_update", object{"ids": []string{secret}, "note": "x"}, "transaction_create", good),
		uses("transaction_create", good), // a repeated call must not record twice
		says("Đã ghi."),
	)
	events := user.ask(newID(), "thử")
	assert.Equal(t, "done", events[len(events)-1].Name)
	requests := model.seen()
	results := requests[len(requests)-1].Messages
	var tools []string
	for _, message := range results {
		if message.Role == llm.ToolRole {
			tools = append(tools, message.Content)
		}
	}
	require.Len(t, tools, 6)
	assert.Contains(t, tools[0], "no tool with this name")
	assert.Contains(t, tools[1], "unknown argument user_id")
	assert.Contains(t, tools[2], "missing argument items.amount")
	assert.Contains(t, tools[3], "NOT_FOUND")
	assert.Equal(t, tools[4], tools[5])
	assert.Equal(t, 1, user.count("/transactions"))
	assert.Equal(t, "Bí mật", items(stranger.ok("GET", "/transactions", nil))[0]["note"])
}

func TestAssistantStopsAtTheRoundLimit(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("loop")
	model.play(func(ctx context.Context, request llm.Request) (llm.Response, error) {
		if request.AnswerOnly {
			return says("Chưa xong hết.")(ctx, request)
		}
		return uses("wallet_view", object{"show": false})(ctx, request)
	})
	events := user.ask(newID(), "lặp")
	assert.Equal(t, "done", events[len(events)-1].Name)
	requests := model.seen()
	require.Len(t, requests, 8)
	assert.Equal(t, requests[0].Tools, requests[7].Tools)
}

func TestAssistantFailureKeepsFinishedWork(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("fail")
	user.wallet("Tiền mặt", "0")
	model.play(uses("transaction_create", object{"items": []object{{"kind": "expense", "amount": "5000"}}}), fails("down"))
	events := user.ask(newID(), "nước 5k")
	assert.Equal(t, "AI_UNAVAILABLE", find(t, events, "error")["code"])
	assert.Equal(t, 1, user.count("/transactions"))
	reply := items(user.ok("GET", "/ai/messages", nil))[0]
	assert.Equal(t, "failed", reply["status"])
	assert.Len(t, reply["cards"], 1)
}

func TestAssistantTurnOutlivesTheConnection(t *testing.T) {
	h, model := startAI(t, testAI)
	user := h.signIn("offline")
	entered, release := make(chan struct{}, 1), make(chan struct{})
	model.play(func(ctx context.Context, request llm.Request) (llm.Response, error) {
		entered <- struct{}{}
		select {
		case <-release:
			return says("Xong.")(ctx, request)
		case <-ctx.Done():
			return llm.Response{}, ctx.Err()
		}
	})
	send := func() (string, context.CancelFunc, chan struct{}) {
		id := newID()
		ctx, cancel := context.WithCancel(context.Background())
		finished := make(chan struct{})
		request := user.request("POST", "/ai/messages", object{"id": id, "content": "hỏi"}).WithContext(ctx)
		go func() { defer close(finished); user.serve(request) }()
		<-entered
		return id, cancel, finished
	}
	id, disconnect, finished := send()
	user.fails("AI_BUSY", "POST", "/ai/messages", object{"id": newID(), "content": "câu khác"})
	user.fails("AI_BUSY", "DELETE", "/ai/messages", nil)
	disconnect()
	<-finished
	close(release)
	events := user.ask(id, "hỏi")
	assert.Equal(t, "Xong.", find(t, events, "text_delta")["text"])
	assert.Equal(t, "done", find(t, events, "done")["status"])

	release = make(chan struct{})
	id, _, finished = send()
	reply := items(user.ok("GET", "/ai/messages", nil))[0]
	assert.Equal(t, "running", reply["status"])
	user.ok("POST", "/ai/messages/"+reply["id"].(string)+"/stop", nil)
	<-finished
	assert.Equal(t, "cancelled", find(t, user.ask(id, "hỏi"), "done")["status"])
}

func TestAssistantLimits(t *testing.T) {
	cfg := testAI
	cfg.DailyTokens = 10
	h, model := startAI(t, cfg)
	user, other := h.signIn("heavy"), h.signIn("light")
	model.play(says("Chào."))
	user.ask(newID(), "chào")
	user.fails("RATE_LIMITED", "POST", "/ai/messages", object{"id": newID(), "content": "nữa"})
	other.ask(newID(), "chào")
	other.fails("VALIDATION_FAILED content OUT_OF_RANGE", "POST", "/ai/messages", object{"id": newID(), "content": " "})
}

func TestAssistantTellsWhatIsLeftToday(t *testing.T) {
	cfg := testAI
	cfg.DailyTokens = 25
	h, model := startAI(t, cfg)
	user := h.signIn("allowance")
	left := func() any { return user.ok("GET", "/ai/messages", nil)["allowance"].(object)["left_percent"] }
	assert.EqualValues(t, 100, left())
	assert.NotContains(t, user.ok("GET", "/ai/messages?q=ch", nil), "allowance")

	model.play(says("Chào."))
	user.ask(newID(), "chào")
	assert.EqualValues(t, 60, left())
	model.play(says("Chào."))
	user.ask(newID(), "chào")
	// Deleting the chat gives nothing back.
	user.ok("DELETE", "/ai/messages", nil)
	assert.EqualValues(t, 20, left())
	model.play(says("Chào."))
	user.ask(newID(), "chào")
	assert.EqualValues(t, 0, left())
	user.fails("RATE_LIMITED", "POST", "/ai/messages", object{"id": newID(), "content": "nữa"})

	// The allowance is full again at midnight on the user's clock.
	resets, err := time.Parse(time.RFC3339, user.ok("GET", "/ai/messages", nil)["allowance"].(object)["resets_at"].(string))
	require.NoError(t, err)
	zone, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	require.NoError(t, err)
	tomorrow := time.Now().In(zone).AddDate(0, 0, 1)
	assert.Equal(t, tomorrow.Format(time.DateOnly)+" 00:00:00", resets.In(zone).Format(time.DateTime))
	h.exec(`UPDATE ai_messages SET created_at = created_at - interval '1 day'`)
	h.exec(`UPDATE ai_deleted_usage SET deleted_at = deleted_at - interval '1 day'`)
	assert.EqualValues(t, 100, left())
}

func TestServerWorksWithoutAssistant(t *testing.T) {
	h := start(t)
	user := h.signIn("plain")
	user.wallet("Tiền mặt", "0")
	user.fails("AI_UNAVAILABLE", "GET", "/ai/messages", nil)
	user.fails("AI_UNAVAILABLE", "POST", "/ai/messages", object{"id": newID(), "content": "chào"})
	user.spend("10000", "vẫn chạy", nil)
	user.ok("GET", "/overview", nil)
}

// TestNothingDependsOnAI keeps the assistant removable: only the composition root may
// import it.
func TestNothingDependsOnAI(t *testing.T) {
	const module = "simo/server/internal/"
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		owner := strings.Split(filepath.ToSlash(path), "/")[1]
		if owner == "ai" || owner == "app" || strings.HasSuffix(owner, ".go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			name := strings.Trim(spec.Path.Value, `"`)
			assert.Falsef(t, name == module+"ai" || strings.HasPrefix(name, module+"ai/"), "%s imports %s", path, name)
		}
		return nil
	})
	require.NoError(t, err)
}
