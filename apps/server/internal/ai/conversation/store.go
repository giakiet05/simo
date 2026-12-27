// Package conversation stores the assistant's messages and pending actions.
package conversation

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/fold"
	"simo/server/internal/page"
	"simo/server/internal/postgres"
)

// Message states.
const (
	Running   = "running"
	Done      = "done"
	Cancelled = "cancelled"
	Failed    = "failed"
)

// Action and card states, besides Done, Cancelled and Failed.
const (
	Pending = "pending"
	Undone  = "undone"
)

// Card is a stored visual result. ActionID links it to a change or a question.
type Card struct {
	Type     string          `json:"type"`
	Payload  json.RawMessage `json:"payload"`
	ActionID *uuid.UUID      `json:"action_id,omitempty"`
	UndoID   *uuid.UUID      `json:"undo_id,omitempty"`
	Status   string          `json:"status,omitempty"`
}

// Message is one bubble of the chat.
type Message struct {
	ID        uuid.UUID  `json:"id"`
	Role      string     `json:"role"`
	ReplyTo   *uuid.UUID `json:"reply_to"`
	Content   string     `json:"content"`
	HasImage  bool       `json:"has_image"`
	Cards     []Card     `json:"cards"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
}

const messageColumns = `id, role, reply_to, content, has_image, cards, status, created_at`

// ToolUse is a compact record of a tool call kept for follow-up questions.
type ToolUse struct {
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Result    string          `json:"result"`
	ActionID  *uuid.UUID      `json:"action_id,omitempty"`
	Status    string          `json:"status,omitempty"`
}

// Turn is one question with its answer.
type Turn struct {
	Question string
	HasImage bool
	Answer   string
	Tools    []ToolUse
}

// Action is a change proposed by the model and decided by the user.
type Action struct {
	ID        uuid.UUID
	Tool      string
	Arguments json.RawMessage
}

// Progress is the state of a reply being written.
type Progress struct {
	Content string
	Cards   []Card
	Tools   []ToolUse
	Status  string
	Tokens  int
}

// Store reads and writes the assistant's tables.
type Store struct{ pool postgres.Pool }

// NewStore creates the store.
func NewStore(pool postgres.Pool) *Store { return &Store{pool: pool} }

// Begin saves a question and an empty running reply. When the same question was sent
// before it returns the existing reply with isNew false.
func (s *Store) Begin(ctx context.Context, a actor.Actor, id uuid.UUID, content string, hasImage bool) (reply Message, isNew bool, err error) {
	err = postgres.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		// The lock keeps two devices from starting two turns at once.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, a.UserID); err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		type row struct {
			UserID   uuid.UUID
			Role     string
			Content  string
			HasImage bool
		}
		existing, err := postgres.One[row](ctx, tx, `SELECT user_id, role, content, has_image FROM ai_messages WHERE id = $1`, id)
		if err == nil {
			if existing.UserID != a.UserID || existing.Role != "user" || existing.Content != content || existing.HasImage != hasImage {
				return apperr.New(apperr.IDConflict, "This id is already in use.")
			}
			reply, err = postgres.One[Message](ctx, tx, `SELECT `+messageColumns+` FROM ai_messages WHERE reply_to = $1`, id)
			return err
		}
		if !postgres.NotFound(err) {
			return err
		}
		if err := requireIdle(ctx, tx, a); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ai_messages (id, user_id, role, content, has_image) VALUES ($1, $2, 'user', $3, $4)`, id, a.UserID, content, hasImage); err != nil {
			return fmt.Errorf("store question: %w", err)
		}
		isNew = true
		// One microsecond later, so that sorting by time never puts the answer first.
		reply, err = postgres.One[Message](ctx, tx, `INSERT INTO ai_messages (id, user_id, role, reply_to, status, created_at)
			VALUES ($1, $2, 'assistant', $3, 'running', now() + interval '1 microsecond') RETURNING `+messageColumns,
			uuid.Must(uuid.NewV7()), a.UserID, id)
		return err
	})
	return reply, isNew, err
}

