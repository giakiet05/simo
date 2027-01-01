package recurring

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/events"
	"simo/server/internal/money"
	"simo/server/internal/opt"
	"simo/server/internal/postgres"
	"simo/server/internal/transaction"
	"simo/server/internal/undo"
	"simo/server/internal/wallet"
)

const upcomingDays = 30

// Rule is a repeating income or expense.
type Rule struct {
	ID            uuid.UUID     `json:"id"`
	Kind          string        `json:"kind"`
	Name          string        `json:"name"`
	Amount        money.Amount  `json:"amount"`
	CategoryID    *uuid.UUID    `json:"category_id"`
	CategoryName  *string       `json:"category_name"`
	CategoryIcon  *string       `json:"category_icon"`
	CategoryColor *string       `json:"category_color"`
	WalletID      *uuid.UUID    `json:"wallet_id"` // nil only while the user has no wallet
	WalletName    *string       `json:"wallet_name"`
	Schedule                    // frequency, every, weekdays, month_day
	NextRunOn     calendar.Date `json:"next_run_on"`
	RunTime       string        `json:"run_time"`
	IsActive      bool          `json:"is_active"`
}

// List is every rule with what is coming in the next 30 days.
type List struct {
	Items           []Rule       `json:"items"`
	Days            int          `json:"days"`
	UpcomingExpense money.Amount `json:"upcoming_expense"`
	UpcomingIncome  money.Amount `json:"upcoming_income"`
}

// New is the input of Create.
type New struct {
	ID         *uuid.UUID     `json:"id"`
	Kind       string         `json:"kind"`
	Name       string         `json:"name"`
	Amount     money.Amount   `json:"amount"`
	CategoryID *uuid.UUID     `json:"category_id"`
	WalletID   *uuid.UUID     `json:"wallet_id"`
	StartOn    *calendar.Date `json:"start_on"`
	RunTime    string         `json:"run_time"`
	Schedule
}

// Patch is a partial update. Changing any schedule field recalculates the next run.
type Patch struct {
	Kind       opt.Field[string]        `json:"kind"`
	Name       opt.Field[string]        `json:"name"`
	Amount     opt.Field[money.Amount]  `json:"amount"`
	CategoryID opt.Field[uuid.UUID]     `json:"category_id"`
	WalletID   opt.Field[uuid.UUID]     `json:"wallet_id"`
	Frequency  opt.Field[string]        `json:"frequency"`
	Every      opt.Field[int16]         `json:"every"`
	Weekdays   opt.Field[[]int16]       `json:"weekdays"`
	MonthDay   opt.Field[int16]         `json:"month_day"`
	StartOn    opt.Field[calendar.Date] `json:"start_on"`
	RunTime    opt.Field[string]        `json:"run_time"`
	IsActive   opt.Field[bool]          `json:"is_active"`
}

// PreviewInput is a schedule being edited.
type PreviewInput struct {
	StartOn *calendar.Date `json:"start_on"`
	Schedule
}

// Preview is what a schedule would do.
type Preview struct {
	NextRunOn calendar.Date   `json:"next_run_on"`
	Following []calendar.Date `json:"following"`
}

// Service implements recurring use cases.
type Service struct {
	pool      postgres.Pool
	changes   *undo.Manager
	publisher events.Publisher
}

// NewService creates the recurring service.
func NewService(pool postgres.Pool, changes *undo.Manager, publisher events.Publisher) *Service {
	return &Service{pool: pool, changes: changes, publisher: publisher}
}

const selectSQL = `SELECT r.id, r.kind, r.name, r.amount, r.category_id, c.name AS category_name, c.icon AS category_icon,
	c.color AS category_color, r.wallet_id, w.name AS wallet_name, r.frequency, r.every, r.weekdays, r.month_day,
	r.next_run_on, r.run_time, r.is_active
	FROM recurring_rules r LEFT JOIN categories c ON c.id = r.category_id LEFT JOIN wallets w ON w.id = r.wallet_id
	WHERE r.user_id = $1`

