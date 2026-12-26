package legacy

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"simo/server/internal/calendar"
	"simo/server/internal/money"
	"simo/server/internal/postgres"
)

// ErrNoAccount means that nobody signed in to the new app with the given email yet.
var ErrNoAccount = errors.New("no account with this email in the new app, sign in once first")

// moment is a time written by the old app. Without a zone it is the local time of the phone.
type moment string

// amount is a number of the old app, which stored money as floating point.
type amount float64

// Rows of the JSON backup file, named after the columns of the database on the phone.
type (
	backupFile struct {
		App     string      `json:"app"`
		Version int         `json:"version"`
		Data    *backupData `json:"data"`
	}
	backupData struct {
		Settings struct {
			Currency string `json:"currency"`
			Language string `json:"language"`
			Theme    string `json:"theme"`
		} `json:"settings"`
		Wallets      []backupWallet      `json:"wallets"`
		Categories   []backupCategory    `json:"categories"`
		Limits       []backupLimit       `json:"category_monthly_budgets"`
		Rules        []backupRule        `json:"recurring_configs"`
		Transactions []backupTransaction `json:"transactions"`
		Transfers    []backupTransfer    `json:"wallet_transfers"`
		Loans        []backupLoan        `json:"loan_contacts"`
		LoanEntries  []backupLoanEntry   `json:"loan_transactions"`
		Goals        []backupGoal        `json:"saving_goals"`
		GoalEntries  []backupGoalEntry   `json:"saving_goal_logs"`
	}
	backupWallet struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Icon      string `json:"icon"`
		Color     string `json:"color"`
		Initial   amount `json:"initial_balance"`
		Current   amount `json:"current_balance"`
		IsDefault int    `json:"is_default"`
		Excluded  int    `json:"exclude_from_total"`
		Priority  int    `json:"priority"`
		CreatedAt moment `json:"created_at"`
	}
	backupCategory struct {
		ID        string `json:"id"`
		Kind      string `json:"type"`
		Name      string `json:"name"`
		Icon      string `json:"icon"`
		Color     string `json:"color"`
		Limit     amount `json:"budget_limit"`
		CreatedAt moment `json:"created_at"`
	}
	backupLimit struct {
		CategoryID string `json:"category_id"`
		Year       int    `json:"year"`
		Month      int    `json:"month"`
		Amount     amount `json:"amount"`
	}
	backupRule struct {
		ID         string  `json:"id"`
		CategoryID *string `json:"category_id"`
		WalletID   *string `json:"wallet_id"`
		Name       string  `json:"name"`
		Amount     amount  `json:"amount"`
		Kind       string  `json:"type"`
		Frequency  string  `json:"frequency"`
		Every      int     `json:"interval"`
		DayOfWeek  *int    `json:"day_of_week"`
		DaysOfWeek string  `json:"days_of_week"`
		DayOfMonth *int    `json:"day_of_month"`
		NextRun    moment  `json:"next_run"`
		IsActive   int     `json:"is_active"`
		CreatedAt  moment  `json:"created_at"`
	}
	backupTransaction struct {
		ID         string  `json:"id"`
		WalletID   *string `json:"wallet_id"`
		CategoryID *string `json:"category_id"`
		RuleID     *string `json:"recurring_config_id"`
		Amount     amount  `json:"amount"`
		Formula    string  `json:"formula"`
		Note       string  `json:"note"`
		Kind       string  `json:"type"`
		Day        moment  `json:"transaction_date"`
		CreatedAt  moment  `json:"created_at"`
	}
	backupTransfer struct {
		ID        string `json:"id"`
		FromID    string `json:"source_wallet_id"`
		ToID      string `json:"destination_wallet_id"`
		Amount    amount `json:"amount"`
		Fee       amount `json:"fee"`
		Note      string `json:"note"`
		Day       moment `json:"transfer_date"`
		CreatedAt moment `json:"created_at"`
	}
	backupLoan struct {
		ID        string `json:"id"`
		Name      string `json:"contact_name"`
		Kind      string `json:"type"`
		Remaining amount `json:"remaining_amount"`
		CreatedAt moment `json:"created_at"`
	}
	backupLoanEntry struct {
		ID        string `json:"id"`
		LoanID    string `json:"loan_id"`
		Amount    amount `json:"amount"`
		Kind      string `json:"type"`
		Note      string `json:"note"`
		Day       moment `json:"date"`
		CreatedAt moment `json:"created_at"`
	}
	backupGoal struct {
		ID         string  `json:"id"`
		Name       string  `json:"name"`
		Target     amount  `json:"target_amount"`
		Saved      amount  `json:"current_amount"`
		TargetDate *moment `json:"target_date"`
		Icon       string  `json:"icon"`
		Color      string  `json:"color"`
		Note       string  `json:"note"`
		CreatedAt  moment  `json:"created_at"`
	}
	backupGoalEntry struct {
		ID        string `json:"id"`
		GoalID    string `json:"goal_id"`
		Amount    amount `json:"amount"`
		Kind      string `json:"type"`
		Note      string `json:"note"`
		Day       moment `json:"log_date"`
		CreatedAt moment `json:"created_at"`
	}
)

