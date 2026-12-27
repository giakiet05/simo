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
data: {"choices":[],"usage":{"total_tokens":42,"prompt_tokens_details":{"cached_tokens":30,"cache_write_tokens":5}}}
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
	client.backoff, client.marks = time.Microsecond, true
	var shown strings.Builder
	response, err := client.Complete(context.Background(), Request{
		Messages: []Message{{Role: System, Content: "rules", Reusable: true}, {Role: User, Content: "hi"}, {Role: Assistant, ToolCalls: []ToolCall{{ID: "x", Name: "n", Arguments: json.RawMessage(`{}`)}}}, {Role: ToolRole, ToolCallID: "x", Content: "1"}},
		Tools:    []Tool{{Name: "calculate", Schema: map[string]any{"type": "object"}}}, AnswerOnly: true,
	}, func(text string) { shown.WriteString(text) })
	require.NoError(t, err)
	assert.Equal(t, 2, attempts)
	assert.Equal(t, "Đã ghi", shown.String())
	assert.Equal(t, "Đã ghi", response.Content)
	assert.Equal(t, []int{42, 30, 5}, []int{response.Tokens, response.Cached, response.Stored})
	require.Len(t, response.ToolCalls, 2)
	assert.JSONEq(t, `{}`, string(response.ToolCalls[0].Arguments))
	assert.JSONEq(t, `{"expression":"1+1"}`, string(response.ToolCalls[1].Arguments))
	assert.Equal(t, "low", sent["reasoning_effort"])
	assert.Equal(t, "none", sent["tool_choice"])
	assert.Len(t, sent["tools"], 1)
	messages := sent["messages"].([]any)
	require.Len(t, messages, 4)
	assert.Equal(t, []any{map[string]any{"type": "text", "text": "rules", "prompt_cache_breakpoint": map[string]any{"mode": "explicit"}}}, messages[0].(map[string]any)["content"])
	assert.Equal(t, "hi", messages[1].(map[string]any)["content"])
}

func TestOnlyOpenAIGetsCacheMarks(t *testing.T) {
	assert.True(t, NewOpenAI("https://api.openai.com/v1", "key", "model", "").marks)
	other := NewOpenAI("http://localhost:11434/v1", "key", "model", "")
	payload, err := other.encode(Request{Messages: []Message{{Role: System, Content: "rules", Reusable: true}}})
	require.NoError(t, err)
	assert.NotContains(t, string(payload), "prompt_cache_breakpoint")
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

func TestEncodeImageAndCacheByteIdentity(t *testing.T) {
	openai := NewOpenAI("https://api.openai.com/v1", "key", "model", "")
	payload, err := openai.encode(Request{
		Messages: []Message{
			{Role: System, Content: "rules", Reusable: true},
			{Role: User, Content: "Trả bằng MoMo", Image: []byte{1, 2, 3}},
			{Role: User, Image: []byte{4, 5}},
		},
	})
	require.NoError(t, err)
	assert.Contains(t, string(payload), `{"type":"text","text":"rules","prompt_cache_breakpoint":{"mode":"explicit"}}`)

	var body map[string]any
	require.NoError(t, json.Unmarshal(payload, &body))
	msgs := body["messages"].([]any)
	withText := msgs[1].(map[string]any)["content"].([]any)
	require.Len(t, withText, 2)
	assert.Equal(t, map[string]any{"type": "text", "text": "Trả bằng MoMo"}, withText[0])
	assert.Equal(t, map[string]any{
		"type":      "image_url",
		"image_url": map[string]any{"url": "data:image/jpeg;base64,AQID", "detail": "original"},
	}, withText[1])

	imageOnly := msgs[2].(map[string]any)["content"].([]any)
	require.Len(t, imageOnly, 1)
	assert.Equal(t, map[string]any{
		"type":      "image_url",
		"image_url": map[string]any{"url": "data:image/jpeg;base64,BAU=", "detail": "original"},
	}, imageOnly[0])

	other := NewOpenAI("http://localhost:11434/v1", "key", "model", "")
	otherPayload, err := other.encode(Request{Messages: []Message{{Role: User, Image: []byte{4, 5}}}})
	require.NoError(t, err)
	assert.Contains(t, string(otherPayload), `"detail":"high"`)
}

func TestRedactImageDataInError(t *testing.T) {
	got := redactImageData(`invalid url "data:image/jpeg;base64,AAAA1234" in request`)
	assert.Equal(t, `invalid url "[image-redacted]" in request`, got)
}