// All returns every rule, active ones first, soonest first.
func (s *Service) All(ctx context.Context, a actor.Actor) ([]Rule, error) {
	return postgres.All[Rule](ctx, s.pool, selectSQL+` ORDER BY r.is_active DESC, r.next_run_on, r.created_at`, a.UserID)
}

// List returns every rule and the totals of the next 30 days, today included.
func (s *Service) List(ctx context.Context, a actor.Actor) (List, error) {
	rules, err := s.All(ctx, a)
	if err != nil {
		return List{}, err
	}
	list := List{Items: rules, Days: upcomingDays}
	last := a.Today().AddDays(upcomingDays)
	for _, rule := range rules {
		if !rule.IsActive {
			continue
		}
		total := rule.Amount * money.Amount(len(rule.Between(rule.NextRunOn, last)))
		if rule.Kind == category.Expense {
			list.UpcomingExpense += total
		} else {
			list.UpcomingIncome += total
		}
	}
	return list, nil
}

// Get returns one rule.
func (s *Service) Get(ctx context.Context, a actor.Actor, id uuid.UUID) (Rule, error) {
	return get(ctx, s.pool, a, id)
}

func get(ctx context.Context, q postgres.Querier, a actor.Actor, id uuid.UUID) (Rule, error) {
	item, err := postgres.One[Rule](ctx, q, selectSQL+` AND r.id = $2`, a.UserID, id)
	if postgres.NotFound(err) {
		return item, apperr.Missing("The recurring rule")
	}
	return item, err
}

// validate checks a rule and the records it points at, and fills in a missing wallet.
func validate(ctx context.Context, u *undo.Unit, rule *Rule) error {
	var check apperr.Checker
	check.Require(rule.Kind == category.Income || rule.Kind == category.Expense, "kind", "INVALID")
	check.Text(rule.Name, "name", true, 100)
	check.Require(rule.Amount > 0 && rule.Amount <= money.Max, "amount", "OUT_OF_RANGE")
	check.Require(ValidRunTime(rule.RunTime), "run_time", "INVALID")
	rule.Schedule.check(&check)
	if err := check.Err(); err != nil {
		return err
	}
	if rule.CategoryID != nil {
		if err := category.Require(ctx, u, u.Actor.UserID, *rule.CategoryID, rule.Kind); err != nil {
			return err
		}
	}
	walletID, err := wallet.Choose(ctx, u, u.Actor.UserID, rule.WalletID)
	if err != nil {
		return err
	}
	rule.WalletID = walletID
	return nil
}

// firstRun checks the start date and returns the first run. A start in the past would
// create a pile of old transactions, so it is refused.
func firstRun(a actor.Actor, schedule Schedule, start calendar.Date) (calendar.Date, error) {
	if start.Before(a.Today()) {
		return start, apperr.Invalid("start_on", "IN_THE_PAST")
	}
	return schedule.First(start), nil
}