// ImportBackup copies a JSON backup file of the old app into an existing account.
//
// The account is found by email in the new database, because the file names no user. The
// rest works like Import: without commit nothing is kept, an account with wallets is left
// alone, and it fails when a wallet balance would change.
func ImportBackup(ctx context.Context, target postgres.Pool, raw []byte, email, timezone string, commit bool) (Report, error) {
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return Report{}, fmt.Errorf("unknown time zone: %w", err)
	}
	file, err := parseBackup(raw)
	if err != nil {
		return Report{}, err
	}
	user, err := postgres.One[oldUser](ctx, target, `
		SELECT id, google_sub AS google_id, email, display_name AS name, avatar_url AS avatar, currency, language, theme, created_at
		FROM users WHERE lower(email) = lower($1)`, email)
	if postgres.NotFound(err) {
		return Report{}, ErrNoAccount
	}
	if err != nil {
		return Report{}, fmt.Errorf("find account: %w", err)
	}
	settings := file.Settings
	user.Currency, user.Language, user.Theme = settings.Currency, settings.Language, settings.Theme

	reader := backupReader{location: location}
	data := reader.convert(file)
	if err := errors.Join(reader.problems...); err != nil {
		return Report{}, fmt.Errorf("read backup file: %w", err)
	}
	report, err := importOne(ctx, target, user, timezone, commit, func() (oldData, error) { return data, nil })
	if err != nil {
		return report, err
	}
	if report.Skipped == "" {
		for index, wallet := range file.sortedWallets() {
			if shown := reader.money(wallet.Current); shown != data.wallets[index].Balance {
				report.warn("wallet %q: the records give %s, the old app stored %s; the records are used",
					wallet.Name, data.wallets[index].Balance, shown)
			}
		}
	}
	return report, nil
}

// parseBackup checks that the file is a backup of the old app and decodes it.
func parseBackup(raw []byte) (*backupData, error) {
	var file backupFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("the backup file is not valid: %w", err)
	}
	if file.App != "simo" || file.Version != 1 || file.Data == nil {
		return nil, errors.New("this is not a backup file of the old Simo app")
	}
	return file.Data, nil
}

// sortedWallets puts the default wallet first, like the query on the old database.
func (d *backupData) sortedWallets() []backupWallet {
	wallets := slices.Clone(d.Wallets)
	slices.SortStableFunc(wallets, func(a, b backupWallet) int {
		return cmp.Or(cmp.Compare(b.IsDefault, a.IsDefault), cmp.Compare(a.Priority, b.Priority), cmp.Compare(a.CreatedAt, b.CreatedAt))
	})
	return wallets
}

// backupReader turns rows of the file into rows of the old database and collects what it
// cannot read, so one run shows every problem.
type backupReader struct {
	location *time.Location
	problems []error
}

