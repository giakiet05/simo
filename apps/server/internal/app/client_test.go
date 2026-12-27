package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"simo/server/internal/ai/llm"
	"simo/server/internal/config"
	"simo/server/internal/testdb"
)

const (
	webOrigin      = "http://localhost:5173"
	clientIPHeader = "CF-Connecting-IP"
)

// harness is a running server with its database.
type harness struct {
	t    *testing.T
	app  *App
	pool *pgxpool.Pool
}

// client sends requests as one signed-in user.
type client struct {
	harness
	token string
}

// reply is a decoded response.
type reply struct {
	Status int
	Body   struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Meta    struct {
			UndoID     string  `json:"undo_id"`
			NextCursor *string `json:"next_cursor"`
		} `json:"meta"`
		Error struct {
			Code    string `json:"code"`
			Details []struct{ Field, Code string }
		} `json:"error"`
	}
	Raw    []byte
	Header http.Header
}

// start runs the server with the assistant off.
func start(t *testing.T) harness { return startWith(t, config.AI{}, nil) }

// startWith runs the server with an assistant driven by model.
func startWith(t *testing.T, assistant config.AI, model llm.Client) harness {
	t.Helper()
	gin.SetMode(gin.TestMode)
	pool := testdb.Open(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	slog.SetDefault(logger)
	cfg := config.Config{DevLogin: true, WebOrigins: []string{webOrigin}, GoogleClientIDs: []string{"test"}, ClientIPHeader: clientIPHeader, AI: assistant}
	server, err := NewWithModel(cfg, pool, logger, model)
	require.NoError(t, err)
	return harness{t: t, app: server, pool: pool}
}

// signIn creates or opens the account of a development user.
func (h harness) signIn(name string) client {
	h.t.Helper()
	anonymous := client{harness: h}
	data := anonymous.ok("POST", "/auth/google", object{"id_token": "dev:" + name + "@example.test", "platform": "mobile"})
	return client{harness: h, token: data["token"].(string)}
}

func (h harness) exec(sql string, args ...any) {
	h.t.Helper()
	_, err := h.pool.Exec(context.Background(), sql, args...)
	require.NoError(h.t, err)
}

type object = map[string]any

func (c client) send(method, path string, body any) reply {
	c.t.Helper()
	return c.serve(c.request(method, path, body))
}

// request builds a request signed in as the user.
func (c client) request(method, path string, body any) *http.Request {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		require.NoError(c.t, err)
		reader = bytes.NewReader(data)
	}
	request := httptest.NewRequest(method, "/api/v1"+path, reader)
	if c.token != "" {
		request.Header.Set("Authorization", "Bearer "+c.token)
	}
	return request
}

func (h harness) serve(request *http.Request) reply {
	h.t.Helper()
	recorder := httptest.NewRecorder()
	h.app.Handler.ServeHTTP(recorder, request)
	result := reply{Status: recorder.Code, Raw: recorder.Body.Bytes(), Header: recorder.Header()}
	if strings.HasPrefix(recorder.Header().Get("Content-Type"), "application/json") {
		require.NoError(h.t, json.Unmarshal(result.Raw, &result.Body))
	}
	return result
}

// ok sends a request that must succeed and returns its data.
func (c client) ok(method, path string, body any) object {
	c.t.Helper()
	data, _ := c.changed(method, path, body)
	return data
}

// changed is ok that also returns the undo id.
func (c client) changed(method, path string, body any) (object, string) {
	c.t.Helper()
	result := c.send(method, path, body)
	require.Truef(c.t, result.Status < 300, "%s %s: %d %s", method, path, result.Status, result.Raw)
	var data object
	require.NoError(c.t, json.Unmarshal(result.Body.Data, &data))
	return data, result.Body.Meta.UndoID
}

// fails sends a request that must be rejected with a code, and for validation errors
// with "CODE field DETAIL".
func (c client) fails(want, method, path string, body any) {
	c.t.Helper()
	result := c.send(method, path, body)
	got := result.Body.Error.Code
	for _, detail := range result.Body.Error.Details {
		got += " " + detail.Field + " " + detail.Code
	}
	require.Equalf(c.t, want, got, "%s %s: %s", method, path, result.Raw)
}

func (c client) undo(id string) {
	c.t.Helper()
	require.NotEmpty(c.t, id, "the change has no undo id")
	c.ok("POST", "/undo/"+id, nil)
}

// wallet creates a wallet and returns its id.
func (c client) wallet(name, balance string) string {
	c.t.Helper()
	return c.ok("POST", "/wallets", object{"name": name, "icon": "wallet", "color": "#0B6F67", "initial_balance": balance})["id"].(string)
}

// category returns the id of a default category.
func (c client) category(name string) string {
	c.t.Helper()
	for _, item := range c.ok("GET", "/categories", nil)["items"].([]any) {
		if item.(object)["name"] == name {
			return item.(object)["id"].(string)
		}
	}
	c.t.Fatalf("category %q does not exist", name)
	return ""
}

// spend records an expense and returns its id.
func (c client) spend(amount, note string, more object) string {
	c.t.Helper()
	body := object{"kind": "expense", "amount": amount, "note": note}
	for key, value := range more {
		body[key] = value
	}
	return c.ok("POST", "/transactions", body)["id"].(string)
}

func (c client) balance(walletID string) string {
	c.t.Helper()
	return c.ok("GET", "/wallets/"+walletID, nil)["balance"].(string)
}

func items(data object) []object {
	list := data["items"].([]any)
	result := make([]object, len(list))
	for index, item := range list {
		result[index] = item.(object)
	}
	return result
}

func jsonDecode(data []byte, target any) error { return json.Unmarshal(data, target) }

func names(list []object, key string) string {
	parts := make([]string, len(list))
	for index, item := range list {
		parts[index] = fmt.Sprint(item[key])
	}
	return strings.Join(parts, ", ")
}
