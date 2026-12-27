// Package agent runs the assistant: it lets the model choose tools, executes them and
// streams the answer.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/ai/conversation"
	"simo/server/internal/ai/llm"
	"simo/server/internal/ai/photo"
	"simo/server/internal/ai/tools"
	"simo/server/internal/apperr"
	"simo/server/internal/config"
	"simo/server/internal/httpserver"
)

const (
	maxRounds       = 8
	maxCallsPerTurn = 30
	maxQuestion     = 4000
	// Changing more existing records than this in one turn always asks first.
	maxSilentChanges = 5
	toolTimeout      = 15 * time.Second
	saveTimeout      = 5 * time.Second
)

var errStopped = errors.New("stopped by the user")

// Service answers questions.
type Service struct {
	store    *conversation.Store
	services tools.Services
	registry *tools.Registry
	specs    []llm.Tool
	model    llm.Client
	config   config.AI
	limiter  *httpserver.Limiter
	slots    chan struct{}

	mu      sync.Mutex
	running map[uuid.UUID]*Turn // by reply id
}

// NewService creates the agent.
func NewService(store *conversation.Store, services tools.Services, model llm.Client, cfg config.AI) *Service {
	service := &Service{
		store: store, services: services, registry: tools.NewRegistry(services), model: model, config: cfg,
		limiter: httpserver.NewLimiter(cfg.MessagesPerMin), slots: make(chan struct{}, cfg.MaxConcurrent), running: map[uuid.UUID]*Turn{},
	}
	for _, tool := range service.registry.All() {
		service.specs = append(service.specs, llm.Tool{Name: tool.Name, Description: tool.Description, Schema: tool.Schema})
	}
	return service
}

// Allowance is what a user may still use today.
type Allowance struct {
	LeftPercent int       `json:"left_percent"` // 0 only when nothing is left
	ResetsAt    time.Time `json:"resets_at"`    // next midnight on the user's clock
}

// Allowance returns what is left of today's model usage. Clients see a share instead of
// tokens, so the size of the allowance can change without them.
func (s *Service) Allowance(ctx context.Context, a actor.Actor) (Allowance, error) {
	used, err := s.store.TokensSince(ctx, a, a.Today())
	if err != nil {
		return Allowance{}, err
	}
	allowance := Allowance{ResetsAt: a.StartOf(a.Today().AddDays(1))}
	if left := s.config.DailyTokens - used; left > 0 {
		allowance.LeftPercent = int(math.Ceil(100 * float64(left) / float64(s.config.DailyTokens)))
	}
	return allowance, nil
}

// Send starts answering a question (and optional receipt photo) and returns the turn to
// read from. The turn does not depend on ctx, so it survives a lost connection. Sending
// the same id again returns the same answer and runs nothing.
func (s *Service) Send(ctx context.Context, a actor.Actor, id uuid.UUID, question string, image []byte) (*Turn, error) {
	question = strings.TrimSpace(question)
	hasImage := len(image) > 0
	if (!hasImage && question == "") || utf8.RuneCountInString(question) > maxQuestion {
		return nil, apperr.Invalid("content", "OUT_OF_RANGE")
	}
	if allowed, _ := s.limiter.Allow(a.ID()); !allowed {
		return nil, apperr.New(apperr.RateLimited, "Too many messages.")
	}
	allowance, err := s.Allowance(ctx, a)
	if err != nil {
		return nil, err
	}
	if allowance.LeftPercent == 0 {
		return nil, apperr.New(apperr.RateLimited, "The daily allowance is used up.")
	}
	select {
	case s.slots <- struct{}{}:
	default:
		return nil, apperr.New(apperr.RateLimited, "The assistant is busy.")
	}
	started := false
	defer func() {
		if !started {
			<-s.slots
		}
	}()
	if hasImage {
		cleaned, err := photo.Clean(ctx, image)
		if err != nil {
			return nil, err
		}
		image = cleaned
	}
	// Holding the lock while the reply is created keeps a repeated request from missing
	// the turn that is just starting.
	s.mu.Lock()
	defer s.mu.Unlock()
	reply, isNew, err := s.store.Begin(ctx, a, id, question, hasImage)
	if err != nil {
		return nil, err
	}
	if !isNew {
		if turn := s.running[reply.ID]; turn != nil {
			return turn, nil
		}
		return s.replay(ctx, a, reply.ID)
	}
	turn := newTurn()
	background, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.config.TurnTimeout)
	background, turn.stop = context.WithCancelCause(background)
	s.running[reply.ID] = turn
	started = true
	turn.emit("started", map[string]any{"message_id": reply.ID})
	go func() {
		defer func() { <-s.slots }()
		defer cancel()
		s.answer(background, a.AsAI(), reply, question, image, turn)
	}()
	return turn, nil
}