// identify reads an ID. The few that are not UUIDs always map to the same one.
func identify(text string) uuid.UUID {
	if id, err := uuid.Parse(text); err == nil {
		return id
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("simo:"+text))
}

func optionalID(text *string) *uuid.UUID {
	if text == nil || *text == "" {
		return nil
	}
	return new(identify(*text))
}

// money rounds to the two decimals of the new app.
func (r *backupReader) money(value amount) money.Amount {
	result, err := money.Parse(strconv.FormatFloat(float64(value), 'f', 2, 64))
	if err != nil {
		r.problems = append(r.problems, fmt.Errorf("amount %v: %w", float64(value), err))
	}
	return result
}

func (r *backupReader) time(value moment) time.Time {
	for _, layout := range []string{"2006-01-02T15:04:05.999999999Z07:00", "2006-01-02T15:04:05.999999999", time.DateTime, time.DateOnly} {
		if result, err := time.ParseInLocation(layout, string(value), r.location); err == nil {
			return result.In(r.location)
		}
	}
	r.problems = append(r.problems, fmt.Errorf("time %q cannot be read", value))
	return time.Time{}
}

func (r *backupReader) day(value moment) calendar.Date { return calendar.DateOf(r.time(value)) }

// convert builds the same data that read loads from the old database.
func (r *backupReader) convert(file *backupData) oldData {
	var data oldData
	for _, row := range file.Categories {
		if strings.HasPrefix(row.ID, "sys_loan") || (row.Kind != "income" && row.Kind != "expense") {
			continue
		}
		data.categories = append(data.categories, oldCategory{ID: row.ID, Kind: row.Kind, Name: row.Name, Icon: row.Icon,
			Color: row.Color, Limit: r.money(row.Limit), CreatedAt: r.time(row.CreatedAt)})
	}
	for _, row := range file.Limits {
		data.limits = append(data.limits, oldLimit{CategoryID: row.CategoryID, Year: row.Year, Month: row.Month, Amount: r.money(row.Amount)})
	}
	for _, row := range file.Rules {
		data.rules = append(data.rules, oldRule{ID: identify(row.ID), CategoryID: row.CategoryID, WalletID: optionalID(row.WalletID),
			Name: row.Name, Amount: r.money(row.Amount), Kind: row.Kind, Frequency: row.Frequency, Every: row.Every,
			DayOfWeek: row.DayOfWeek, DaysOfWeek: row.DaysOfWeek, DayOfMonth: row.DayOfMonth, NextRun: r.day(row.NextRun),
			IsActive: row.IsActive != 0, CreatedAt: r.time(row.CreatedAt)})
	}
	for _, row := range file.Transactions {
		var formula *string
		if text := strings.TrimSpace(row.Formula); text != "" {
			formula = &text
		}
		data.transactions = append(data.transactions, oldTransaction{ID: identify(row.ID), WalletID: optionalID(row.WalletID),
			CategoryID: row.CategoryID, RuleID: optionalID(row.RuleID), Amount: r.money(row.Amount), Formula: formula, Note: row.Note,
			Kind: row.Kind, Day: r.day(cmp.Or(row.Day, row.CreatedAt)), CreatedAt: r.time(row.CreatedAt)})
	}
	for _, row := range file.Transfers {
		data.transfers = append(data.transfers, oldTransfer{ID: identify(row.ID), FromID: identify(row.FromID), ToID: identify(row.ToID),
			Amount: r.money(row.Amount), Fee: r.money(row.Fee), Note: row.Note, Day: r.day(row.Day), CreatedAt: r.time(row.CreatedAt)})
	}
	for _, row := range file.Loans {
		data.loans = append(data.loans, oldLoan{ID: identify(row.ID), Name: row.Name, Kind: row.Kind, Remaining: r.money(row.Remaining),
			Day: r.day(row.CreatedAt), CreatedAt: r.time(row.CreatedAt)})
	}
	for _, row := range file.LoanEntries {
		data.loanEntries = append(data.loanEntries, oldLoanEntry{ID: identify(row.ID), LoanID: identify(row.LoanID),
			Amount: r.money(row.Amount), Kind: row.Kind, Note: row.Note, Day: r.day(row.Day), CreatedAt: r.time(row.CreatedAt)})
	}
	for _, row := range file.Goals {
		goal := oldGoal{ID: identify(row.ID), Name: row.Name, Target: r.money(row.Target), Saved: r.money(row.Saved), Icon: row.Icon,
			Color: row.Color, Note: row.Note, Day: r.day(row.CreatedAt), CreatedAt: r.time(row.CreatedAt)}
		if row.TargetDate != nil && *row.TargetDate != "" {
			goal.TargetDate = new(r.day(*row.TargetDate))
		}
		data.goals = append(data.goals, goal)
	}
	for _, row := range file.GoalEntries {
		data.goalEntries = append(data.goalEntries, oldGoalEntry{ID: identify(row.ID), GoalID: identify(row.GoalID),
			Amount: r.money(row.Amount), Kind: row.Kind, Note: row.Note, Day: r.day(row.Day), CreatedAt: r.time(row.CreatedAt)})
	}
	for _, row := range file.sortedWallets() {
		wallet := oldWallet{ID: identify(row.ID), Name: row.Name, Icon: row.Icon, Color: row.Color, Initial: r.money(row.Initial),
			IsDefault: row.IsDefault != 0, Excluded: row.Excluded != 0, Priority: row.Priority, CreatedAt: r.time(row.CreatedAt)}
		wallet.Balance = data.balance(wallet)
		data.wallets = append(data.wallets, wallet)
	}
	data.sort()
	return data
}