// Create adds a rule.
func (s *Service) Create(ctx context.Context, a actor.Actor, input New) (item Rule, undoID *uuid.UUID, isNew bool, err error) {
	start := a.Today()
	if input.StartOn != nil {
		start = *input.StartOn
	}
	input.Schedule.normalize(start)
	id := undo.NewID(input.ID)
	runTime := strings.TrimSpace(input.RunTime)
	if runTime == "" {
		runTime = DefaultRunTime
	}
	undoID, err = s.changes.Run(ctx, a, "recurring.create", func(u *undo.Unit) error {
		rule := Rule{
			Kind: input.Kind, Name: strings.TrimSpace(input.Name), Amount: input.Amount,
			CategoryID: input.CategoryID, WalletID: input.WalletID, Schedule: input.Schedule, RunTime: runTime,
		}
		existing, err := get(ctx, u, a, id)
		item, isNew, err = undo.Reuse(existing, err, existing.Name == rule.Name && existing.Amount == rule.Amount && existing.Kind == rule.Kind)
		if err != nil || !isNew {
			return err
		}
		if err := validate(ctx, u, &rule); err != nil {
			return err
		}
		if rule.NextRunOn, err = firstRun(a, rule.Schedule, start); err != nil {
			return err
		}
		if err := u.Track(ctx, "recurring_rules", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `INSERT INTO recurring_rules (id, user_id, kind, name, amount, category_id, wallet_id, frequency, every, weekdays, month_day, next_run_on, run_time)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
			id, a.UserID, rule.Kind, rule.Name, rule.Amount, rule.CategoryID, rule.WalletID,
			rule.Frequency, rule.Every, rule.Weekdays, rule.MonthDay, rule.NextRunOn, rule.RunTime); err != nil {
			return fmt.Errorf("insert recurring rule: %w", err)
		}
		item, err = get(ctx, u, a, id)
		return err
	})
	return item, undoID, isNew, err
}

// Update changes the given fields. A rule switched back on continues from today and
// never records the time it was off.
func (s *Service) Update(ctx context.Context, a actor.Actor, id uuid.UUID, patch Patch) (item Rule, undoID *uuid.UUID, err error) {
	undoID, err = s.changes.Run(ctx, a, "recurring.update", func(u *undo.Unit) error {
		item, err = get(ctx, u, a, id)
		if err != nil {
			return err
		}
		previous := item
		patch.Kind.Apply(&item.Kind)
		patch.Name.Apply(&item.Name)
		patch.Amount.Apply(&item.Amount)
		patch.RunTime.Apply(&item.RunTime)
		patch.IsActive.Apply(&item.IsActive)
		patch.CategoryID.ApplyNullable(&item.CategoryID)
		patch.WalletID.ApplyNullable(&item.WalletID)
		item.Name = strings.TrimSpace(item.Name)
		item.RunTime = strings.TrimSpace(item.RunTime)
		if item.RunTime == "" {
			item.RunTime = DefaultRunTime
		}
		if item.Kind != previous.Kind && !patch.CategoryID.Set {
			item.CategoryID = nil
		}
		if err := s.reschedule(a, &item, previous, patch); err != nil {
			return err
		}
		if err := validate(ctx, u, &item); err != nil {
			return err
		}
		if err := u.Track(ctx, "recurring_rules", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE recurring_rules SET kind = $3, name = $4, amount = $5, category_id = $6, wallet_id = $7,
			frequency = $8, every = $9, weekdays = $10, month_day = $11, next_run_on = $12, run_time = $13, is_active = $14, updated_at = now()
			WHERE user_id = $1 AND id = $2`,
			a.UserID, id, item.Kind, item.Name, item.Amount, item.CategoryID, item.WalletID,
			item.Frequency, item.Every, item.Weekdays, item.MonthDay, item.NextRunOn, item.RunTime, item.IsActive); err != nil {
			return fmt.Errorf("update recurring rule: %w", err)
		}
		item, err = get(ctx, u, a, id)
		return err
	})
	return item, undoID, err
}

// reschedule applies schedule changes to item and works out its next run.
func (s *Service) reschedule(a actor.Actor, item *Rule, previous Rule, patch Patch) error {
	patch.Frequency.Apply(&item.Frequency)
	patch.Every.Apply(&item.Every)
	if patch.Weekdays.Set {
		item.Weekdays = nil
		patch.Weekdays.Apply(&item.Weekdays)
	}
	patch.MonthDay.ApplyNullable(&item.MonthDay)
	// Fields of the old frequency would contradict the new one.
	if item.Frequency != previous.Frequency {
		if item.byMonth() && !patch.Weekdays.Set {
			item.Weekdays = nil
		}
		if !item.byMonth() && !patch.MonthDay.Set {
			item.MonthDay = nil
		}
	}
	changed := patch.Frequency.Set || patch.Every.Set || patch.Weekdays.Set || patch.MonthDay.Set || patch.StartOn.Value != nil
	if !changed {
		if item.IsActive && !previous.IsActive {
			item.NextRunOn = item.CatchUp(item.NextRunOn, a.Today())
		}
		return nil
	}
	start := item.NextRunOn
	if start.Before(a.Today()) {
		start = a.Today()
	}
	patch.StartOn.Apply(&start)
	item.Schedule.normalize(start)
	var check apperr.Checker
	item.Schedule.check(&check)
	if err := check.Err(); err != nil {
		return err
	}
	next, err := firstRun(a, item.Schedule, start)
	item.NextRunOn = next
	return err
}