// replay turns a finished reply back into a stream.
func (s *Service) replay(ctx context.Context, a actor.Actor, id uuid.UUID) (*Turn, error) {
	message, err := s.store.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	turn := newTurn()
	turn.emit("started", map[string]any{"message_id": message.ID})
	for _, card := range message.Cards {
		turn.emit("card", card)
	}
	if message.Content != "" {
		turn.emit("text_delta", map[string]any{"text": message.Content})
	}
	turn.finish(Event{"done", map[string]any{"status": message.Status}})
	return turn, nil
}

// Stop ends a running answer. Changes already made stay.
func (s *Service) Stop(ctx context.Context, a actor.Actor, id uuid.UUID) error {
	if _, err := s.store.Get(ctx, a, id); err != nil {
		return err
	}
	s.mu.Lock()
	turn := s.running[id]
	s.mu.Unlock()
	if turn != nil {
		turn.stop(errStopped)
	}
	return nil
}

// RememberedFrom returns the oldest question sent along with the next one, or nil when the
// whole chat is.
func (s *Service) RememberedFrom(ctx context.Context, a actor.Actor) (*uuid.UUID, error) {
	return s.store.RememberedFrom(ctx, a, historyTurns)
}

// run is the state of one answer.
type run struct {
	service    *Service
	actor      actor.Actor
	reply      conversation.Message
	turn       *Turn
	progress   conversation.Progress
	hasImage   bool
	imageBytes int
	touched    int
	calls      int
	cached     int               // tokens read from the provider's prompt cache
	stored     int               // tokens written to it
	finished   map[string]string // results of changes already made, by tool and arguments
}

// answer runs the model until it stops calling tools, then stores the result.
func (s *Service) answer(ctx context.Context, a actor.Actor, reply conversation.Message, question string, image []byte, turn *Turn) {
	started := time.Now()
	r := &run{
		service: s, actor: a, reply: reply, turn: turn, hasImage: len(image) > 0, imageBytes: len(image),
		finished: map[string]string{}, progress: conversation.Progress{Status: conversation.Running},
	}
	err := r.loop(ctx, question, image)
	last := Event{"done", map[string]any{"status": conversation.Done}}
	r.progress.Status = conversation.Done
	switch {
	case errors.Is(context.Cause(ctx), errStopped):
		r.progress.Status = conversation.Cancelled
		last.Data = map[string]any{"status": conversation.Cancelled}
	case err != nil:
		code := "AI_UNAVAILABLE"
		if ctx.Err() != nil {
			code = "AI_TIMEOUT"
		}
		slog.Error("assistant turn failed", "user_id", a.ID(), "message_id", reply.ID, "code", code, "error", err)
		r.progress.Status = conversation.Failed
		last = Event{"error", map[string]any{"code": code}}
	}
	if err := r.save(); err != nil {
		slog.Error("assistant reply not saved", "message_id", reply.ID, "error", err)
		last = Event{"error", map[string]any{"code": "INTERNAL"}}
	}
	// Tool names, sizes and timing only: never what the user wrote or any amount.
	slog.Info("assistant turn", "user_id", a.ID(), "message_id", reply.ID, "status", r.progress.Status,
		"image_bytes", r.imageBytes, "tool_calls", r.calls, "tokens", r.progress.Tokens,
		"cached_tokens", r.cached, "stored_tokens", r.stored, "duration_ms", time.Since(started).Milliseconds())
	s.mu.Lock()
	delete(s.running, reply.ID)
	s.mu.Unlock()
	turn.finish(last)
}

// save stores the progress even when the turn was stopped or timed out.
func (r *run) save() error {
	ctx, cancel := context.WithTimeout(context.Background(), saveTimeout)
	defer cancel()
	return r.service.store.Save(ctx, r.reply.ID, r.progress)
}

