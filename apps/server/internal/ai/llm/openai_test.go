package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const stream = `data: {"choices":[{"delta":{"content":"Đã "}}]}

data: {"choices":[{"delta":{"content":"ghi"}}]}

: comment
data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"wallet_view","arguments":""}}]}}]}
data: {"choices":[{"delta":{"tool_calls":[{"index":1,"id":"b","function":{"name":"calculate","arguments":"{\"expr"}}]}}]}
data: {"choices":[{"delta":{"tool_calls":[{"index":1,"function":{"arguments":"ession\":\"1+1\"}"}}]}}]}
data: {"choices":[],"usage":{"total_tokens":42}}
data: [DONE]
`

func TestCompleteJoinsStream(t *testing.T) {
	attempts := 0
	var sent map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		assert.Equal(t, "Bearer key", r.Header.Get("Authorization"))
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&sent))
		_, _ = io.WriteString(w, stream)
	}))
	defer server.Close()
	client := NewOpenAI(server.URL, "key", "model", "low")
	client.backoff = time.Microsecond
	var shown strings.Builder
	response, err := client.Complete(context.Background(), Request{
		Messages: []Message{{Role: User, Content: "hi"}, {Role: Assistant, ToolCalls: []ToolCall{{ID: "x", Name: "n", Arguments: json.RawMessage(`{}`)}}}, {Role: ToolRole, ToolCallID: "x", Content: "1"}},
		Tools:    []Tool{{Name: "calculate", Schema: map[string]any{"type": "object"}}},
	}, func(text string) { shown.WriteString(text) })
	require.NoError(t, err)
	assert.Equal(t, 2, attempts)
	assert.Equal(t, "Đã ghi", shown.String())
	assert.Equal(t, "Đã ghi", response.Content)
	assert.Equal(t, 42, response.Tokens)
	require.Len(t, response.ToolCalls, 2)
	assert.JSONEq(t, `{}`, string(response.ToolCalls[0].Arguments))
	assert.JSONEq(t, `{"expression":"1+1"}`, string(response.ToolCalls[1].Arguments))
	assert.Equal(t, "low", sent["reasoning_effort"])
	assert.Len(t, sent["messages"], 3)
}

func TestCompleteRejectsBrokenAnswers(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"ended early": func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "data: {\"choices\":[]}\n") },
		"stream error": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "data: {\"error\":{\"message\":\"no\"}}\n")
		},
		"bad key": func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusUnauthorized) },
	} {
		server := httptest.NewServer(handler)
		_, err := NewOpenAI(server.URL, "key", "model", "").Complete(context.Background(), Request{}, func(string) {})
		assert.Error(t, err, name)
		server.Close()
	}
}
