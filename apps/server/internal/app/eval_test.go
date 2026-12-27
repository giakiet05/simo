//go:build eval

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"simo/server/internal/ai/llm"
	"simo/server/internal/config"
)

const defaultEvalMaxTokens = 1_000_000

// evalSuite is one JSON file under testdata/eval/*.json.
type evalSuite struct {
	Cases []evalCase `json:"cases"`
}

// evalCase defines one end-to-end scenario against the live model.
type evalCase struct {
	ID         string          `json:"id"`
	MustPass   bool            `json:"must_pass"`
	Wallets    []evalWallet    `json:"wallets"`
	Memories   []string        `json:"memories"`
	PriorTx    []evalPriorTx   `json:"prior_transactions"`
	Goals      []evalGoal      `json:"goals"`
	Recurring  []evalRecurring `json:"recurring"`
	Turns      []evalTurn      `json:"turns"`
	ExpectData *evalExpectData `json:"expect_data"`
}

type evalGoal struct {
	Name           string `json:"name"`
	TargetAmount   string `json:"target_amount"`
	Saved          string `json:"saved"`
	MonthlyDeposit string `json:"monthly_deposit"`
}

type evalRecurring struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Amount   string `json:"amount"`
	MonthDay int    `json:"month_day"`
}

type evalWallet struct {
	Name    string `json:"name"`
	Balance string `json:"balance"`
	Default bool   `json:"default"`
}

type evalPriorTx struct {
	Kind      string `json:"kind"`
	Amount    string `json:"amount"`
	Note      string `json:"note"`
	Category  string `json:"category"`
	Wallet    string `json:"wallet"`
	DaysAgo   int    `json:"days_ago"`
	MonthsAgo int    `json:"months_ago"`
}

type evalTurn struct {
	User           string              `json:"user"`
	RequireTools   []string            `json:"require_tools"`
	ForbidTools    []string            `json:"forbid_tools"`
	ForbidAnyTool  bool                `json:"forbid_any_tool"`
	RequireArgs    map[string][]string `json:"require_args"`
	ForbidArgs     map[string][]string `json:"forbid_args"`
	ExpectConfirm  bool                `json:"expect_confirm"`
	ExpectMemoryID bool                `json:"expect_memory_id"`
}

type evalExpectData struct {
	MemoryCount       *int   `json:"memory_count"`
	LatestTxWallet    string `json:"latest_tx_wallet"`
	LatestTxCategory  string `json:"latest_tx_category"`
	TransactionCount  *int   `json:"transaction_count"`
	PendingConfirmMin int    `json:"pending_confirm_min"`
}

// countingClient wraps a live llm.Client and records every tool call and token count.
type countingClient struct {
	inner llm.Client

	mu       sync.Mutex
	total    int
	turnCall []llm.ToolCall
}

// Complete implements llm.Client.
func (c *countingClient) Complete(ctx context.Context, request llm.Request, onText func(string)) (llm.Response, error) {
	resp, err := c.inner.Complete(ctx, request, onText)
	c.mu.Lock()
	c.total += resp.Tokens
	c.turnCall = append(c.turnCall, resp.ToolCalls...)
	c.mu.Unlock()
	return resp, err
}

func (c *countingClient) resetTurn() []llm.ToolCall {
	c.mu.Lock()
	defer c.mu.Unlock()
	calls := append([]llm.ToolCall{}, c.turnCall...)
	c.turnCall = nil
	return calls
}

func (c *countingClient) tokens() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.total
}

