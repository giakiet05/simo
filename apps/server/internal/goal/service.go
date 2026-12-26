// Package goal manages saving goals and the money set aside for them.
//
// Saving is a note about money that stays in its wallet: it never changes a balance.
package goal

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/apperr"
	"simo-online/server/internal/calendar"
	"simo-online/server/internal/look"
	"simo-online/server/internal/money"
	"simo-online/server/internal/opt"
	"simo-online/server/internal/postgres"
	"simo-online/server/internal/undo"
)

// Directions of a goal entry.
const (
	Deposit  = "deposit"
	Withdraw = "withdraw"
)

// Goal is something the user saves for, with its progress.
type Goal struct {
	ID            uuid.UUID      `json:"id"`
	Name          string         `json:"name"`
	Icon          string         `json:"icon"`
	Color         string         `json:"color"`
	TargetAmount  money.Amount   `json:"target_amount"`
	TargetDate    *calendar.Date `json:"target_date"`
	Note          string         `json:"note"`
	Saved         money.Amount   `json:"saved"`
	CompletedOn   *calendar.Date `json:"completed_on"`
	Missing       money.Amount   `json:"missing" db:"-"`
	MonthlyNeeded *money.Amount  `json:"monthly_needed" db:"-"`
}

// Entry is one deposit or withdrawal.
type Entry struct {
	ID         uuid.UUID     `json:"id"`
	GoalID     uuid.UUID     `json:"goal_id"`
	Direction  string        `json:"direction"`
	Amount     money.Amount  `json:"amount"`
	Note       string        `json:"note"`
	OccurredOn calendar.Date `json:"occurred_on"`
	CreatedAt  time.Time     `json:"created_at"`
}

// Detail is a goal with its history, newest first.
type Detail struct {
	Goal
	Entries []Entry `json:"entries"`
}

// New is the input of Create.
type New struct {
	ID           *uuid.UUID     `json:"id"`
	Name         string         `json:"name"`
	Icon         string         `json:"icon"`
	Color        string         `json:"color"`
	TargetAmount money.Amount   `json:"target_amount"`
	TargetDate   *calendar.Date `json:"target_date"`
	Note         string         `json:"note"`
}

// Patch is a partial update.
type Patch struct {
	Name         opt.Field[string]        `json:"name"`
	Icon         opt.Field[string]        `json:"icon"`
	Color        opt.Field[string]        `json:"color"`
	TargetAmount opt.Field[money.Amount]  `json:"target_amount"`
	TargetDate   opt.Field[calendar.Date] `json:"target_date"`
	Note         opt.Field[string]        `json:"note"`
}

// NewEntry is the input of CreateEntry.
type NewEntry struct {
	ID         *uuid.UUID     `json:"id"`
	Direction  string         `json:"direction"`
	Amount     money.Amount   `json:"amount"`
	Note       string         `json:"note"`
	OccurredOn *calendar.Date `json:"occurred_on"`
}

// Service implements goal use cases.
type Service struct {
	pool    postgres.Pool
	changes *undo.Manager
}

// NewService creates the goal service.
func NewService(pool postgres.Pool, changes *undo.Manager) *Service {
	return &Service{pool: pool, changes: changes}
}

const (
	// completed_on is the last day the running total crossed the target from below.
	selectSQL = `SELECT g.id, g.name, g.icon, g.color, g.target_amount, g.target_date, g.note, p.saved,
	CASE WHEN p.saved >= g.target_amount THEN (
		SELECT max(r.occurred_on) FROM (
			SELECT e.occurred_on,
			       sum(CASE e.direction WHEN 'deposit' THEN e.amount ELSE -e.amount END) OVER running AS total,
			       CASE e.direction WHEN 'deposit' THEN e.amount ELSE -e.amount END AS delta
			FROM goal_entries e WHERE e.goal_id = g.id
			WINDOW running AS (ORDER BY e.occurred_on, e.created_at, e.id)
		) r WHERE r.total >= g.target_amount AND r.total - r.delta < g.target_amount
	) END AS completed_on
	FROM goals g JOIN goal_progress p ON p.goal_id = g.id WHERE g.user_id = $1`
	entrySQL = `SELECT e.id, e.goal_id, e.direction, e.amount, e.note, e.occurred_on, e.created_at
	FROM goal_entries e WHERE e.user_id = $1`
)

// plan fills in what is missing and how much to save each month.
func (g *Goal) plan(a actor.Actor) {
	g.Missing = max(0, g.TargetAmount-g.Saved)
	if g.TargetDate != nil && g.Missing > 0 {
		needed := MonthlyNeeded(g.Missing, a.Today(), *g.TargetDate, a.Currency)
		g.MonthlyNeeded = &needed
	}
}

