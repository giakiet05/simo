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
	ToolCalls  []ToolCall // only on assistant messages
	ToolCallID string     // only on tool messages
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

// Request is one call to the model. An empty Tools forces a plain answer.
type Request struct {
	Messages []Message
	Tools    []Tool
}

// Response is the complete answer of one call.
type Response struct {
	Content   string
	ToolCalls []ToolCall
	Tokens    int
}

// Client streams one model answer. onText receives text as it arrives.
type Client interface {
	Complete(ctx context.Context, request Request, onText func(string)) (Response, error)
}
