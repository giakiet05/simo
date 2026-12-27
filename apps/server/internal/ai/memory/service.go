// Package memory stores lasting facts and preferences the user asked the assistant to keep.
package memory

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/fold"
	"simo/server/internal/postgres"
	"simo/server/internal/undo"
)

const (
	// Limit is the maximum number of memories one account may keep.
	Limit = 50
	// MaxContent is the maximum length of one memory in characters.
	MaxContent = 200
)

var redactedPattern = regexp.MustCompile(`(?i)\[[^\]]*redacted[^\]]*\]`)

// Memory is one lasting fact or preference the user asked the assistant to keep.
type Memory struct {
	ID        uuid.UUID `json:"id"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// New is the input of Create.
type New struct {
	ID      *uuid.UUID `json:"id"`
	Content string     `json:"content"`
}

// Patch is the input of Update.
type Patch struct {
	Content string `json:"content"`
}

// Service implements memory use cases.
type Service struct {
	pool    postgres.Pool
	changes *undo.Manager
}

// NewService creates the memory service.
func NewService(pool postgres.Pool, changes *undo.Manager) *Service {
	return &Service{pool: pool, changes: changes}
}

const columns = `id, content, created_at, updated_at`

// List returns every memory of the user, most recently updated first.
func (s *Service) List(ctx context.Context, a actor.Actor) ([]Memory, error) {
	return postgres.All[Memory](ctx, s.pool,
		`SELECT `+columns+` FROM ai_memories WHERE user_id = $1 ORDER BY updated_at DESC, id DESC`, a.UserID)
}

// Get returns one memory of the user.
func (s *Service) Get(ctx context.Context, a actor.Actor, id uuid.UUID) (Memory, error) {
	return get(ctx, s.pool, a, id)
}

// get reads one memory owned by the actor using the given querier.
func get(ctx context.Context, q postgres.Querier, a actor.Actor, id uuid.UUID) (Memory, error) {
	item, err := postgres.One[Memory](ctx, q,
		`SELECT `+columns+` FROM ai_memories WHERE user_id = $1 AND id = $2`, a.UserID, id)
	if postgres.NotFound(err) {
		return item, apperr.Missing("The memory")
	}
	return item, err
}

// Create adds a memory. Sending the same id and content, or content matching an existing
// memory (case- and accent-insensitively), returns the existing one with isNew false and a nil undoID.
func (s *Service) Create(ctx context.Context, a actor.Actor, input New) (item Memory, undoID *uuid.UUID, isNew bool, err error) {
	content := clean(input.Content)
	if err := validate(content); err != nil {
		return item, nil, false, err
	}
	id := undo.NewID(input.ID)
	folded := fold.String(content)
	undoID, err = s.changes.Run(ctx, a, "memory.create", func(u *undo.Unit) error {
		existing, err := get(ctx, u, a, id)
		item, isNew, err = undo.Reuse(existing, err, fold.String(existing.Content) == folded)
		if err != nil || !isNew {
			return err
		}
		all, err := postgres.All[Memory](ctx, u,
			`SELECT `+columns+` FROM ai_memories WHERE user_id = $1`, a.UserID)
		if err != nil {
			return err
		}
		for _, current := range all {
			if fold.String(current.Content) == folded {
				item, isNew = current, false
				return nil
			}
		}
		if len(all) >= Limit {
			return apperr.Invalid("memories", "LIMIT_REACHED")
		}
		if err := u.Track(ctx, "ai_memories", id); err != nil {
			return err
		}
		item, err = postgres.One[Memory](ctx, u,
			`INSERT INTO ai_memories (id, user_id, content) VALUES ($1, $2, $3) RETURNING `+columns,
			id, a.UserID, content)
		if err != nil {
			return fmt.Errorf("insert memory: %w", err)
		}
		slog.InfoContext(ctx, "memory created", "id", item.ID, "length", utf8.RuneCountInString(item.Content))
		return nil
	})
	return item, undoID, isNew, err
}

// Update replaces the text of one memory.
func (s *Service) Update(ctx context.Context, a actor.Actor, id uuid.UUID, patch Patch) (item Memory, undoID *uuid.UUID, err error) {
	content := clean(patch.Content)
	if err := validate(content); err != nil {
		return item, nil, err
	}
	undoID, err = s.changes.Run(ctx, a, "memory.update", func(u *undo.Unit) error {
		item, err = get(ctx, u, a, id)
		if err != nil {
			return err
		}
		if err := u.Track(ctx, "ai_memories", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx,
			`UPDATE ai_memories SET content = $3, updated_at = now()
			 WHERE user_id = $1 AND id = $2 AND content IS DISTINCT FROM $3`,
			a.UserID, id, content); err != nil {
			return fmt.Errorf("update memory: %w", err)
		}
		item, err = get(ctx, u, a, id)
		if err != nil {
			return err
		}
		slog.InfoContext(ctx, "memory updated", "id", item.ID, "length", utf8.RuneCountInString(item.Content))
		return nil
	})
	return item, undoID, err
}

// Delete removes one memory.
func (s *Service) Delete(ctx context.Context, a actor.Actor, id uuid.UUID) (*uuid.UUID, error) {
	return s.changes.Run(ctx, a, "memory.delete", func(u *undo.Unit) error {
		if _, err := get(ctx, u, a, id); err != nil {
			return err
		}
		if err := u.Track(ctx, "ai_memories", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `DELETE FROM ai_memories WHERE user_id = $1 AND id = $2`, a.UserID, id); err != nil {
			return fmt.Errorf("delete memory: %w", err)
		}
		slog.InfoContext(ctx, "memory deleted", "id", id)
		return nil
	})
}

// clean trims surrounding whitespace and collapses internal spaces and line breaks into one space.
func clean(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// validate checks that a cleaned memory is non-empty, within the length limit and not sensitive.
func validate(content string) error {
	var check apperr.Checker
	check.Text(content, "content", true, MaxContent)
	check.Require(!sensitive(content), "content", "SENSITIVE")
	return check.Err()
}

// sensitive rejects card numbers, account numbers, national IDs and redacted placeholders.
// Spaces and hyphens between digits are ignored, while commas and dots break a digit run
// so formatted money amounts like 100,000,000 pass.
func sensitive(content string) bool {
	if redactedPattern.MatchString(content) {
		return true
	}
	digits := 0
	for _, r := range content {
		switch {
		case r >= '0' && r <= '9':
			digits++
			if digits >= 9 {
				return true
			}
		case r == ' ' || r == '-' || r == '\u2013' || r == '\u2014':
			// Spaces and dashes between digits do not break the sequence.
		default:
			digits = 0
		}
	}
	return false
}