// Save stores the current state of a reply.
func (s *Store) Save(ctx context.Context, id uuid.UUID, progress Progress) error {
	cards, err := json.Marshal(append([]Card{}, progress.Cards...))
	if err != nil {
		return fmt.Errorf("encode cards: %w", err)
	}
	tools, err := json.Marshal(append([]ToolUse{}, progress.Tools...))
	if err != nil {
		return fmt.Errorf("encode tool summary: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE ai_messages SET content = $2, cards = $3, tool_summary = $4, status = $5, tokens = $6 WHERE id = $1`,
		id, progress.Content, cards, tools, progress.Status, progress.Tokens); err != nil {
		return fmt.Errorf("save reply: %w", err)
	}
	return nil
}

// Recover marks replies that were running when the server stopped.
func (s *Store) Recover(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `UPDATE ai_messages SET status = 'failed' WHERE status = 'running'`); err != nil {
		return fmt.Errorf("recover replies: %w", err)
	}
	return nil
}

// Turns returns the latest exchanges, oldest first. RememberedFrom tells where they start.
func (s *Store) Turns(ctx context.Context, a actor.Actor, before uuid.UUID, limit int) ([]Turn, error) {
	type row struct {
		Question    string
		HasImage    bool
		Answer      string
		ToolSummary []ToolUse
	}
	rows, err := postgres.All[row](ctx, s.pool, `SELECT q.content AS question, q.has_image, r.content AS answer, r.tool_summary
		FROM ai_messages r JOIN ai_messages q ON q.id = r.reply_to
		WHERE r.user_id = $1 AND r.id <> $2
		ORDER BY r.created_at DESC LIMIT $3`, a.UserID, before, limit)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for _, item := range rows {
		for _, use := range item.ToolSummary {
			if use.ActionID != nil {
				ids = append(ids, *use.ActionID)
			}
		}
	}
	states, err := s.actionStates(ctx, a.UserID, ids)
	if err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	turns := make([]Turn, len(rows))
	for index, item := range rows {
		for position, use := range item.ToolSummary {
			if use.ActionID != nil {
				current := states[*use.ActionID]
				item.ToolSummary[position].Status = current.Status
				if use.Tool == "receipt_create" && len(current.Arguments) > 0 {
					item.ToolSummary[position].Arguments = current.Arguments
				}
			}
		}
		turns[index] = Turn{Question: item.Question, HasImage: item.HasImage, Answer: item.Answer, Tools: item.ToolSummary}
	}
	return turns, nil
}

// state is what became of an action.
type state struct {
	ID        uuid.UUID
	Status    string
	UndoID    *uuid.UUID
	Arguments json.RawMessage
}

// actionStates reads actions, treating a change the user undid as undone.
func (s *Store) actionStates(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]state, error) {
	states := map[uuid.UUID]state{}
	if len(ids) == 0 {
		return states, nil
	}
	rows, err := postgres.All[state](ctx, s.pool, `SELECT x.id, CASE WHEN c.undone_at IS NOT NULL THEN 'undone' ELSE x.status END AS status,
		CASE WHEN c.undone_at IS NULL THEN c.id END AS undo_id, x.arguments
		FROM ai_actions x LEFT JOIN change_sets c ON c.id = x.change_set_id WHERE x.user_id = $1 AND x.id = ANY($2)`, userID, ids)
	for _, item := range rows {
		states[item.ID] = item
	}
	return states, err
}

// refresh updates the status, undo link, and latest receipt payload of every card.
func (s *Store) refresh(ctx context.Context, userID uuid.UUID, messages []Message) error {
	var ids []uuid.UUID
	for _, message := range messages {
		for _, card := range message.Cards {
			if card.ActionID != nil {
				ids = append(ids, *card.ActionID)
			}
		}
	}
	states, err := s.actionStates(ctx, userID, ids)
	if err != nil {
		return err
	}
	for _, message := range messages {
		for index, card := range message.Cards {
			if card.ActionID != nil {
				current := states[*card.ActionID]
				message.Cards[index].Status, message.Cards[index].UndoID = current.Status, current.UndoID
				if card.Type == "receipt" && len(current.Arguments) > 0 {
					message.Cards[index].Payload = current.Arguments
				}
			}
		}
	}
	return nil
}

// Get returns one message with fresh card states.
func (s *Store) Get(ctx context.Context, a actor.Actor, id uuid.UUID) (Message, error) {
	message, err := postgres.One[Message](ctx, s.pool, `SELECT `+messageColumns+` FROM ai_messages WHERE user_id = $1 AND id = $2`, a.UserID, id)
	if postgres.NotFound(err) {
		return message, apperr.Missing("The message")
	}
	if err != nil {
		return message, err
	}
	return message, s.refresh(ctx, a.UserID, []Message{message})
}

