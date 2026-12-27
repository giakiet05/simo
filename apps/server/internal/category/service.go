// Package category manages categories, their order and their monthly limits.
package category

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/look"
	"simo/server/internal/money"
	"simo/server/internal/opt"
	"simo/server/internal/postgres"
	"simo/server/internal/undo"
)

// Kinds of categories and transactions.
const (
	Income  = "income"
	Expense = "expense"
)

// Category is a group of transactions with its figures for one month. Total is the
// money spent, or received for income categories.
type Category struct {
	ID        uuid.UUID     `json:"id"`
	Kind      string        `json:"kind"`
	Name      string        `json:"name"`
	Icon      string        `json:"icon"`
	Color     string        `json:"color"`
	SortOrder int           `json:"sort_order"`
	Total     money.Amount  `json:"total"`
	Count     int           `json:"count"`
	Limit     *money.Amount `json:"limit"`
	Left      *money.Amount `json:"left" db:"-"`
}

// Limit is the monthly limit of a category and the month it starts to apply.
type Limit struct {
	Amount         *money.Amount  `json:"amount"`
	EffectiveMonth calendar.Month `json:"effective_month"`
}

// NewCategory is the input of Create.
type NewCategory struct {
	ID    *uuid.UUID    `json:"id"`
	Kind  string        `json:"kind"`
	Name  string        `json:"name"`
	Icon  string        `json:"icon"`
	Color string        `json:"color"`
	Limit *money.Amount `json:"limit"`
}

// Patch is a partial update. The kind of a category never changes.
type Patch struct {
	Name      opt.Field[string]       `json:"name"`
	Icon      opt.Field[string]       `json:"icon"`
	Color     opt.Field[string]       `json:"color"`
	SortOrder opt.Field[int]          `json:"sort_order"`
	Limit     opt.Field[money.Amount] `json:"limit"`
}

// Order is the input of Reorder: every category of one kind in the wanted order.
type Order struct {
	Kind string      `json:"kind"`
	IDs  []uuid.UUID `json:"ids"`
}

// Service implements category use cases.
type Service struct {
	pool    postgres.Pool
	changes *undo.Manager
}

// NewService creates the category service.
func NewService(pool postgres.Pool, changes *undo.Manager) *Service {
	return &Service{pool: pool, changes: changes}
}

// defaults are the categories of a new account.
var defaults = []struct{ kind, name, icon, color string }{
	{Expense, "Ăn uống", "food", "#E0531A"},
	{Expense, "Đi lại", "car", "#2469D6"},
	{Expense, "Mua sắm", "bag", "#D22F74"},
	{Expense, "Hóa đơn", "bill", "#0E8294"},
	{Expense, "Giải trí", "film", "#7A45D1"},
	{Expense, "Nhà ở", "house", "#3F58C9"},
	{Expense, "Sức khỏe", "heart", "#1F9254"},
	{Income, "Lương", "money", "#0B7F6F"},
	{Income, "Thưởng", "gift", "#D22F74"},
}

// Seed inserts the default categories of a new account.
func (s *Service) Seed(ctx context.Context, q postgres.Querier, userID uuid.UUID) error {
	for index, item := range defaults {
		if _, err := q.Exec(ctx, `INSERT INTO categories (user_id, kind, name, icon, color, sort_order) VALUES ($1, $2, $3, $4, $5, $6)`,
			userID, item.kind, item.name, item.icon, item.color, index); err != nil {
			return fmt.Errorf("seed categories: %w", err)
		}
	}
	return nil
}

// Require checks that a category exists for the user and has the given kind.
func Require(ctx context.Context, q postgres.Querier, userID, id uuid.UUID, kind string) error {
	found, err := postgres.Scalar[string](ctx, q, `SELECT kind FROM categories WHERE user_id = $1 AND id = $2`, userID, id)
	if postgres.NotFound(err) {
		return apperr.Invalid("category_id", "NOT_FOUND")
	}
	if err != nil {
		return err
	}
	if found != kind {
		return apperr.Invalid("category_id", "WRONG_KIND")
	}
	return nil
}

// selectSQL reads categories with month figures. $1 user, $2 first day of the month,
// $3 last day.
const selectSQL = `
SELECT c.id, c.kind, c.name, c.icon, c.color, c.sort_order,
       COALESCE(t.total, 0) AS total, COALESCE(t.count, 0) AS count, l.amount AS "limit"
FROM categories c
LEFT JOIN (
    SELECT category_id, sum(amount) AS total, count(*) AS count FROM transactions
    WHERE user_id = $1 AND occurred_on BETWEEN $2 AND $3 GROUP BY category_id
) t ON t.category_id = c.id
LEFT JOIN LATERAL (
    SELECT amount FROM category_limits WHERE category_id = c.id AND effective_month <= $2
    ORDER BY effective_month DESC LIMIT 1
) l ON TRUE
WHERE c.user_id = $1`

