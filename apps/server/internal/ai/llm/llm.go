// Package llm hides the model provider from the assistant.
package llm

import (
	"context"
	"encoding/json"
)

// Roles of a message.
const (
	System    = "system"
	User      = "user"
	Assistant = "assistant"
	ToolRole  = "tool"
)

// Message is one entry of the conversation sent to the model.
type Message struct {
	Role       string
	Content    string
	Image      []byte     // JPEG shown after Content, only on user messages
	ToolCalls  []ToolCall // only on assistant messages
	ToolCallID string     // only on tool messages
	// Reusable marks the end of a beginning that later requests repeat word for word, so
	// the provider can keep it and charge less for it.
	Reusable bool
}

// ToolCall is a request by the model to run a tool.
type ToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

// Tool describes a callable tool to the model.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]any
}

// Request is one call to the model. AnswerOnly forbids tool calls; the tools are still
// sent, because leaving them out would change the beginning the provider keeps.
type Request struct {
	Messages   []Message
	Tools      []Tool
	AnswerOnly bool
}

// Response is the complete answer of one call.
type Response struct {
	Content   string
	ToolCalls []ToolCall
	Tokens    int // everything read and written
	Cached    int // part of Tokens read from the provider's prompt cache, at a tenth of the price
	Stored    int // part of Tokens written to that cache, at 1.25 times the price
}

// Client streams one model answer. onText receives text as it arrives.
type Client interface {
	Complete(ctx context.Context, request Request, onText func(string)) (Response, error)
}