// balance adds up one wallet like the old app did.
func (d *oldData) balance(wallet oldWallet) money.Amount {
	total := wallet.Initial
	for _, row := range d.transactions {
		switch {
		case row.WalletID == nil || *row.WalletID != wallet.ID:
		case row.Kind == "income":
			total += row.Amount
		default:
			total -= row.Amount
		}
	}
	for _, row := range d.transfers {
		if row.ToID == wallet.ID {
			total += row.Amount
		}
		if row.FromID == wallet.ID {
			total -= row.Amount + row.Fee
		}
	}
	return total
}

// sort gives the rows the order of the queries on the old database, which the writer relies on.
func (d *oldData) sort() {
	slices.SortStableFunc(d.categories, func(a, b oldCategory) int { return a.CreatedAt.Compare(b.CreatedAt) })
	slices.SortStableFunc(d.limits, func(a, b oldLimit) int {
		return cmp.Or(cmp.Compare(a.CategoryID, b.CategoryID), cmp.Compare(a.Year, b.Year), cmp.Compare(a.Month, b.Month))
	})
	slices.SortStableFunc(d.rules, func(a, b oldRule) int { return a.CreatedAt.Compare(b.CreatedAt) })
	slices.SortStableFunc(d.transactions, func(a, b oldTransaction) int {
		return cmp.Or(a.Day.Time().Compare(b.Day.Time()), a.CreatedAt.Compare(b.CreatedAt))
	})
	slices.SortStableFunc(d.transfers, func(a, b oldTransfer) int { return a.Day.Time().Compare(b.Day.Time()) })
	slices.SortStableFunc(d.loans, func(a, b oldLoan) int { return a.CreatedAt.Compare(b.CreatedAt) })
	slices.SortStableFunc(d.loanEntries, func(a, b oldLoanEntry) int {
		return cmp.Or(a.Day.Time().Compare(b.Day.Time()), a.CreatedAt.Compare(b.CreatedAt))
	})
	slices.SortStableFunc(d.goals, func(a, b oldGoal) int { return a.CreatedAt.Compare(b.CreatedAt) })
	slices.SortStableFunc(d.goalEntries, func(a, b oldGoalEntry) int { return a.Day.Time().Compare(b.Day.Time()) })
}