// MonthlyNeeded splits an amount over the months left, rounded up to a sum people
// actually set aside: 10.000 for VND, one unit for other currencies.
func MonthlyNeeded(missing money.Amount, today, target calendar.Date, currency string) money.Amount {
	months := money.Amount(max(1, target.Month().Sub(today.Month())))
	step := money.Unit
	if currency == "VND" {
		step = 10_000 * money.Unit
	}
	return (missing + months*step - 1) / (months * step) * step
}

// List returns every goal, unfinished ones first.
func (s *Service) List(ctx context.Context, a actor.Actor) ([]Goal, error) {
	items, err := postgres.All[Goal](ctx, s.pool,
		selectSQL+` ORDER BY p.saved >= g.target_amount, g.target_date NULLS LAST, g.created_at`, a.UserID)
	for index := range items {
		items[index].plan(a)
	}
	return items, err
}

func get(ctx context.Context, q postgres.Querier, a actor.Actor, id uuid.UUID) (Goal, error) {
	item, err := postgres.One[Goal](ctx, q, selectSQL+` AND g.id = $2`, a.UserID, id)
	if postgres.NotFound(err) {
		return item, apperr.Missing("The goal")
	}
	item.plan(a)
	return item, err
}

func getEntry(ctx context.Context, q postgres.Querier, a actor.Actor, id uuid.UUID) (Entry, error) {
	item, err := postgres.One[Entry](ctx, q, entrySQL+` AND e.id = $2`, a.UserID, id)
	if postgres.NotFound(err) {
		return item, apperr.Missing("The entry")
	}
	return item, err
}

// Get returns a goal with its history.
func (s *Service) Get(ctx context.Context, a actor.Actor, id uuid.UUID) (Detail, error) {
	item, err := get(ctx, s.pool, a, id)
	if err != nil {
		return Detail{}, err
	}
	entries, err := postgres.All[Entry](ctx, s.pool, entrySQL+` AND e.goal_id = $2 ORDER BY e.occurred_on DESC, e.created_at DESC`, a.UserID, id)
	return Detail{Goal: item, Entries: entries}, err
}

// check validates a goal before it is stored.
func (g *Goal) check() error {
	g.Name, g.Note = strings.TrimSpace(g.Name), strings.TrimSpace(g.Note)
	var check apperr.Checker
	check.Text(g.Name, "name", true, 60)
	check.Text(g.Note, "note", false, 500)
	check.Require(g.TargetAmount > 0 && g.TargetAmount <= money.MaxBalance, "target_amount", "OUT_OF_RANGE")
	look.Check(&check, g.Icon, g.Color)
	return check.Err()
}

// Create adds a goal.
func (s *Service) Create(ctx context.Context, a actor.Actor, input New) (item Goal, undoID *uuid.UUID, isNew bool, err error) {
	wanted := Goal{
		Name: input.Name, Icon: input.Icon, Color: input.Color, TargetAmount: input.TargetAmount,
		TargetDate: input.TargetDate, Note: input.Note,
	}
	if err := wanted.check(); err != nil {
		return item, nil, false, err
	}
	id := undo.NewID(input.ID)
	undoID, err = s.changes.Run(ctx, a, "goal.create", func(u *undo.Unit) error {
		existing, err := get(ctx, u, a, id)
		item, isNew, err = undo.Reuse(existing, err, existing.Name == wanted.Name && existing.TargetAmount == wanted.TargetAmount)
		if err != nil || !isNew {
			return err
		}
		if err := u.Track(ctx, "goals", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `INSERT INTO goals (id, user_id, name, icon, color, target_amount, target_date, note)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			id, a.UserID, wanted.Name, wanted.Icon, wanted.Color, wanted.TargetAmount, wanted.TargetDate, wanted.Note); err != nil {
			return fmt.Errorf("insert goal: %w", err)
		}
		item, err = get(ctx, u, a, id)
		return err
	})
	return item, undoID, isNew, err
}

// Update changes the given fields.
func (s *Service) Update(ctx context.Context, a actor.Actor, id uuid.UUID, patch Patch) (item Goal, undoID *uuid.UUID, err error) {
	undoID, err = s.changes.Run(ctx, a, "goal.update", func(u *undo.Unit) error {
		item, err = get(ctx, u, a, id)
		if err != nil {
			return err
		}
		patch.Name.Apply(&item.Name)
		patch.Icon.Apply(&item.Icon)
		patch.Color.Apply(&item.Color)
		patch.TargetAmount.Apply(&item.TargetAmount)
		patch.TargetDate.ApplyNullable(&item.TargetDate)
		patch.Note.Apply(&item.Note)
		if err := item.check(); err != nil {
			return err
		}
		if err := u.Track(ctx, "goals", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE goals SET name = $3, icon = $4, color = $5, target_amount = $6, target_date = $7, note = $8, updated_at = now()
			WHERE user_id = $1 AND id = $2`,
			a.UserID, id, item.Name, item.Icon, item.Color, item.TargetAmount, item.TargetDate, item.Note); err != nil {
			return fmt.Errorf("update goal: %w", err)
		}
		item, err = get(ctx, u, a, id)
		return err
	})
	return item, undoID, err
}