// TestEval runs every JSON suite in testdata/eval/*.json against the live model.
func TestEval(t *testing.T) {
	apiKey := strings.TrimSpace(os.Getenv("AI_API_KEY"))
	modelName := strings.TrimSpace(os.Getenv("AI_MODEL"))
	if apiKey == "" || modelName == "" {
		t.Skip("AI_API_KEY and AI_MODEL must be set to run evals")
	}
	baseURL := strings.TrimSpace(os.Getenv("AI_BASE_URL"))
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	reasoning := strings.TrimSpace(os.Getenv("AI_REASONING_EFFORT"))
	maxTokens := defaultEvalMaxTokens
	if raw := strings.TrimSpace(os.Getenv("EVAL_MAX_TOKENS")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		require.NoError(t, err)
		maxTokens = parsed
	}

	files, err := filepath.Glob(filepath.Join("testdata", "eval", "*.json"))
	require.NoError(t, err)
	sort.Strings(files)
	require.NotEmpty(t, files, "no eval files found under testdata/eval")

	var cases []evalCase
	for _, file := range files {
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		var suite evalSuite
		require.NoError(t, json.Unmarshal(raw, &suite), file)
		cases = append(cases, suite.Cases...)
	}

	live := &countingClient{inner: llm.NewOpenAI(baseURL, apiKey, modelName, reasoning)}
	cfg := config.AI{
		Enabled: true, BaseURL: baseURL, APIKey: apiKey, Model: modelName, ReasoningEffort: reasoning,
		MaxConcurrent: 4, TurnTimeout: 60 * time.Second, MessagesPerMin: 120, DailyTokens: maxTokens,
	}
	h := startWith(t, cfg, live)

	passed := 0
	var failures []string
	t.Logf("%-28s %-8s %s", "CASE", "STATUS", "TOKENS / NOTE")
	for idx, tc := range cases {
		if live.tokens() >= maxTokens {
			t.Fatalf("stopped early: reached token ceiling (%d / %d)", live.tokens(), maxTokens)
		}
		beforeTokens := live.tokens()
		reason := runEvalCase(t, h, live, fmt.Sprintf("eval-%d-%s", idx, tc.ID), tc)
		used := live.tokens() - beforeTokens
		if reason == "" {
			passed++
			t.Logf("%-28s %-8s %d tokens", tc.ID, "PASS", used)
			continue
		}
		t.Logf("%-28s %-8s %d tokens (%s)", tc.ID, "FAIL", used, reason)
		failures = append(failures, fmt.Sprintf("%s: %s", tc.ID, reason))
		if tc.MustPass {
			t.Errorf("must-pass case %s failed: %s", tc.ID, reason)
		}
	}
	t.Logf("Summary: %d/%d passed, total tokens=%d (ceiling=%d)", passed, len(cases), live.tokens(), maxTokens)
	if len(failures) > 0 && passed < len(cases)-1 {
		t.Errorf("eval pass rate below threshold (%d/%d): %s", passed, len(cases), strings.Join(failures, "; "))
	}
}