// List returns every category with its figures for a month.
func (s *Service) List(ctx context.Context, a actor.Actor, month calendar.Month) ([]Category, error) {
	items, err := postgres.All[Category](ctx, s.pool, selectSQL+` ORDER BY c.kind, c.sort_order, c.created_at`,
		a.UserID, month.First(), month.Last())
	for index := range items {
		items[index].setLeft()
	}
	return items, err
}

// Get returns one category with its figures for a month.
func (s *Service) Get(ctx context.Context, a actor.Actor, id uuid.UUID, month calendar.Month) (Category, error) {
	return get(ctx, s.pool, a, id, month)
}

func get(ctx context.Context, q postgres.Querier, a actor.Actor, id uuid.UUID, month calendar.Month) (Category, error) {
	item, err := postgres.One[Category](ctx, q, selectSQL+` AND c.id = $4`, a.UserID, month.First(), month.Last(), id)
	if postgres.NotFound(err) {
		return item, apperr.Missing("The category")
	}
	item.setLeft()
	return item, err
}

// setLeft computes what remains of the limit. It is negative when overspent.
func (c *Category) setLeft() {
	if c.Limit != nil {
		left := *c.Limit - c.Total
		c.Left = &left
	}
}

// Create adds a category. Sending the same id and content again returns the
// existing one with isNew false.
func (s *Service) Create(ctx context.Context, a actor.Actor, input NewCategory) (item Category, undoID *uuid.UUID, isNew bool, err error) {
	input.Name = strings.TrimSpace(input.Name)
	var check apperr.Checker
	check.Require(input.Kind == Income || input.Kind == Expense, "kind", "INVALID")
	check.Text(input.Name, "name", true, 60)
	look.Check(&check, input.Icon, input.Color)
	checkLimit(&check, input.Limit)
	check.Require(input.Limit == nil || input.Kind == Expense, "limit", "EXPENSE_ONLY")
	if err := check.Err(); err != nil {
		return item, nil, false, err
	}
	id := undo.NewID(input.ID)
	month := a.Today().Month()
	undoID, err = s.changes.Run(ctx, a, "category.create", func(u *undo.Unit) error {
		existing, err := get(ctx, u, a, id, month)
		item, isNew, err = undo.Reuse(existing, err,
			existing.Kind == input.Kind && existing.Name == input.Name)
		if err != nil || !isNew {
			return err
		}
		if err := u.Track(ctx, "categories", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `INSERT INTO categories (id, user_id, kind, name, icon, color, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6, (SELECT COALESCE(max(sort_order), -1) + 1 FROM categories WHERE user_id = $2))`,
			id, a.UserID, input.Kind, input.Name, input.Icon, input.Color); err != nil {
			return fmt.Errorf("insert category: %w", err)
		}
		if input.Limit != nil {
			if err := setLimit(ctx, u, id, input.Limit); err != nil {
				return err
			}
		}
		item, err = get(ctx, u, a, id, month)
		return err
	})
	return item, undoID, isNew, err
}