// position is the sort key of the last message on a page.
type position struct {
	At time.Time `json:"at"`
	ID uuid.UUID `json:"id"`
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// List returns messages, newest first, optionally only those containing a text.
func (s *Store) List(ctx context.Context, a actor.Actor, query string, request page.Request) ([]Message, string, error) {
	var at, id any
	if request.Cursor != "" {
		var last position
		if err := page.Decode(request.Cursor, &last); err != nil {
			return nil, "", err
		}
		at, id = last.At, last.ID
	}
	pattern := "%" + likeEscaper.Replace(fold.String(strings.TrimSpace(query))) + "%"
	messages, err := postgres.All[Message](ctx, s.pool, `SELECT `+messageColumns+` FROM ai_messages
		WHERE user_id = $1 AND ($2 = '%%' OR unaccent(lower(content)) LIKE $2)
		  AND ($3::timestamptz IS NULL OR (created_at, id) < ($3, $4::uuid))
		ORDER BY created_at DESC, id DESC LIMIT $5`, a.UserID, pattern, at, id, request.Limit+1)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(messages) > request.Limit {
		messages = messages[:request.Limit]
		last := messages[len(messages)-1]
		if next, err = page.Encode(position{last.CreatedAt, last.ID}); err != nil {
			return nil, "", err
		}
	}
	return messages, next, s.refresh(ctx, a.UserID, messages)
}

// Clear deletes the whole chat. Changes the assistant made stay and can still be undone
// elsewhere. It is refused while an answer is running, because that answer would have
// nowhere to go.
func (s *Store) Clear(ctx context.Context, a actor.Actor) error {
	return postgres.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		// The same lock as Begin, so no answer can start halfway.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, a.UserID); err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		if err := requireIdle(ctx, tx, a); err != nil {
			return err
		}
		used, err := tokensSince(ctx, tx, a, a.Today())
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ai_deleted_usage (user_id, tokens, deleted_at) VALUES ($1, $2, $3)
			ON CONFLICT (user_id) DO UPDATE SET tokens = excluded.tokens, deleted_at = excluded.deleted_at`, a.UserID, used, a.Now); err != nil {
			return fmt.Errorf("keep token usage: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM ai_messages WHERE user_id = $1`, a.UserID); err != nil {
			return fmt.Errorf("delete chat: %w", err)
		}
		return nil
	})
}

// requireIdle refuses while an answer of the user is running.
func requireIdle(ctx context.Context, tx pgx.Tx, a actor.Actor) error {
	busy, err := postgres.Scalar[bool](ctx, tx, `SELECT EXISTS (SELECT 1 FROM ai_messages WHERE user_id = $1 AND status = 'running')`, a.UserID)
	if err != nil {
		return err
	}
	if busy {
		return apperr.New(apperr.AlreadyResponding, "The assistant is still answering.")
	}
	return nil
}

// RememberedFrom returns the question that starts the latest limit exchanges, or nil when
// there is nothing older than those.
func (s *Store) RememberedFrom(ctx context.Context, a actor.Actor, limit int) (*uuid.UUID, error) {
	ids, err := postgres.Column[uuid.UUID](ctx, s.pool, `SELECT reply_to FROM ai_messages
		WHERE user_id = $1 AND role = 'assistant' ORDER BY created_at DESC OFFSET $2 LIMIT 2`, a.UserID, limit-1)
	if err != nil || len(ids) < 2 {
		return nil, err
	}
	return &ids[0], nil
}

// TokensSince sums model usage from a day on the user's calendar, deleted chats included.
func (s *Store) TokensSince(ctx context.Context, a actor.Actor, day calendar.Date) (int, error) {
	return tokensSince(ctx, s.pool, a, day)
}

func tokensSince(ctx context.Context, q postgres.Querier, a actor.Actor, day calendar.Date) (int, error) {
	return postgres.Scalar[int](ctx, q, `SELECT COALESCE((SELECT sum(tokens) FROM ai_messages WHERE user_id = $1 AND created_at >= $2), 0)
		+ COALESCE((SELECT tokens FROM ai_deleted_usage WHERE user_id = $1 AND deleted_at >= $2), 0)`, a.UserID, a.StartOf(day))
}

