// Package legacy copies accounts from the old Simo app, out of its server database or a
// JSON backup file. It runs once per account, from cmd/import-legacy, and is not part of
// the server.
package legacy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"simo/server/internal/calendar"
	"simo/server/internal/money"
	"simo/server/internal/postgres"
	"simo/server/internal/undo"
)

const (
	// Shown for money of wallets that no longer existed in the old app.
	deletedWalletName = "Ví đã xóa"
	// Hidden person that holds old loan payments whose debt no longer exists.
	unknownPersonName = "Vay nợ cũ"
	openingNote       = "Số dư từ app cũ"
	feeNote           = "Phí chuyển tiền"

	defaultColor = "#0E8294"
)

// Report says what was copied for one account and what needs a look.
type Report struct {
	Email    string
	Skipped  string // why nothing was copied, or empty
	Counts   map[string]int
	Warnings []string
}

func (r *Report) warn(format string, values ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, values...))
}

// errDryRun rolls back a trial run after every check has passed.
var errDryRun = errors.New("dry run")

// Import copies accounts from the old database, each in its own transaction.
//
// email limits it to one account. Without commit everything is written, checked and then
// rolled back. An account that already has a wallet in the new database is left alone, so
// running it again never duplicates data. It fails when a wallet balance would change.
func Import(ctx context.Context, source, target postgres.Pool, email, timezone string, commit bool) ([]Report, error) {
	users, err := postgres.All[oldUser](ctx, source, usersSQL, email)
	if err != nil {
		return nil, fmt.Errorf("read old users: %w", err)
	}
	reports := []Report{}
	for _, user := range users {
		report, err := importOne(ctx, target, user, timezone, commit, func() (oldData, error) { return read(ctx, source, user.ID, timezone) })
		if err != nil {
			return reports, err
		}
		reports = append(reports, report)
	}
	return reports, nil
}

// importOne copies one account in its own transaction. load returns its old data.
func importOne(ctx context.Context, target postgres.Pool, user oldUser, timezone string, commit bool, load func() (oldData, error)) (Report, error) {
	report := Report{Email: user.Email, Counts: map[string]int{}}
	err := postgres.InTx(ctx, target, func(tx pgx.Tx) error {
		data, err := load()
		if err != nil {
			return fmt.Errorf("read old data: %w", err)
		}
		w := writer{ctx: ctx, tx: tx, timezone: timezone, user: user, data: data, report: &report}
		if err := w.run(); err != nil {
			return err
		}
		if !commit {
			return errDryRun
		}
		return nil
	})
	if err != nil && !errors.Is(err, errDryRun) {
		return report, fmt.Errorf("%s was not changed: %w", user.Email, err)
	}
	return report, nil
}

// writer copies one account inside one transaction.
type writer struct {
	ctx      context.Context
	tx       pgx.Tx
	timezone string
	user     oldUser
	data     oldData
	report   *Report

	id            uuid.UUID
	wallets       map[uuid.UUID]bool
	deletedWallet uuid.UUID
	categories    map[string]category
	rules         map[uuid.UUID]bool
}

// category is where the transactions of an old category go.
type category struct {
	id   uuid.UUID
	kind string
}