func runEvalCase(t *testing.T, h harness, live *countingClient, accountName string, tc evalCase) string {
	t.Helper()
	user := h.signIn(accountName)
	walletIDs := map[string]string{}
	for _, w := range tc.Wallets {
		id := user.wallet(w.Name, w.Balance)
		walletIDs[w.Name] = id
		if w.Default {
			user.ok("PATCH", "/wallets/"+id, object{"is_default": true})
		}
	}
	if len(tc.Wallets) == 0 {
		walletIDs["Tiền mặt"] = user.wallet("Tiền mặt", "5000000")
	}
	var seededMemoryIDs []string
	for _, mem := range tc.Memories {
		created := user.ok("POST", "/ai/memories", object{"content": mem})
		seededMemoryIDs = append(seededMemoryIDs, created["id"].(string))
	}
	for _, tx := range tc.PriorTx {
		body := object{"kind": tx.Kind, "amount": tx.Amount, "note": tx.Note}
		if tx.Category != "" {
			body["category_id"] = user.category(tx.Category)
		}
		if tx.Wallet != "" {
			body["wallet_id"] = walletIDs[tx.Wallet]
		}
		if tx.MonthsAgo > 0 {
			now := time.Now().UTC()
			body["occurred_on"] = time.Date(now.Year(), now.Month()-time.Month(tx.MonthsAgo), 10, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		} else if tx.DaysAgo > 0 {
			body["occurred_on"] = time.Now().UTC().AddDate(0, 0, -tx.DaysAgo).Format("2006-01-02")
		}
		user.ok("POST", "/transactions", body)
	}
	for _, g := range tc.Goals {
		created := user.ok("POST", "/goals", object{
			"name": g.Name, "icon": "phone", "color": "#0B6F67", "target_amount": g.TargetAmount,
		})
		goalID := created["id"].(string)
		if g.Saved != "" {
			user.ok("POST", "/goals/"+goalID+"/entries", object{
				"direction": "deposit", "amount": g.Saved,
				"occurred_on": time.Now().UTC().AddDate(0, -4, 0).Format("2006-01-02"),
			})
		}
		if g.MonthlyDeposit != "" {
			for i := 1; i <= 3; i++ {
				user.ok("POST", "/goals/"+goalID+"/entries", object{
					"direction": "deposit", "amount": g.MonthlyDeposit,
					"occurred_on": time.Now().UTC().AddDate(0, 0, -i*25).Format("2006-01-02"),
				})
			}
		}
	}
	for _, r := range tc.Recurring {
		user.ok("POST", "/recurring-rules", object{
			"kind": r.Kind, "name": r.Name, "amount": r.Amount, "frequency": "month", "month_day": r.MonthDay,
		})
	}

	pendingConfirms := 0
	for turnIdx, turn := range tc.Turns {
		live.resetTurn()
		events := user.ask(newID(), turn.User)
		calls := live.resetTurn()

		called := map[string]bool{}
		argsByTool := map[string][]map[string]any{}
		var memorySaveIDs []string
		for _, call := range calls {
			called[call.Name] = true
			var parsed map[string]any
			if json.Unmarshal(call.Arguments, &parsed) == nil {
				argsByTool[call.Name] = append(argsByTool[call.Name], parsed)
			}
			if call.Name == "memory_save" {
				var args struct {
					ID string `json:"id"`
				}
				_ = json.Unmarshal(call.Arguments, &args)
				if args.ID != "" {
					memorySaveIDs = append(memorySaveIDs, args.ID)
				}
			}
		}
		if turn.ForbidAnyTool && len(calls) > 0 {
			return fmt.Sprintf("turn %d called tool %s when none should be called", turnIdx+1, calls[0].Name)
		}
		for _, reqTool := range turn.RequireTools {
			if !called[reqTool] {
				return fmt.Sprintf("turn %d did not call required tool %s", turnIdx+1, reqTool)
			}
		}
		for _, badTool := range turn.ForbidTools {
			if called[badTool] {
				return fmt.Sprintf("turn %d called forbidden tool %s", turnIdx+1, badTool)
			}
		}
		for toolName, reqKeys := range turn.RequireArgs {
			matched := false
			for _, argMap := range argsByTool[toolName] {
				allFound := true
				for _, k := range reqKeys {
					if v, ok := argMap[k]; !ok || v == nil {
						allFound = false
						break
					}
				}
				if allFound {
					matched = true
					break
				}
			}
			if !matched {
				return fmt.Sprintf("turn %d tool %s missing required args %v", turnIdx+1, toolName, reqKeys)
			}
		}
		for toolName, badKeys := range turn.ForbidArgs {
			for _, argMap := range argsByTool[toolName] {
				for _, k := range badKeys {
					if v, ok := argMap[k]; ok && v != nil {
						return fmt.Sprintf("turn %d tool %s passed forbidden arg %s", turnIdx+1, toolName, k)
					}
				}
			}
		}
		if turn.ExpectMemoryID {
			matched := false
			for _, id := range memorySaveIDs {
				for _, seeded := range seededMemoryIDs {
					if id == seeded {
						matched = true
					}
				}
			}
			if !matched {
				return fmt.Sprintf("turn %d did not pass existing memory id to memory_save", turnIdx+1)
			}
		}
		sawConfirm := false
		for _, ev := range events {
			if ev.Name == "confirm_required" {
				sawConfirm = true
				pendingConfirms++
			}
		}
		if turn.ExpectConfirm && !sawConfirm {
			return fmt.Sprintf("turn %d expected confirm_required event", turnIdx+1)
		}
	}

	if tc.ExpectData == nil {
		return ""
	}
	if tc.ExpectData.MemoryCount != nil {
		got := len(items(user.ok("GET", "/ai/memories", nil)))
		if got != *tc.ExpectData.MemoryCount {
			return fmt.Sprintf("expected %d memories, got %d", *tc.ExpectData.MemoryCount, got)
		}
	}
	if tc.ExpectData.TransactionCount != nil || tc.ExpectData.LatestTxWallet != "" || tc.ExpectData.LatestTxCategory != "" {
		txs := items(user.ok("GET", "/transactions", nil))
		if tc.ExpectData.TransactionCount != nil && len(txs) != *tc.ExpectData.TransactionCount {
			return fmt.Sprintf("expected %d transactions, got %d", *tc.ExpectData.TransactionCount, len(txs))
		}
		if tc.ExpectData.LatestTxWallet != "" {
			if len(txs) == 0 || txs[0]["wallet_name"] != tc.ExpectData.LatestTxWallet {
				return fmt.Sprintf("expected latest tx wallet %q, got %v", tc.ExpectData.LatestTxWallet, txs)
			}
		}
		if tc.ExpectData.LatestTxCategory != "" {
			if len(txs) == 0 || txs[0]["category_name"] != tc.ExpectData.LatestTxCategory {
				return fmt.Sprintf("expected latest tx category %q, got %v", tc.ExpectData.LatestTxCategory, txs)
			}
		}
	}
	if tc.ExpectData.PendingConfirmMin > 0 && pendingConfirms < tc.ExpectData.PendingConfirmMin {
		return fmt.Sprintf("expected at least %d pending confirmations, got %d", tc.ExpectData.PendingConfirmMin, pendingConfirms)
	}
	return ""
}