// AddAction records a finished change, or a proposal when changeSet is nil and status
// is Pending. When replaces is set, that prior pending action of the same tool is
// cancelled in the same transaction. When cancelPrior is true, all earlier pending
// actions of the same tool for this user are cancelled in the same transaction.
func (s *Store) AddAction(ctx context.Context, a actor.Actor, messageID uuid.UUID, tool string, arguments json.RawMessage, status string, changeSet, replaces *uuid.UUID, cancelPrior bool) (uuid.UUID, error) {
	if replaces == nil && !cancelPrior {
		return postgres.Scalar[uuid.UUID](ctx, s.pool, `INSERT INTO ai_actions (user_id, message_id, tool, arguments, status, change_set_id)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, a.UserID, messageID, tool, []byte(arguments), status, changeSet)
	}
	var id uuid.UUID
	err := postgres.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if replaces != nil {
			tag, err := tx.Exec(ctx, `UPDATE ai_actions SET status = 'cancelled', updated_at = now()
				WHERE user_id = $1 AND id = $2 AND tool = $3 AND status = 'pending'`, a.UserID, *replaces, tool)
			if err != nil {
				return fmt.Errorf("cancel replaced action: %w", err)
			}
			if tag.RowsAffected() == 0 {
				return apperr.New(apperr.ActionNotPending, "This action was already decided.")
			}
		} else if cancelPrior {
			if _, err := tx.Exec(ctx, `UPDATE ai_actions SET status = 'cancelled', updated_at = now()
				WHERE user_id = $1 AND tool = $2 AND status = 'pending'`, a.UserID, tool); err != nil {
				return fmt.Errorf("cancel prior actions: %w", err)
			}
		}
		var err error
		id, err = postgres.Scalar[uuid.UUID](ctx, tx, `INSERT INTO ai_actions (user_id, message_id, tool, arguments, status, change_set_id)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, a.UserID, messageID, tool, []byte(arguments), status, changeSet)
		return err
	})
	return id, err
}

// Pending returns a pending action without changing its status.
func (s *Store) Pending(ctx context.Context, a actor.Actor, id uuid.UUID) (Action, error) {
	type row struct {
		ID        uuid.UUID
		Tool      string
		Arguments json.RawMessage
		Status    string
	}
	item, err := postgres.One[row](ctx, s.pool, `SELECT id, tool, arguments, status FROM ai_actions WHERE user_id = $1 AND id = $2`, a.UserID, id)
	if postgres.NotFound(err) {
		return Action{}, apperr.Missing("The action")
	}
	if err != nil {
		return Action{}, err
	}
	if item.Status != Pending {
		return Action{}, apperr.New(apperr.ActionNotPending, "This action was already decided.")
	}
	return Action{ID: item.ID, Tool: item.Tool, Arguments: item.Arguments}, nil
}

// Decide moves a pending action to a new state. Only one caller can succeed, so a
// double tap never runs a change twice.
func (s *Store) Decide(ctx context.Context, a actor.Actor, id uuid.UUID, status string) (Action, error) {
	action, err := postgres.One[Action](ctx, s.pool, `UPDATE ai_actions SET status = $3, updated_at = now()
		WHERE user_id = $1 AND id = $2 AND status = 'pending' RETURNING id, tool, arguments`, a.UserID, id, status)
	if !postgres.NotFound(err) {
		return action, err
	}
	exists, err := postgres.Scalar[bool](ctx, s.pool, `SELECT EXISTS (SELECT 1 FROM ai_actions WHERE user_id = $1 AND id = $2)`, a.UserID, id)
	if err != nil {
		return action, err
	}
	if !exists {
		return action, apperr.Missing("The action")
	}
	return action, apperr.New(apperr.ActionNotPending, "This action was already decided.")
}

// Settle records the outcome of a confirmed action and optionally updates its stored arguments.
func (s *Store) Settle(ctx context.Context, id uuid.UUID, status string, changeSet *uuid.UUID, arguments json.RawMessage) error {
	var err error
	if len(arguments) > 0 {
		_, err = s.pool.Exec(ctx, `UPDATE ai_actions SET status = $2, change_set_id = $3, arguments = $4, updated_at = now() WHERE id = $1`,
			id, status, changeSet, []byte(arguments))
	} else {
		_, err = s.pool.Exec(ctx, `UPDATE ai_actions SET status = $2, change_set_id = $3, updated_at = now() WHERE id = $1`,
			id, status, changeSet)
	}
	if err != nil {
		return fmt.Errorf("settle action: %w", err)
	}
	return nil
}