func (r *run) loop(ctx context.Context, question string, image []byte) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = fmt.Errorf("panic: %v", value)
		}
	}()
	messages, err := r.service.messages(ctx, r.actor, r.reply, question, image)
	if err != nil {
		return err
	}
	for round := 1; ; round++ {
		request := llm.Request{Messages: messages, Tools: r.service.specs}
		if round == maxRounds || r.calls >= maxCallsPerTurn {
			// Without tool calls the model has to say what it managed to do.
			request.AnswerOnly = true
			request.Messages = append(messages, llm.Message{Role: llm.System,
				Content: "The limit for this turn is reached. Tell the user exactly what was done and what was not."})
		}
		response, err := r.service.model.Complete(ctx, request, r.text())
		r.progress.Tokens += response.Tokens
		r.cached += response.Cached
		r.stored += response.Stored
		if err != nil {
			return err
		}
		if len(response.ToolCalls) == 0 || request.AnswerOnly {
			return nil
		}
		messages = append(messages, llm.Message{Role: llm.Assistant, Content: response.Content, ToolCalls: response.ToolCalls})
		for _, call := range response.ToolCalls {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			messages = append(messages, llm.Message{Role: llm.ToolRole, ToolCallID: call.ID, Content: r.execute(ctx, call)})
		}
		if err := r.save(); err != nil {
			return err
		}
	}
}

// text streams one model answer, separating it from text of earlier rounds.
func (r *run) text() func(string) {
	first := true
	return func(part string) {
		if first && r.progress.Content != "" {
			part = "\n" + part
		}
		first = false
		r.progress.Content += part
		r.turn.emit("text_delta", map[string]any{"text": part})
	}
}

// execute runs one tool call and returns what the model reads. Failures are results
// too: the model can correct its arguments or explain the problem.
func (r *run) execute(ctx context.Context, call llm.ToolCall) string {
	r.calls++
	started := time.Now()
	use := conversation.ToolUse{Tool: call.Name, Arguments: call.Arguments}
	if !json.Valid(call.Arguments) {
		use.Arguments = json.RawMessage(`{}`)
	}
	r.turn.emit("tool_started", map[string]any{"tool": call.Name})
	content, action, err := r.perform(ctx, call)
	code := ""
	if err != nil {
		content = describe(err)
		var known *apperr.Error
		if errors.As(err, &known) {
			code = string(known.Code)
		} else {
			code = string(apperr.Internal)
			slog.Error("assistant tool failed", "tool", call.Name, "error", err)
		}
	}
	slog.Info("assistant tool", "tool", call.Name, "ok", err == nil, "code", code, "duration_ms", time.Since(started).Milliseconds())
	use.Result, use.ActionID = shorten(content, maxSummaryText), action
	r.progress.Tools = append(r.progress.Tools, use)
	return content
}

// describe turns an error into something the model can act on.
func describe(err error) string {
	known := apperr.New(apperr.Internal, "The tool failed. Do not retry.")
	errors.As(err, &known)
	encoded, marshalErr := json.Marshal(map[string]any{"error": map[string]any{
		"code": known.Code, "message": known.Message, "details": known.Details,
	}})
	if marshalErr != nil {
		return `{"error":{"code":"INTERNAL"}}`
	}
	return string(encoded)
}

func (r *run) perform(ctx context.Context, call llm.ToolCall) (string, *uuid.UUID, error) {
	tool := r.service.registry.Get(call.Name)
	if tool == nil {
		return "", nil, apperr.New(apperr.Malformed, "There is no tool with this name.")
	}
	if r.hasImage && tool.Writes && tool.Name != "receipt_create" {
		return "", nil, apperr.New(apperr.Malformed, "A message with a photo can only create a receipt proposal. Ask the user to write this request as text.")
	}
	// A change either commits with its record or does not happen; stopping the turn
	// must not cut it in half.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), toolTimeout)
	defer cancel()
	key := call.Name + string(call.Arguments)
	if previous, repeated := r.finished[key]; repeated {
		return previous, nil, nil
	}
	touches := tool.Touches(call.Arguments)
	if tool.Confirm || (touches > 0 && r.touched+touches > maxSilentChanges) {
		return r.propose(ctx, tool, call, key)
	}
	result, err := tool.Run(ctx, r.actor, call.Arguments)
	if err != nil {
		return "", nil, err
	}
	r.touched += touches
	data := result.Data
	if result.UndoID != nil {
		data = map[string]any{"status": "done", "undo_id": result.UndoID, "result": result.Data}
	}
	content, err := compact(data)
	if err != nil {
		return "", nil, err
	}
	var actionID *uuid.UUID
	if tool.Writes {
		r.finished[key] = content
		id, err := r.service.store.AddAction(ctx, r.actor, r.reply.ID, tool.Name, call.Arguments, conversation.Done, result.UndoID, nil, false)
		if err != nil {
			return "", nil, err
		}
		actionID = &id
	}
	if result.Card != nil {
		card := conversation.Card{Type: result.Card.Type, ActionID: actionID, UndoID: result.UndoID}
		if actionID != nil {
			card.Status = conversation.Done
		}
		if err := r.show("card", card, result.Card.Payload); err != nil {
			return "", nil, err
		}
	}
	return content, actionID, nil
}