// Delete removes a rule. Transactions it created stay.
func (s *Service) Delete(ctx context.Context, a actor.Actor, id uuid.UUID) (*uuid.UUID, error) {
	return s.changes.Run(ctx, a, "recurring.delete", func(u *undo.Unit) error {
		if _, err := get(ctx, u, a, id); err != nil {
			return err
		}
		if err := u.Track(ctx, "recurring_rules", id); err != nil {
			return err
		}
		if err := u.Unlink(ctx, "transactions", "recurring_rule_id", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `DELETE FROM recurring_rules WHERE user_id = $1 AND id = $2`, a.UserID, id); err != nil {
			return fmt.Errorf("delete recurring rule: %w", err)
		}
		return nil
	})
}

// Preview computes the next runs of a schedule without saving anything.
func (s *Service) Preview(_ context.Context, a actor.Actor, input PreviewInput) (Preview, error) {
	start := a.Today()
	if input.StartOn != nil {
		start = *input.StartOn
	}
	input.Schedule.normalize(start)
	var check apperr.Checker
	input.Schedule.check(&check)
	if err := check.Err(); err != nil {
		return Preview{}, err
	}
	next, err := firstRun(a, input.Schedule, start)
	if err != nil {
		return Preview{}, err
	}
	preview := Preview{NextRunOn: next}
	for range 3 {
		next = input.Next(next)
		preview.Following = append(preview.Following, next)
	}
	return preview, nil
}

// runNow is the body of POST /recurring-rules/:id/run.
type runNow struct {
	TransactionID *uuid.UUID `json:"transaction_id"`
}

// Run records the rule today and advances its schedule when today is in the same period as next_run_on.
func (s *Service) Run(ctx context.Context, a actor.Actor, id uuid.UUID, input runNow) (transaction.Transaction, *uuid.UUID, bool, error) {
	return s.RunNow(ctx, a, id, input.TransactionID)
}

// RunNow records the rule today. transactionID makes retries safe and may be nil.
// If the active rule's next_run_on falls in the same schedule period as today, it advances
// by one step so the rule does not run twice in the same period.
func (s *Service) RunNow(ctx context.Context, a actor.Actor, id uuid.UUID, transactionID *uuid.UUID) (item transaction.Transaction, undoID *uuid.UUID, isNew bool, err error) {
	undoID, err = s.changes.Run(ctx, a, "recurring.run", func(u *undo.Unit) error {
		rule, err := get(ctx, u, a, id)
		if err != nil {
			return err
		}
		item, isNew, err = transaction.Insert(ctx, u, transaction.New{
			ID: transactionID, Kind: rule.Kind, Amount: rule.Amount, Note: Note(rule.Name),
			WalletID: rule.WalletID, CategoryID: rule.CategoryID, RecurringRuleID: &rule.ID,
		})
		if err != nil || !isNew || !rule.IsActive {
			return err
		}
		next := rule.NextAfterManualRun(rule.NextRunOn, a.Today())
		if next == rule.NextRunOn {
			return nil
		}
		if err := u.Track(ctx, "recurring_rules", id); err != nil {
			return err
		}
		if _, err := u.Exec(ctx, `UPDATE recurring_rules SET next_run_on = $3, updated_at = now() WHERE user_id = $1 AND id = $2`,
			a.UserID, id, next); err != nil {
			return fmt.Errorf("advance recurring rule: %w", err)
		}
		return nil
	})
	return item, undoID, isNew, err
}