func (w *writer) run() error {
	ready, err := w.account()
	if err != nil || !ready {
		return err
	}
	for _, step := range []func() error{
		w.copyWallets, w.copyCategories, w.copyLimits, w.copyRules, w.copyMoney, w.copyGoals, w.check, w.checkTotals,
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// insert writes one row and counts it under the table name.
func (w *writer) insert(table string, columns string, values ...any) error {
	marks := make([]string, len(values))
	for index := range values {
		marks[index] = "$" + strconv.Itoa(index+1)
	}
	statement := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", table, columns, strings.Join(marks, ", "))
	if _, err := w.tx.Exec(w.ctx, statement, values...); err != nil {
		return fmt.Errorf("write %s: %w", table, err)
	}
	w.report.Counts[table]++
	return nil
}

// account finds or creates the user. It returns false when the account must be left alone.
func (w *writer) account() (bool, error) {
	if w.user.GoogleID == nil || *w.user.GoogleID == "" {
		w.report.Skipped = "no Google account"
		return false, nil
	}
	currency := strings.ToUpper(w.user.Currency)
	if len(currency) != 3 {
		currency = "VND"
	}
	language, theme := w.user.Language, w.user.Theme
	if language != "en" {
		language = "vi"
	}
	if theme != "light" && theme != "dark" {
		theme = "system"
	}
	id, err := postgres.Scalar[uuid.UUID](w.ctx, w.tx, `
		INSERT INTO users (google_sub, email, display_name, avatar_url, timezone, language, theme, currency, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (google_sub) DO UPDATE SET timezone = EXCLUDED.timezone, language = EXCLUDED.language,
			theme = EXCLUDED.theme, currency = EXCLUDED.currency
		WHERE NOT EXISTS (SELECT 1 FROM wallets WHERE user_id = users.id)
		RETURNING id`,
		*w.user.GoogleID, w.user.Email, w.user.Name, w.user.Avatar, w.timezone, language, theme, currency, w.user.CreatedAt)
	if postgres.NotFound(err) {
		w.report.Skipped = "already has wallets in the new app"
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("create user: %w", err)
	}
	w.id = id
	// Without wallets there is no money yet, so only starter data is replaced.
	for _, table := range []string{"quick_entries", "recurring_rules", "categories"} {
		if _, err := w.tx.Exec(w.ctx, "DELETE FROM "+table+" WHERE user_id = $1", id); err != nil {
			return false, fmt.Errorf("clear %s: %w", table, err)
		}
	}
	return true, nil
}

// name trims a required name, which was not checked in the old app.
func name(text string) string {
	if text = strings.TrimSpace(text); text == "" {
		return "Không tên"
	}
	return text
}

func (w *writer) copyWallets() error {
	w.wallets = map[uuid.UUID]bool{}
	for index, old := range w.data.wallets {
		w.wallets[old.ID] = true
		// The old rows come with the default wallet first; exactly one becomes the default.
		if err := w.insert("wallets",
			"id, user_id, name, icon, color, initial_balance, is_default, exclude_from_total, sort_order, created_at",
			old.ID, w.id, name(old.Name), icon(old.Icon, "wallet"), color(old.Color, defaultColor), old.Initial, index == 0,
			old.Excluded, index, old.CreatedAt); err != nil {
			return err
		}
	}
	return nil
}

// wallet returns the wallet of a money record. Money of removed wallets goes to one hidden wallet.
func (w *writer) wallet(old *uuid.UUID) (uuid.UUID, error) {
	if old != nil && w.wallets[*old] {
		return *old, nil
	}
	if w.deletedWallet == uuid.Nil {
		w.deletedWallet = uuid.Must(uuid.NewV7())
		if err := w.insert("wallets", "id, user_id, name, icon, color, exclude_from_total, sort_order, archived_at",
			w.deletedWallet, w.id, deletedWalletName, "wallet", "#5F6C78", true, len(w.wallets), time.Now()); err != nil {
			return uuid.Nil, err
		}
		w.report.warn("money of deleted wallets is kept in the hidden wallet %q", deletedWalletName)
	}
	return w.deletedWallet, nil
}

func (w *writer) copyCategories() error {
	w.categories = map[string]category{}
	byName := map[string]category{}
	for index, old := range w.data.categories {
		key := old.Kind + "/" + strings.ToLower(name(old.Name))
		if same, ok := byName[key]; ok {
			w.categories[old.ID] = same
			w.report.warn("categories named %q were merged", old.Name)
			continue
		}
		created := category{id: uuid.Must(uuid.NewV7()), kind: old.Kind}
		byName[key], w.categories[old.ID] = created, created
		if err := w.insert("categories", "id, user_id, kind, name, icon, color, sort_order, created_at",
			created.id, w.id, old.Kind, name(old.Name), icon(old.Icon, "tag"), color(old.Color, defaultColor), index, old.CreatedAt); err != nil {
			return err
		}
	}
	return nil
}

// category returns the category of a record, or nil when it is gone or of the other kind.
func (w *writer) category(old *string, kind string) *uuid.UUID {
	if old == nil {
		return nil
	}
	if found, ok := w.categories[*old]; ok && found.kind == kind {
		return &found.id
	}
	return nil
}

// change is a limit from a month on. A nil amount removes it.
type change struct {
	month  calendar.Month
	amount *money.Amount
}

// changes keeps the months in which a value differs from the month before.
func changes(rows []oldLimit) []change {
	var result []change
	last := money.Amount(0)
	for _, row := range rows {
		amount := max(row.Amount, 0)
		if amount == last {
			continue
		}
		item := change{month: calendar.NewMonth(row.Year, time.Month(row.Month))}
		if amount > 0 {
			item.amount = &amount
		}
		result = append(result, item)
		last = amount
	}
	return result
}

// always is a value that applied in every month of the old app.
func (w *writer) always(amount money.Amount) []change {
	if amount <= 0 {
		return nil
	}
	first := calendar.DateOf(w.user.CreatedAt)
	if len(w.data.transactions) > 0 && w.data.transactions[0].Day.Before(first) {
		first = w.data.transactions[0].Day
	}
	return []change{{month: first.Month(), amount: &amount}}
}

func (w *writer) copyLimits() error {
	monthly := map[string][]oldLimit{}
	for _, row := range w.data.limits {
		monthly[row.CategoryID] = append(monthly[row.CategoryID], row)
	}
	done := map[uuid.UUID]bool{}
	for _, old := range w.data.categories {
		target := w.categories[old.ID]
		if target.kind != "expense" || done[target.id] {
			continue
		}
		items := changes(monthly[old.ID])
		if len(monthly[old.ID]) == 0 {
			items = w.always(old.Limit)
		}
		for _, item := range items {
			done[target.id] = true
			if err := w.insert("category_limits", "user_id, category_id, effective_month, amount",
				w.id, target.id, item.month, item.amount); err != nil {
				return err
			}
		}
	}
	return nil
}

var frequencies = map[string]string{
	"daily": "day", "weekly": "week", "monthly": "month", "yearly": "year",
	"day": "day", "week": "week", "month": "month", "year": "year",
}

// weekdays reads the ISO weekdays of an old rule.
func weekdays(old oldRule) []int16 {
	var days []int16
	for part := range strings.SplitSeq(old.DaysOfWeek, ",") {
		if day, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && day >= 1 && day <= 7 {
			days = append(days, int16(day))
		}
	}
	if len(days) == 0 && old.Frequency == "weekly" && old.DayOfWeek != nil {
		// The first versions counted from Sunday as 0.
		days = append(days, int16((*old.DayOfWeek%7+6)%7+1))
	}
	slices.Sort(days)
	return slices.Compact(days)
}

func (w *writer) copyRules() error {
	w.rules = map[uuid.UUID]bool{}
	// A rule without a wallet used the default one, which comes first.
	var fallback *uuid.UUID
	if len(w.data.wallets) > 0 {
		fallback = &w.data.wallets[0].ID
	}
	for _, old := range w.data.rules {
		frequency, ok := frequencies[old.Frequency]
		if !ok || old.Amount <= 0 || (old.Kind != "income" && old.Kind != "expense") {
			w.report.warn("recurring rule %q was not copied", old.Name)
			continue
		}
		var days []int16
		var monthDay *int
		if frequency == "day" || frequency == "week" {
			days = weekdays(old)
			if len(days) == 0 && frequency == "week" {
				days = []int16{int16(old.NextRun.ISOWeekday())}
			}
		} else {
			monthDay = old.DayOfMonth
			if monthDay == nil || *monthDay < 1 || *monthDay > 31 {
				monthDay = new(old.NextRun.Day())
			}
		}
		walletID := fallback
		if old.WalletID != nil && w.wallets[*old.WalletID] {
			walletID = old.WalletID
		}
		w.rules[old.ID] = true
		if err := w.insert("recurring_rules",
			"id, user_id, kind, name, amount, category_id, wallet_id, frequency, every, weekdays, month_day, next_run_on, is_active, created_at",
			old.ID, w.id, old.Kind, name(old.Name), old.Amount, w.category(old.CategoryID, old.Kind), walletID, frequency,
			min(max(old.Every, 1), 365), days, monthDay, old.NextRun, old.IsActive, old.CreatedAt); err != nil {
			return err
		}
	}
	return nil
}

// copyMoney copies transactions, transfers and debts.
func (w *writer) copyMoney() error {
	var loans []oldTransaction
	for _, old := range w.data.transactions {
		if old.Amount == 0 {
			w.report.warn("a transaction of 0 on %s was not copied", old.Day)
			continue
		}
		if old.CategoryID != nil && strings.HasPrefix(*old.CategoryID, "sys_loan") {
			loans = append(loans, old)
			continue
		}
		walletID, err := w.wallet(old.WalletID)
		if err != nil {
			return err
		}
		kind := old.Kind
		if old.Amount < 0 {
			// The same effect on the wallet with a positive amount.
			kind = map[string]string{"income": "expense"}[old.Kind]
			if kind == "" {
				kind = "income"
			}
		}
		ruleID := old.RuleID
		if ruleID != nil && !w.rules[*ruleID] {
			ruleID = nil
		}
		if err := w.insert("transactions",
			"id, user_id, kind, amount, formula, note, wallet_id, category_id, occurred_on, recurring_rule_id, created_at",
			old.ID, w.id, kind, old.Amount.Abs(), old.Formula, strings.TrimSpace(old.Note), walletID, w.category(old.CategoryID, kind),
			old.Day, ruleID, old.CreatedAt); err != nil {
			return err
		}
	}
	for _, old := range w.data.transfers {
		from, err := w.wallet(&old.FromID)
		if err != nil {
			return err
		}
		to, err := w.wallet(&old.ToID)
		if err != nil {
			return err
		}
		if from == to || old.Amount <= 0 {
			w.report.warn("a transfer of %s on %s was not copied", old.Amount, old.Day)
			continue
		}
		if err := w.insert("wallet_transfers", "id, user_id, from_wallet_id, to_wallet_id, amount, note, occurred_on, created_at",
			old.ID, w.id, from, to, old.Amount, strings.TrimSpace(old.Note), old.Day, old.CreatedAt); err != nil {
			return err
		}
		if old.Fee <= 0 {
			continue
		}
		// The new app has no transfer fees; the money did leave the wallet, so it is spending.
		if err := w.insert("transactions", "user_id, kind, amount, note, wallet_id, occurred_on, created_at",
			w.id, "expense", old.Fee, feeNote, from, old.Day, old.CreatedAt); err != nil {
			return err
		}
	}
	return w.copyDebts(loans)
}

// gave tells whether an old loan type means that the user handed out money.
func gave(kind string) bool {
	return slices.Contains([]string{"lend", "lent", "repay", "repayment_paid"}, kind)
}

func direction(gave bool) string {
	if gave {
		return "gave"
	}
	return "received"
}

// copyDebts merges the two halves of every old loan payment: the entry in the debt book,
// which has no wallet, and the transaction, which has no person.
func (w *writer) copyDebts(payments []oldTransaction) error {
	people := map[string]uuid.UUID{}
	person := func(text string, day time.Time, archived *time.Time) (uuid.UUID, error) {
		key := strings.ToLower(name(text))
		if id, ok := people[key]; ok {
			return id, nil
		}
		id := uuid.Must(uuid.NewV7())
		people[key] = id
		return id, w.insert("debt_people", "id, user_id, name, archived_at, created_at", id, w.id, name(text), archived, day)
	}
	entry := func(id, personID uuid.UUID, gave bool, amount money.Amount, walletID *uuid.UUID, note string, day calendar.Date, at time.Time) error {
		return w.insert("debt_entries", "id, user_id, person_id, direction, amount, wallet_id, note, occurred_on, created_at",
			id, w.id, personID, direction(gave), amount, walletID, strings.TrimSpace(note), day, at)
	}
	entries := map[uuid.UUID][]oldLoanEntry{}
	for _, old := range w.data.loanEntries {
		entries[old.LoanID] = append(entries[old.LoanID], old)
	}
	for _, loan := range w.data.loans {
		personID, err := person(loan.Name, loan.CreatedAt, nil)
		if err != nil {
			return err
		}
		net := money.Amount(0)
		for _, old := range entries[loan.ID] {
			if old.Amount <= 0 {
				continue
			}
			var walletID *uuid.UUID
			if index := match(payments, old, loan.Name); index >= 0 {
				id, err := w.wallet(payments[index].WalletID)
				if err != nil {
					return err
				}
				walletID = &id
				payments = slices.Delete(payments, index, index+1)
			}
			if err := entry(old.ID, personID, gave(old.Kind), old.Amount, walletID, old.Note, old.Day, old.CreatedAt); err != nil {
				return err
			}
			if gave(old.Kind) {
				net += old.Amount
			} else {
				net -= old.Amount
			}
		}
		remaining := loan.Remaining
		if !gave(loan.Kind) {
			remaining = -remaining
		}
		switch {
		case len(entries[loan.ID]) == 0 && remaining != 0:
			if err := entry(uuid.Must(uuid.NewV7()), personID, remaining > 0, remaining.Abs(), nil, openingNote, loan.Day, loan.CreatedAt); err != nil {
				return err
			}
		case net != remaining:
			w.report.warn("debt of %q: the history gives %s, the old app showed %s; the history is used", loan.Name, net, remaining)
		}
	}
	if len(payments) == 0 {
		return nil
	}
	// The person was deleted but the money did move, so the wallet balance needs these.
	now := time.Now()
	personID, err := person(unknownPersonName, now, &now)
	if err != nil {
		return err
	}
	w.report.warn("%d loan payments have no debt any more; they stay in the wallets only", len(payments))
	for _, old := range payments {
		walletID, err := w.wallet(old.WalletID)
		if err != nil {
			return err
		}
		out := (old.Kind == "expense") == (old.Amount > 0)
		if err := entry(old.ID, personID, out, old.Amount.Abs(), &walletID, old.Note, old.Day, old.CreatedAt); err != nil {
			return err
		}
	}
	return nil
}

// match finds the transaction written together with a debt entry: same direction and
// amount, at most one day apart. The old app stored no link, so the person's name in the
// note decides between equal candidates. It returns -1 when there is none.
func match(payments []oldTransaction, entry oldLoanEntry, person string) int {
	best, bestScore := -1, -1
	for index, payment := range payments {
		apart := payment.Day.DaysSince(entry.Day)
		if payment.Amount != entry.Amount || (payment.Kind == "expense") != gave(entry.Kind) || apart < -1 || apart > 1 {
			continue
		}
		score := 0
		if strings.Contains(strings.ToLower(payment.Note), strings.ToLower(strings.TrimSpace(person))) {
			score += 2
		}
		if apart == 0 {
			score++
		}
		if score > bestScore {
			best, bestScore = index, score
		}
	}
	return best
}

func (w *writer) copyGoals() error {
	entries := map[uuid.UUID][]oldGoalEntry{}
	for _, old := range w.data.goalEntries {
		entries[old.GoalID] = append(entries[old.GoalID], old)
	}
	for _, goal := range w.data.goals {
		if goal.Target <= 0 {
			w.report.warn("goal %q has no target and was not copied", goal.Name)
			continue
		}
		if err := w.insert("goals", "id, user_id, name, icon, color, target_amount, target_date, note, created_at",
			goal.ID, w.id, name(goal.Name), icon(goal.Icon, "coin"), color(goal.Color, defaultColor), goal.Target, goal.TargetDate,
			strings.TrimSpace(goal.Note), goal.CreatedAt); err != nil {
			return err
		}
		add := func(id uuid.UUID, amount money.Amount, note string, day calendar.Date, at time.Time) error {
			direction := "deposit"
			if amount < 0 {
				direction = "withdraw"
			}
			return w.insert("goal_entries", "id, user_id, goal_id, direction, amount, note, occurred_on, created_at",
				id, w.id, goal.ID, direction, amount.Abs(), strings.TrimSpace(note), day, at)
		}
		saved := money.Amount(0)
		for _, old := range entries[goal.ID] {
			amount := old.Amount.Abs()
			if amount == 0 {
				continue
			}
			if old.Kind == "withdraw" {
				amount = -amount
			}
			saved += amount
			if err := add(old.ID, amount, old.Note, old.Day, old.CreatedAt); err != nil {
				return err
			}
		}
		if saved != goal.Saved {
			if err := add(uuid.Must(uuid.NewV7()), goal.Saved-saved, openingNote, goal.Day, goal.CreatedAt); err != nil {
				return err
			}
		}
	}
	return nil
}

// check compares every wallet balance with the old database.
func (w *writer) check() error {
	type balance struct {
		WalletID uuid.UUID
		Balance  money.Amount
	}
	rows, err := postgres.All[balance](w.ctx, w.tx, `SELECT wallet_id, balance FROM wallet_balances WHERE user_id = $1`, w.id)
	if err != nil {
		return err
	}
	balances := map[uuid.UUID]money.Amount{}
	for _, row := range rows {
		balances[row.WalletID] = row.Balance
	}
	var problems []error
	for _, old := range w.data.wallets {
		if balances[old.ID] != old.Balance {
			problems = append(problems, fmt.Errorf("wallet %q would change from %s to %s", old.Name, old.Balance, balances[old.ID]))
		}
	}
	return errors.Join(problems...)
}

// checkTotals refuses an account whose sums would not fit, like every other write does.
func (w *writer) checkTotals() error { return undo.CheckTotals(w.ctx, w.tx, w.id) }
