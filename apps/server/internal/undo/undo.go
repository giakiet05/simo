// Package undo runs every change to a user's data in one transaction, records what
// changed, and can put it back.
package undo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/apperr"
	"simo-online/server/internal/events"
	"simo-online/server/internal/postgres"
)

// Retention is how long a change can be undone.
const Retention = 30 * 24 * time.Hour

// Manager runs units of work.
type Manager struct {
	pool      postgres.Pool
	publisher events.Publisher
}

// NewManager creates a manager that announces changes through publisher.
func NewManager(pool postgres.Pool, publisher events.Publisher) *Manager {
	return &Manager{pool: pool, publisher: publisher}
}

// change is the stored form of one modified row, or of a reference moved in many rows.
type change struct {
	Table  string          `json:"table"`
	Key    []string        `json:"key,omitempty"`
	Before json.RawMessage `json:"before,omitempty"`
	After  json.RawMessage `json:"after,omitempty"`

	// The relink form restores Column = Value in the rows listed in IDs. To is what the
	// change put there; empty means NULL.
	Column string      `json:"column,omitempty"`
	Value  string      `json:"value,omitempty"`
	To     *uuid.UUID  `json:"to,omitempty"`
	IDs    []uuid.UUID `json:"ids,omitempty"`
}

// Unit is a transaction that remembers the rows it was told to track.
type Unit struct {
	pgx.Tx
	Actor   actor.Actor
	changes []*change
}

// Run executes fn in a transaction, records tracked rows as one undoable change and
// announces it after the commit.
//
// Writes of one user run one after another, so checks such as "enough money left"
// cannot race. The returned id is nil when no tracked row changed.
func (m *Manager) Run(ctx context.Context, a actor.Actor, operation string, fn func(*Unit) error) (*uuid.UUID, error) {
	var undoID *uuid.UUID
	var resources []string
	err := postgres.InTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockUser(ctx, tx, a.UserID); err != nil {
			return err
		}
		unit := &Unit{Tx: tx, Actor: a}
		if err := fn(unit); err != nil {
			return err
		}
		changes, err := unit.finish(ctx)
		if err != nil || len(changes) == 0 {
			return err
		}
		if err := CheckTotals(ctx, tx, a.UserID); err != nil {
			return err
		}
		payload, err := json.Marshal(changes)
		if err != nil {
			return fmt.Errorf("encode change set: %w", err)
		}
		id, err := postgres.Scalar[uuid.UUID](ctx, tx,
			`INSERT INTO change_sets (user_id, source, operation, changes) VALUES ($1, $2, $3, $4) RETURNING id`,
			a.UserID, string(a.Source), operation, payload)
		if err != nil {
			return fmt.Errorf("store change set: %w", err)
		}
		undoID, resources = &id, touched(changes)
		return nil
	})
	if err != nil {
		return nil, translate(err)
	}
	m.publisher.Publish(a.UserID, resources...)
	return undoID, nil
}

// translate turns constraint violations into errors a client understands. Services
// check input first; this is the safety net the schema provides.
func translate(err error) error {
	name := postgres.Constraint(err)
	switch {
	case name == "":
		return err
	case strings.HasSuffix(name, "_pkey"):
		return apperr.New(apperr.IDConflict, "This id is already in use.")
	case name == "categories_name_idx":
		return apperr.New(apperr.NameTaken, "A category with this name already exists.")
	case strings.HasSuffix(name, "_fkey"):
		return apperr.Invalid("reference", "NOT_FOUND")
	}
	slog.Warn("database constraint rejected a change", "constraint", name)
	return apperr.Invalid("record", "INVALID")
}