// Delete removes a goal and its history.
func (s *Service) Delete(ctx context.Context, a actor.Actor, id uuid.UUID) (*uuid.UUID, error) {
	return s.changes.Run(ctx, a, "goal.delete", func(u *undo.Unit) error {
		if _, err := get(ctx, u, a, id); err != nil {
			return err
		}
		entries, err := postgres.Column[uuid.UUID](ctx, u, `SELECT id FROM goal_entries WHERE goal_id = $1`, id)
		if err != nil {
			return err
		}
		if err := u.Track(ctx, "goals", id); err != nil {
			return err
		}
		if err := u.Track(ctx, "goal_entries", entries...); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `DELETE FROM goals WHERE user_id = $1 AND id = $2`, a.UserID, id); err != nil {
			return fmt.Errorf("delete goal: %w", err)
		}
		return nil
	})
}

// CreateEntry adds to or takes from what a goal has saved. It returns the goal's new state.
func (s *Service) CreateEntry(ctx context.Context, a actor.Actor, goalID uuid.UUID, input NewEntry) (item Goal, undoID *uuid.UUID, isNew bool, err error) {
	input.Note = strings.TrimSpace(input.Note)
	date := a.Today()
	if input.OccurredOn != nil {
		date = *input.OccurredOn
	}
	var check apperr.Checker
	check.Require(input.Direction == Deposit || input.Direction == Withdraw, "direction", "INVALID")
	check.Require(input.Amount > 0 && input.Amount <= money.Max, "amount", "OUT_OF_RANGE")
	check.Text(input.Note, "note", false, 500)
	if err := check.Err(); err != nil {
		return item, nil, false, err
	}
	id := undo.NewID(input.ID)
	undoID, err = s.changes.Run(ctx, a, "goal_entry.create", func(u *undo.Unit) error {
		item, err = get(ctx, u, a, goalID)
		if err != nil {
			return err
		}
		existing, err := getEntry(ctx, u, a, id)
		_, isNew, err = undo.Reuse(existing, err,
			existing.GoalID == goalID && existing.Direction == input.Direction && existing.Amount == input.Amount)
		if err != nil || !isNew {
			return err
		}
		if input.Direction == Withdraw && input.Amount > item.Saved {
			return apperr.Invalid("amount", "EXCEEDS_SAVED")
		}
		if err := u.Track(ctx, "goal_entries", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `INSERT INTO goal_entries (id, user_id, goal_id, direction, amount, note, occurred_on)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			id, a.UserID, goalID, input.Direction, input.Amount, input.Note, date); err != nil {
			return fmt.Errorf("insert goal entry: %w", err)
		}
		item, err = get(ctx, u, a, goalID)
		return err
	})
	return item, undoID, isNew, err
}

// DeleteEntry removes one deposit or withdrawal, unless the goal would go below zero.
func (s *Service) DeleteEntry(ctx context.Context, a actor.Actor, id uuid.UUID) (*uuid.UUID, error) {
	return s.changes.Run(ctx, a, "goal_entry.delete", func(u *undo.Unit) error {
		entry, err := getEntry(ctx, u, a, id)
		if err != nil {
			return err
		}
		parent, err := get(ctx, u, a, entry.GoalID)
		if err != nil {
			return err
		}
		if entry.Direction == Deposit && entry.Amount > parent.Saved {
			return apperr.Invalid("amount", "EXCEEDS_SAVED")
		}
		if err := u.Track(ctx, "goal_entries", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `DELETE FROM goal_entries WHERE user_id = $1 AND id = $2`, a.UserID, id); err != nil {
			return fmt.Errorf("delete goal entry: %w", err)
		}
		return nil
	})
}
