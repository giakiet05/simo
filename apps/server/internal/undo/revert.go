package undo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/apperr"
	"simo-online/server/internal/postgres"
)

var errStale = apperr.New(apperr.UndoStale, "The data changed again, so this can no longer be undone.")

// Undo restores the state before a change set. Undoing twice does nothing more.
//
// It returns UNDO_STALE, and changes nothing, when any affected row was modified or
// used by newer records since.
func (m *Manager) Undo(ctx context.Context, a actor.Actor, id uuid.UUID) error {
	var resources []string
	err := postgres.InTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockUser(ctx, tx, a.UserID); err != nil {
			return err
		}
		type row struct {
			Changes  json.RawMessage
			UndoneAt *time.Time
		}
		stored, err := postgres.One[row](ctx, tx,
			`SELECT changes, undone_at FROM change_sets WHERE user_id = $1 AND id = $2`, a.UserID, id)
		if postgres.NotFound(err) {
			return apperr.Missing("The change")
		}
		if err != nil || stored.UndoneAt != nil {
			return err
		}
		var changes []*change
		if err := json.Unmarshal(stored.Changes, &changes); err != nil {
			return fmt.Errorf("decode change set: %w", err)
		}
		if err := revert(ctx, tx, a.UserID, changes); err != nil {
			if postgres.Constraint(err) != "" {
				return errStale
			}
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE change_sets SET undone_at = now() WHERE id = $1`, id); err != nil {
			return fmt.Errorf("mark change set: %w", err)
		}
		resources = touched(changes)
		return nil
	})
	if err != nil {
		return err
	}
	m.publisher.Publish(a.UserID, resources...)
	return nil
}

// revert applies the inverse of every change. Deleted rows come back first, parents
// before children; then created rows go, then old values and links return.
func revert(ctx context.Context, tx pgx.Tx, userID uuid.UUID, changes []*change) error {
	var inserts, deletes, updates, links []*change
	for _, item := range changes {
		if item.Column != "" {
			links = append(links, item)
			continue
		}
		current, err := snapshot(ctx, tx, userID, item.Table, item.Key)
		if err != nil {
			return err
		}
		// Both sides are jsonb text from PostgreSQL, but the stored one was re-encoded.
		if !sameJSON(current, item.After) {
			return errStale
		}
		switch {
		case item.Before == nil:
			deletes = append(deletes, item)
		case item.After == nil:
			inserts = append(inserts, item)
		default:
			updates = append(updates, item)
		}
	}
	// Only one wallet may be the default at any moment, so clear the flag before setting it.
	slices.SortStableFunc(updates, func(x, y *change) int { return defaultRank(x) - defaultRank(y) })
	slices.Reverse(deletes)
	for _, step := range []struct {
		items []*change
		apply func(context.Context, pgx.Tx, uuid.UUID, *change) error
	}{{inserts, insert}, {deletes, remove}, {updates, restore}, {links, relink}} {
		for _, item := range step.items {
			if err := step.apply(ctx, tx, userID, item); err != nil {
				return err
			}
		}
	}
	return checkInvariants(ctx, tx, userID)
}

// sameJSON compares two JSON documents ignoring formatting and key order.
func sameJSON(left, right json.RawMessage) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return bytes.Equal(canonical(left), canonical(right))
}

// canonical re-encodes JSON with sorted keys and untouched numbers.
func canonical(data json.RawMessage) []byte {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return data
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return data
	}
	return encoded
}

// defaultRank sorts wallets that become the default last.
func defaultRank(item *change) int {
	var row struct {
		IsDefault bool `json:"is_default"`
	}
	if item.Table == "wallets" && json.Unmarshal(item.Before, &row) == nil && row.IsDefault {
		return 1
	}
	return 0
}

// insert puts a deleted row back.
func insert(ctx context.Context, tx pgx.Tx, _ uuid.UUID, item *change) error {
	if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO %s SELECT * FROM jsonb_populate_record(NULL::%s, $1)`,
		item.Table, item.Table), item.Before); err != nil {
		return fmt.Errorf("restore deleted %s: %w", item.Table, err)
	}
	return nil
}

// remove deletes a created row unless newer records depend on it.
func remove(ctx context.Context, tx pgx.Tx, userID uuid.UUID, item *change) error {
	spec := tables[item.Table]
	for _, link := range spec.children {
		used, err := postgres.Scalar[bool](ctx, tx,
			fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s WHERE user_id = $1 AND %s = $2::text::uuid)`, link.table, link.column),
			userID, item.Key[0])
		if err != nil {
			return err
		}
		if used {
			return errStale
		}
	}
	condition, args := where(spec, item.Key)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s t WHERE %s`, item.Table, condition), append([]any{userID}, args...)...); err != nil {
		return fmt.Errorf("remove created %s: %w", item.Table, err)
	}
	return nil
}

// restore writes the old values of a modified row.
func restore(ctx context.Context, tx pgx.Tx, userID uuid.UUID, item *change) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(item.Before, &fields); err != nil {
		return fmt.Errorf("decode old %s: %w", item.Table, err)
	}
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, pgx.Identifier{name}.Sanitize())
	}
	slices.Sort(names)
	list := strings.Join(names, ", ")
	condition, args := where(tables[item.Table], item.Key)
	sql := fmt.Sprintf(`UPDATE %s t SET (%s) = (SELECT %s FROM jsonb_populate_record(NULL::%s, $%d)) WHERE %s`,
		item.Table, list, list, item.Table, len(args)+2, condition)
	if _, err := tx.Exec(ctx, sql, append(append([]any{userID}, args...), item.Before)...); err != nil {
		return fmt.Errorf("restore %s: %w", item.Table, err)
	}
	return nil
}

// relink restores a reference in rows the change moved. Rows the user has since
// pointed elsewhere keep the newer choice.
func relink(ctx context.Context, tx pgx.Tx, userID uuid.UUID, item *change) error {
	column := pgx.Identifier{item.Column}.Sanitize()
	if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s SET %s = $1 WHERE user_id = $2 AND id = ANY($3) AND %s IS NOT DISTINCT FROM $4`,
		item.Table, column, column), item.Value, userID, item.IDs, item.To); err != nil {
		return fmt.Errorf("relink %s: %w", item.Table, err)
	}
	return nil
}

// checkInvariants keeps rules that span several rows true after an undo.
func checkInvariants(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error {
	overdrawn, err := postgres.Scalar[bool](ctx, tx,
		`SELECT EXISTS (SELECT 1 FROM goal_progress WHERE user_id = $1 AND saved < 0)`, userID)
	if err != nil {
		return err
	}
	if overdrawn {
		return errStale
	}
	if err := CheckTotals(ctx, tx, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE wallets SET is_default = TRUE, updated_at = now() WHERE id = (
			SELECT id FROM wallets WHERE user_id = $1 AND archived_at IS NULL ORDER BY sort_order, created_at, id LIMIT 1)
		AND NOT EXISTS (SELECT 1 FROM wallets WHERE user_id = $1 AND is_default)`, userID); err != nil {
		return fmt.Errorf("keep a default wallet: %w", err)
	}
	return nil
}
