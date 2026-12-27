package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	maxAttempts    = 3
	maxStreamLine  = 1 << 20
	maxErrorDetail = 300
)

// OpenAI talks to any server that implements the OpenAI chat completions API.
type OpenAI struct {
	baseURL string
	apiKey  string
	model   string
	effort  string
	client  *http.Client
	backoff time.Duration
	// marks sends cache breakpoints. Other servers with this API may refuse the field.
	marks bool
}

// NewOpenAI creates the adapter. effort may be empty for models without reasoning.
func NewOpenAI(baseURL, apiKey, model, effort string) *OpenAI {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 32
	transport.ResponseHeaderTimeout = 45 * time.Second
	return &OpenAI{
		baseURL: baseURL, apiKey: apiKey, model: model, effort: effort, client: &http.Client{Transport: transport},
		backoff: 500 * time.Millisecond, marks: strings.HasPrefix(baseURL, "https://api.openai.com/"),
	}
}

type wireFunction struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments"`
}

type wireCall struct {
	Index    int          `json:"index,omitempty"`
	ID       string       `json:"id,omitempty"`
	Type     string       `json:"type,omitempty"`
	Function wireFunction `json:"function"`
}

type wireMessage struct {
	Role       string     `json:"role"`
	Content    any        `json:"content"` // a string, or []wirePart to mark a cache breakpoint
	ToolCalls  []wireCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type wirePart struct {
	Type       string          `json:"type"`
	Text       string          `json:"text,omitempty"`
	ImageURL   *wireImageURL   `json:"image_url,omitempty"`
	Breakpoint *wireBreakpoint `json:"prompt_cache_breakpoint,omitempty"`
}

type wireImageURL struct {
	URL    string `json:"url"`
	Detail string `json:"detail"`
}

type wireBreakpoint struct {
	Mode string `json:"mode"`
}

type wireChunk struct {
	Choices []struct {
		Delta struct {
			Content   string     `json:"content"`
			ToolCalls []wireCall `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Usage *struct {
		TotalTokens int `json:"total_tokens"`
		Prompt      struct {
			Cached int `json:"cached_tokens"`
			Stored int `json:"cache_write_tokens"`
		} `json:"prompt_tokens_details"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// statusError is a failure reported by the provider before any output.
type statusError struct {
	status int
	detail string
}

func (e *statusError) Error() string { return fmt.Sprintf("model provider: %d %s", e.status, e.detail) }

func (e *statusError) temporary() bool {
	return e.status == http.StatusTooManyRequests || e.status >= http.StatusInternalServerError
}

// Complete implements Client. It retries only failures that happen before the first
// output, so text is never shown twice.
func (o *OpenAI) Complete(ctx context.Context, request Request, onText func(string)) (Response, error) {
	payload, err := o.encode(request)
	if err != nil {
		return Response{}, err
	}
	for attempt := 1; ; attempt++ {
		body, err := o.open(ctx, payload)
		if err == nil {
			defer func() { _ = body.Close() }() // the stream was read to its end or already failed
			return decode(body, onText)
		}
		var failure *statusError
		if attempt == maxAttempts || !errors.As(err, &failure) || !failure.temporary() {
			return Response{}, err
		}
		select {
		case <-ctx.Done():
			return Response{}, ctx.Err()
		case <-time.After(o.backoff << attempt):
		}
	}
}

func (o *OpenAI) encode(request Request) ([]byte, error) {
	messages := make([]wireMessage, len(request.Messages))
	for index, message := range request.Messages {
		messages[index] = wireMessage{Role: message.Role, Content: message.Content, ToolCallID: message.ToolCallID}
		if len(message.Image) > 0 {
			var parts []wirePart
			if message.Content != "" {
				parts = append(parts, wirePart{Type: "text", Text: message.Content})
			}
			detail := "high"
			if o.marks {
				detail = "original"
			}
			parts = append(parts, wirePart{
				Type: "image_url",
				ImageURL: &wireImageURL{
					URL:    "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(message.Image),
					Detail: detail,
				},
			})
			messages[index].Content = parts
		} else if message.Reusable && o.marks {
			messages[index].Content = []wirePart{{Type: "text", Text: message.Content, Breakpoint: &wireBreakpoint{Mode: "explicit"}}}
		}
		for _, call := range message.ToolCalls {
			messages[index].ToolCalls = append(messages[index].ToolCalls, wireCall{
				ID: call.ID, Type: "function", Function: wireFunction{Name: call.Name, Arguments: string(call.Arguments)},
			})
		}
	}
	body := map[string]any{
		"model": o.model, "messages": messages, "stream": true, "stream_options": map[string]any{"include_usage": true},
	}
	if o.effort != "" {
		body["reasoning_effort"] = o.effort
	}
	if len(request.Tools) > 0 {
		tools := make([]map[string]any, len(request.Tools))
		for index, tool := range request.Tools {
			tools[index] = map[string]any{"type": "function", "function": map[string]any{
				"name": tool.Name, "description": tool.Description, "parameters": tool.Schema,
			}}
		}
		body["tools"] = tools
		if request.AnswerOnly {
			body["tool_choice"] = "none"
		}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode model request: %w", err)
	}
	return payload, nil
}

// open sends the request and returns the event stream.
func (o *OpenAI) open(ctx context.Context, payload []byte) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("build model request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+o.apiKey)
	request.Header.Set("Content-Type", "application/json")
	response, err := o.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call model provider: %w", err)
	}
	if response.StatusCode == http.StatusOK {
		return response.Body, nil
	}
	defer func() { _ = response.Body.Close() }() // only an error page is lost
	detail, err := io.ReadAll(io.LimitReader(response.Body, maxErrorDetail))
	if err != nil {
		detail = []byte("unreadable error body")
	}
	return nil, &statusError{response.StatusCode, redactImageData(string(detail))}
}

// redactImageData removes any inline data:image payload echoed by the provider
// so photo bytes never reach server logs.
func redactImageData(text string) string {
	for {
		start := strings.Index(text, "data:image")
		if start < 0 {
			return text
		}
		end := start + len("data:image")
		for end < len(text) && text[end] != '"' && text[end] != '\'' && text[end] != ' ' && text[end] != '\n' && text[end] != '\r' && text[end] != '\t' {
			end++
		}
		text = text[:start] + "[image-redacted]" + text[end:]
	}
}

// decode reads server-sent events and joins tool calls that arrive in pieces.
func decode(body io.Reader, onText func(string)) (Response, error) {
	var result Response
	var text strings.Builder
	var calls []wireCall
	finished := false
	lines := bufio.NewScanner(body)
	lines.Buffer(make([]byte, 64<<10), maxStreamLine)
	for lines.Scan() {
		data, isData := strings.CutPrefix(lines.Text(), "data:")
		if !isData {
			continue
		}
		if data = strings.TrimSpace(data); data == "[DONE]" {
			finished = true
			break
		}
		var chunk wireChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return result, fmt.Errorf("decode model stream: %w", err)
		}
		if chunk.Error != nil {
			return result, fmt.Errorf("model provider: %s", chunk.Error.Message)
		}
		if chunk.Usage != nil {
			result.Tokens, result.Cached, result.Stored = chunk.Usage.TotalTokens, chunk.Usage.Prompt.Cached, chunk.Usage.Prompt.Stored
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.Content != "" {
				text.WriteString(choice.Delta.Content)
				onText(choice.Delta.Content)
			}
			for _, part := range choice.Delta.ToolCalls {
				if part.Index < 0 || part.Index > len(calls) {
					return result, errors.New("model provider: tool call index out of order")
				}
				if part.Index == len(calls) {
					calls = append(calls, wireCall{})
				}
				call := &calls[part.Index]
				if part.ID != "" {
					call.ID = part.ID
				}
				call.Function.Name += part.Function.Name
				call.Function.Arguments += part.Function.Arguments
			}
		}
	}
	if err := lines.Err(); err != nil {
		return result, fmt.Errorf("read model stream: %w", err)
	}
	if !finished {
		// Half an answer could hold half a tool call, so it must not be used.
		return result, errors.New("model provider: the stream ended early")
	}
	result.Content = text.String()
	for _, call := range calls {
		arguments := call.Function.Arguments
		if strings.TrimSpace(arguments) == "" {
			arguments = "{}"
		}
		result.ToolCalls = append(result.ToolCalls, ToolCall{ID: call.ID, Name: call.Function.Name, Arguments: json.RawMessage(arguments)})
	}
	return result, nil
}