// propose stores a change for the user to decide on.
func (r *run) propose(ctx context.Context, tool *tools.Tool, call llm.ToolCall, key string) (string, *uuid.UUID, error) {
	prepared, err := tool.Prepare(ctx, r.actor, call.Arguments)
	if err != nil {
		return "", nil, err
	}
	id, err := r.service.store.AddAction(ctx, r.actor, r.reply.ID, tool.Name, prepared.Arguments, conversation.Pending, nil, prepared.Replaces, prepared.CancelPrior)
	if err != nil {
		return "", nil, err
	}
	cardType := "confirm"
	var payload any = map[string]any{"operation": tool.Name, "preview": prepared.Preview}
	if prepared.Card != "" {
		cardType = prepared.Card
		payload = prepared.Preview
	}
	if err := r.show("confirm_required", conversation.Card{Type: cardType, ActionID: &id, Status: conversation.Pending}, payload); err != nil {
		return "", nil, err
	}
	content, err := compact(map[string]any{"status": "awaiting_confirmation", "action_id": id, "preview": prepared.Preview})
	r.finished[key] = content
	return content, &id, err
}

// show adds a card to the reply and sends it to the client.
func (r *run) show(event string, card conversation.Card, payload any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode card: %w", err)
	}
	card.Payload = encoded
	r.progress.Cards = append(r.progress.Cards, card)
	r.turn.emit(event, card)
	return nil
}

// Outcome is the state of an action after the user decided.
type Outcome struct {
	ActionID uuid.UUID  `json:"action_id"`
	Status   string     `json:"status"`
	UndoID   *uuid.UUID `json:"undo_id"`
}

// Confirm runs a pending action, optionally replacing its content with edited arguments.
func (s *Service) Confirm(ctx context.Context, a actor.Actor, id uuid.UUID, edited json.RawMessage) (Outcome, error) {
	var revisedArgs json.RawMessage
	if len(edited) > 0 {
		pending, err := s.store.Pending(ctx, a, id)
		if err != nil {
			return Outcome{}, err
		}
		tool := s.registry.Get(pending.Tool)
		if tool == nil {
			return Outcome{}, fmt.Errorf("stored action uses unknown tool %q", pending.Tool)
		}
		revised, err := tool.Revise(ctx, a, edited)
		if err != nil {
			return Outcome{}, err
		}
		revisedArgs = revised.Arguments
	}
	action, err := s.store.Decide(ctx, a, id, conversation.Done)
	if err != nil {
		return Outcome{}, err
	}
	tool := s.registry.Get(action.Tool)
	if tool == nil {
		return Outcome{}, fmt.Errorf("stored action uses unknown tool %q", action.Tool)
	}
	args := action.Arguments
	if len(revisedArgs) > 0 {
		args = revisedArgs
	}
	result, err := tool.RunPrepared(ctx, a.AsAI(), args)
	settle, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	if err != nil {
		// Editable proposals return to pending so the user can fix deleted wallets or categories.
		// Other refusals are final; technical failures may be retried.
		status := conversation.Pending
		var known *apperr.Error
		if !tool.CanRevise() && errors.As(err, &known) {
			status = conversation.Failed
		}
		return Outcome{}, errors.Join(err, s.store.Settle(settle, id, status, nil, nil))
	}
	if err := s.store.Settle(settle, id, conversation.Done, result.UndoID, revisedArgs); err != nil {
		return Outcome{}, err
	}
	return Outcome{ActionID: id, Status: conversation.Done, UndoID: result.UndoID}, nil
}

// Cancel drops a pending action.
func (s *Service) Cancel(ctx context.Context, a actor.Actor, id uuid.UUID) (Outcome, error) {
	_, err := s.store.Decide(ctx, a, id, conversation.Cancelled)
	return Outcome{ActionID: id, Status: conversation.Cancelled}, err
}