// Update changes the given fields. A limit applies from the current month on.
func (s *Service) Update(ctx context.Context, a actor.Actor, id uuid.UUID, patch Patch) (item Category, undoID *uuid.UUID, err error) {
	month := a.Today().Month()
	undoID, err = s.changes.Run(ctx, a, "category.update", func(u *undo.Unit) error {
		item, err = get(ctx, u, a, id, month)
		if err != nil {
			return err
		}
		patch.Name.Apply(&item.Name)
		patch.Icon.Apply(&item.Icon)
		patch.Color.Apply(&item.Color)
		patch.SortOrder.Apply(&item.SortOrder)
		item.Name = strings.TrimSpace(item.Name)
		var check apperr.Checker
		check.Text(item.Name, "name", true, 60)
		look.Check(&check, item.Icon, item.Color)
		checkLimit(&check, patch.Limit.Value)
		check.Require(!patch.Limit.Set || item.Kind == Expense, "limit", "EXPENSE_ONLY")
		if err := check.Err(); err != nil {
			return err
		}
		if err := u.Track(ctx, "categories", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE categories SET name = $3, icon = $4, color = $5, sort_order = $6, updated_at = now()
			WHERE user_id = $1 AND id = $2 AND (name, icon, color, sort_order) IS DISTINCT FROM ($3, $4, $5, $6)`,
			a.UserID, id, item.Name, item.Icon, item.Color, item.SortOrder); err != nil {
			return fmt.Errorf("update category: %w", err)
		}
		if patch.Limit.Set {
			if err := setLimit(ctx, u, id, patch.Limit.Value); err != nil {
				return err
			}
		}
		item, err = get(ctx, u, a, id, month)
		return err
	})
	return item, undoID, err
}

// Reorder stores the order in which categories of one kind are listed and offered.
// The ids must be all of them, so a list loaded before another change is refused.
func (s *Service) Reorder(ctx context.Context, a actor.Actor, input Order) ([]Category, *uuid.UUID, error) {
	if input.Kind != Income && input.Kind != Expense {
		return nil, nil, apperr.Invalid("kind", "INVALID")
	}
	undoID, err := s.changes.Run(ctx, a, "category.reorder", func(u *undo.Unit) error {
		known, err := postgres.Column[uuid.UUID](ctx, u, `SELECT id FROM categories WHERE user_id = $1 AND kind = $2`, a.UserID, input.Kind)
		if err != nil {
			return err
		}
		if !sameIDs(known, input.IDs) {
			return apperr.Invalid("ids", "INCOMPLETE")
		}
		if err := u.Track(ctx, "categories", known...); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE categories c SET sort_order = o.position - 1, updated_at = now()
			FROM unnest($2::uuid[]) WITH ORDINALITY AS o (id, position)
			WHERE c.user_id = $1 AND c.id = o.id AND c.sort_order <> o.position - 1`, a.UserID, input.IDs); err != nil {
			return fmt.Errorf("reorder categories: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	items, err := s.List(ctx, a, a.Today().Month())
	return items, undoID, err
}

// sameIDs reports whether two lists hold the same ids, each once, in any order.
func sameIDs(left, right []uuid.UUID) bool {
	seen := make(map[uuid.UUID]bool, len(left))
	for _, id := range left {
		seen[id] = true
	}
	for _, id := range right {
		if !seen[id] {
			return false
		}
		delete(seen, id)
	}
	return len(seen) == 0
}

// Delete removes a category. Its transactions stay and become uncategorized.
func (s *Service) Delete(ctx context.Context, a actor.Actor, id uuid.UUID) (*uuid.UUID, error) {
	return s.changes.Run(ctx, a, "category.delete", func(u *undo.Unit) error {
		if _, err := get(ctx, u, a, id, a.Today().Month()); err != nil {
			return err
		}
		if err := u.Track(ctx, "categories", id); err != nil {
			return err
		}
		months, err := postgres.Column[calendar.Date](ctx, u,
			`SELECT effective_month FROM category_limits WHERE user_id = $1 AND category_id = $2`, a.UserID, id)
		if err != nil {
			return err
		}
		for _, month := range months {
			if err := u.TrackKey(ctx, "category_limits", id.String(), month.String()); err != nil {
				return err
			}
		}
		for _, table := range []string{"transactions", "recurring_rules", "quick_entries"} {
			if err := u.Unlink(ctx, table, "category_id", id); err != nil {
				return err
			}
		}
		if _, err := u.Exec(ctx, `DELETE FROM categories WHERE user_id = $1 AND id = $2`, a.UserID, id); err != nil {
			return fmt.Errorf("delete category: %w", err)
		}
		return nil
	})
}

// CategoryLimit pairs an expense category id with the monthly limit to set.
type CategoryLimit struct {
	CategoryID uuid.UUID    `json:"category_id"`
	Limit      money.Amount `json:"limit"`
}

// SetLimit sets or removes the monthly limit of an expense category from the current
// month on. Past months keep the limit they had.
func (s *Service) SetLimit(ctx context.Context, a actor.Actor, id uuid.UUID, amount *money.Amount) (Limit, *uuid.UUID, error) {
	_, undoID, err := s.Update(ctx, a, id, Patch{Limit: opt.Field[money.Amount]{Set: true, Value: amount}})
	return Limit{Amount: amount, EffectiveMonth: a.Today().Month()}, undoID, err
}

// SetLimits sets monthly limits for multiple expense categories in one atomic undoable batch.
func (s *Service) SetLimits(ctx context.Context, a actor.Actor, items []CategoryLimit) (*uuid.UUID, error) {
	if len(items) == 0 {
		return nil, apperr.Invalid("items", "REQUIRED")
	}
	var check apperr.Checker
	for _, item := range items {
		amt := item.Limit
		checkLimit(&check, &amt)
	}
	if err := check.Err(); err != nil {
		return nil, err
	}
	return s.changes.Run(ctx, a, "category.set_limits", func(u *undo.Unit) error {
		for _, item := range items {
			if err := Require(ctx, u, a.UserID, item.CategoryID, Expense); err != nil {
				return err
			}
			amt := item.Limit
			if err := setLimit(ctx, u, item.CategoryID, &amt); err != nil {
				return err
			}
		}
		return nil
	})
}

func setLimit(ctx context.Context, u *undo.Unit, id uuid.UUID, amount *money.Amount) error {
	month := u.Actor.Today().Month()
	if err := u.TrackKey(ctx, "category_limits", id.String(), month.First().String()); err != nil {
		return err
	}
	if _, err := u.Exec(ctx, `INSERT INTO category_limits (user_id, category_id, effective_month, amount) VALUES ($1, $2, $3, $4)
		ON CONFLICT (category_id, effective_month) DO UPDATE SET amount = EXCLUDED.amount, updated_at = now()`,
		u.Actor.UserID, id, month, amount); err != nil {
		return fmt.Errorf("set category limit: %w", err)
	}
	return nil
}

// checkLimit accepts no limit or a positive one.
func checkLimit(check *apperr.Checker, amount *money.Amount) {
	check.Require(amount == nil || (*amount > 0 && *amount <= money.Max), "limit", "OUT_OF_RANGE")
}