// lockUser serializes changes of one user. NO KEY keeps foreign key checks unblocked.
func lockUser(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error {
	_, err := postgres.Scalar[int](ctx, tx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID)
	if postgres.NotFound(err) {
		return apperr.New(apperr.Unauthenticated, "The account no longer exists.")
	}
	return err
}

// Track remembers the current state of rows about to change. Call it before writing.
// For tables keyed by id pass the ids; rows that do not exist yet count as created.
func (u *Unit) Track(ctx context.Context, name string, ids ...uuid.UUID) error {
	spec, known := tables[name]
	if !known || len(spec.keys) != 1 {
		return fmt.Errorf("table %q cannot be tracked by id", name)
	}
	type row struct {
		ID   uuid.UUID
		Data json.RawMessage
	}
	rows, err := postgres.All[row](ctx, u,
		fmt.Sprintf(`SELECT t.id, to_jsonb(t) AS data FROM %s t WHERE t.user_id = $1 AND t.id = ANY($2)`, name), u.Actor.UserID, ids)
	if err != nil {
		return fmt.Errorf("track %s: %w", name, err)
	}
	before := make(map[uuid.UUID]json.RawMessage, len(rows))
	for _, item := range rows {
		before[item.ID] = item.Data
	}
	for _, id := range ids {
		if !u.tracked(name, id.String()) {
			u.changes = append(u.changes, &change{Table: name, Key: []string{id.String()}, Before: before[id]})
		}
	}
	return nil
}

// TrackKey remembers one row of a table that has its own natural key.
func (u *Unit) TrackKey(ctx context.Context, name string, key ...string) error {
	if u.tracked(name, key...) {
		return nil
	}
	before, err := snapshot(ctx, u, u.Actor.UserID, name, key)
	if err != nil {
		return err
	}
	u.changes = append(u.changes, &change{Table: name, Key: key, Before: before})
	return nil
}

// tracked keeps the first snapshot of a row, which is the state to go back to.
func (u *Unit) tracked(name string, key ...string) bool {
	return slices.ContainsFunc(u.changes, func(c *change) bool { return c.Table == name && slices.Equal(c.Key, key) })
}

// Unlink sets a reference column to NULL in every row pointing at value.
func (u *Unit) Unlink(ctx context.Context, name, columnName string, value uuid.UUID) error {
	return u.Relink(ctx, name, columnName, value, nil)
}

// Relink moves a reference column from value to another row, or to NULL, and remembers
// the rows compactly instead of copying each one.
func (u *Unit) Relink(ctx context.Context, name, columnName string, value uuid.UUID, to *uuid.UUID) error {
	if _, known := tables[name]; !known {
		return fmt.Errorf("unknown table %q", name)
	}
	column := pgx.Identifier{columnName}.Sanitize()
	ids, err := postgres.Column[uuid.UUID](ctx, u,
		fmt.Sprintf(`UPDATE %s SET %s = $3 WHERE user_id = $1 AND %s = $2 RETURNING id`, name, column, column), u.Actor.UserID, value, to)
	if err != nil {
		return fmt.Errorf("relink %s: %w", name, err)
	}
	if len(ids) > 0 {
		u.changes = append(u.changes, &change{Table: name, Column: columnName, Value: value.String(), To: to, IDs: ids})
	}
	return nil
}

// finish reads the final state of tracked rows and drops those that did not change.
func (u *Unit) finish(ctx context.Context) ([]*change, error) {
	var kept []*change
	for _, item := range u.changes {
		if item.Column == "" {
			after, err := snapshot(ctx, u, u.Actor.UserID, item.Table, item.Key)
			if err != nil {
				return nil, err
			}
			if bytes.Equal(item.Before, after) {
				continue
			}
			item.After = after
		}
		kept = append(kept, item)
	}
	return kept, nil
}

// touched lists the resources behind a set of changes.
func touched(changes []*change) []string {
	names := map[string]struct{}{}
	for _, item := range changes {
		names[tables[item.Table].resource] = struct{}{}
	}
	return slices.Sorted(maps.Keys(names))
}

// where builds the condition matching one row, with user_id as $1.
func where(spec table, key []string) (string, []any) {
	conditions, args := []string{"t.user_id = $1"}, []any{}
	for index, part := range spec.keys {
		conditions = append(conditions, fmt.Sprintf("t.%s = $%d::text::%s", part.name, index+2, part.cast))
		args = append(args, key[index])
	}
	return strings.Join(conditions, " AND "), args
}

// snapshot returns a row as JSON, or nil when it does not exist.
func snapshot(ctx context.Context, q postgres.Querier, userID uuid.UUID, name string, key []string) (json.RawMessage, error) {
	spec, known := tables[name]
	if !known || len(spec.keys) != len(key) {
		return nil, fmt.Errorf("invalid key for table %q", name)
	}
	condition, args := where(spec, key)
	data, err := postgres.Scalar[json.RawMessage](ctx, q,
		fmt.Sprintf(`SELECT to_jsonb(t) FROM %s t WHERE %s`, name, condition), append([]any{userID}, args...)...)
	if postgres.NotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("snapshot %s: %w", name, err)
	}
	return data, nil
}

// Prune deletes change sets older than Retention.
func (m *Manager) Prune(ctx context.Context) error {
	if _, err := m.pool.Exec(ctx, `DELETE FROM change_sets WHERE created_at < $1`, time.Now().Add(-Retention)); err != nil {
		return fmt.Errorf("prune change sets: %w", err)
	}
	return nil
}
