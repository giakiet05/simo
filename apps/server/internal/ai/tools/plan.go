package tools

import (
	"context"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/debt"
	"simo/server/internal/goal"
	"simo/server/internal/money"
	"simo/server/internal/recurring"
	"simo/server/internal/transaction"
)

// goalCard shows a deposit or withdrawal against the goal's progress.
type goalCard struct {
	Goal          goal.Goal    `json:"goal"`
	Direction     string       `json:"direction"`
	Amount        money.Amount `json:"amount"`
	PreviousSaved money.Amount `json:"previous_saved"`
}

// debtCard shows an entry and the person's new balance.
type debtCard struct {
	Entry  debt.Entry  `json:"entry"`
	Person debt.Person `json:"person"`
}

// personInput names a person in the debt book.
type personInput struct {
	Name string `json:"name"`
}

// planTools change debts, goals, recurring rules and quick entries.
func (s Services) planTools() []*Tool {
	schedule := fields{
		"frequency!": "enum(day,week,month,year)", "every": "Interval, 1 by default.",
		"weekdays": "1 is Monday, 7 is Sunday. Only for day and week.", "month_day": "1 to 31. Only for month and year.",
		"kind!": "enum(expense,income)", "name!": "", "amount!": moneyText, "category_id": "", "wallet_id": "Omit for the default wallet.",
		"start_on": "First possible day. " + dateText, "run_time": "HH:MM (24-hour). Omit for 00:00.",
	}
	return []*Tool{
		define("debt_person_create", "Add a person to the debt book. Check first that they are not there yet.",
			fields{"name!": ""},
			func(ctx context.Context, a actor.Actor, input personInput) (Result, error) {
				item, undoID, _, err := s.Debts.CreatePerson(ctx, a, debt.NewPerson{Name: input.Name})
				return saved("changed", Named{Operation: "debt_person_create", Name: item.Name}, undoID).with(item), err
			}).writes(nil),
		define("debt_person_update", "Rename a person in the debt book.",
			fields{"id!": "", "name!": ""},
			func(ctx context.Context, a actor.Actor, input struct {
				byID
				personInput
			}) (Result, error) {
				item, undoID, err := s.Debts.UpdatePerson(ctx, a, input.ID, debt.Rename{Name: input.Name})
				return saved("changed", Named{Operation: "debt_person_update", Name: item.Name}, undoID).with(item), err
			}).writes(one),
		deletion("debt_person_delete", "Remove a person and their debt history. The user confirms first.",
			func(ctx context.Context, a actor.Actor, id uuid.UUID) (Named, error) {
				item, err := s.Debts.Get(ctx, a, id)
				return Named{Name: item.Name, Amount: item.Balance}, err
			}, s.Debts.DeletePerson),
		define("debt_entry_create", "Record money the user gave to or received from a person: lending, borrowing, repaying and being repaid. It is not income or spending.",
			fields{
				"person_id!": "", "direction!": "enum(gave,received) gave: money left the user.", "amount!": moneyText,
				"wallet_id!": "The wallet used, the default one unless stated. null when it did not pass through a wallet.", "note": "", "occurred_on": dateText,
			},
			func(ctx context.Context, a actor.Actor, input struct {
				PersonID uuid.UUID `json:"person_id"`
				debt.NewEntry
			}) (Result, error) {
				entry, undoID, _, err := s.Debts.CreateEntry(ctx, a, input.PersonID, input.NewEntry)
				if err != nil {
					return Result{}, err
				}
				return s.debtResult(ctx, a, entry, undoID)
			}).writes(nil),
		define("debt_entry_update", "Correct one entry of the debt book.",
			fields{"id!": "", "direction": "enum(gave,received)", "amount": moneyText, "wallet_id": "null: no wallet.", "note": "", "occurred_on": "YYYY-MM-DD"},
			func(ctx context.Context, a actor.Actor, input struct {
				byID
				debt.EntryPatch
			}) (Result, error) {
				entry, undoID, err := s.Debts.UpdateEntry(ctx, a, input.ID, input.EntryPatch)
				if err != nil {
					return Result{}, err
				}
				return s.debtResult(ctx, a, entry, undoID)
			}).writes(one),
		deletion("debt_entry_delete", "Delete one entry of the debt book. The user confirms first.",
			func(ctx context.Context, a actor.Actor, id uuid.UUID) (Named, error) {
				item, err := s.Debts.GetEntry(ctx, a, id)
				return Named{Name: item.PersonName, Amount: item.Amount, Kind: item.Direction, Detail: item.OccurredOn.String()}, err
			}, s.Debts.DeleteEntry),

		define("goal_create", "Add a saving goal.",
			fields{"name!": "", "icon!": goalIcons, "color!": colorText, "target_amount!": moneyText, "target_date": "YYYY-MM-DD, optional.", "note": ""},
			func(ctx context.Context, a actor.Actor, input goal.New) (Result, error) {
				item, undoID, _, err := s.Goals.Create(ctx, a, input)
				return saved("goal_saved", goalCard{Goal: item}, undoID), err
			}).writes(nil),
		define("goal_update", "Change a saving goal.",
			fields{"id!": "", "name": "", "icon": goalIcons, "color": colorText, "target_amount": moneyText, "target_date": "null removes the date.", "note": ""},
			func(ctx context.Context, a actor.Actor, input struct {
				byID
				goal.Patch
			}) (Result, error) {
				item, undoID, err := s.Goals.Update(ctx, a, input.ID, input.Patch)
				return saved("goal_saved", goalCard{Goal: item, PreviousSaved: item.Saved}, undoID), err
			}).writes(one),
		deletion("goal_delete", "Delete a goal and its history. No wallet balance changes. The user confirms first.",
			func(ctx context.Context, a actor.Actor, id uuid.UUID) (Named, error) {
				item, err := s.Goals.Get(ctx, a, id)
				return Named{Name: item.Name, Icon: &item.Icon, Color: &item.Color, Amount: item.Saved}, err
			}, s.Goals.Delete),
		define("goal_entry_create", "Add to or take from what a goal has saved. The money stays in its wallet, so no balance changes.",
			fields{"goal_id!": "", "direction!": "enum(deposit,withdraw)", "amount!": moneyText, "note": "", "occurred_on": dateText},
			func(ctx context.Context, a actor.Actor, input struct {
				GoalID uuid.UUID `json:"goal_id"`
				goal.NewEntry
			}) (Result, error) {
				item, undoID, _, err := s.Goals.CreateEntry(ctx, a, input.GoalID, input.NewEntry)
				previous := item.Saved - input.Amount
				if input.Direction == goal.Withdraw {
					previous = item.Saved + input.Amount
				}
				return saved("goal_saved", goalCard{Goal: item, Direction: input.Direction, Amount: input.Amount, PreviousSaved: previous}, undoID), err
			}).writes(nil),
		deletion("goal_entry_delete", "Delete one deposit or withdrawal. The user confirms first.",
			func(ctx context.Context, a actor.Actor, id uuid.UUID) (Named, error) {
				entry, parent, err := s.goalEntry(ctx, a, id)
				return Named{Name: parent.Name, Icon: &parent.Icon, Color: &parent.Color, Amount: entry.Amount, Kind: entry.Direction, Detail: entry.OccurredOn.String()}, err
			}, s.Goals.DeleteEntry),

		define("recurring_create", "Add a recurring income or expense. The server records it on each due day with the note 'Định kỳ: ' and the name.", schedule,
			func(ctx context.Context, a actor.Actor, input recurring.New) (Result, error) {
				item, undoID, _, err := s.Rules.Create(ctx, a, input)
				return saved("recurring_saved", item, undoID), err
			}).writes(nil),
		define("recurring_update", "Change a recurring rule, or switch it on or off.",
			fields{
				"id!": "", "is_active": "", "kind": "enum(expense,income)", "name": "", "amount": moneyText, "category_id": "", "wallet_id": "",
				"frequency": "enum(day,week,month,year)", "every": "", "weekdays": "null: every day.", "month_day": "", "start_on": "YYYY-MM-DD",
				"run_time": "HH:MM (24-hour).",
			},
			func(ctx context.Context, a actor.Actor, input struct {
				byID
				recurring.Patch
			}) (Result, error) {
				item, undoID, err := s.Rules.Update(ctx, a, input.ID, input.Patch)
				return saved("recurring_saved", item, undoID), err
			}).writes(one),
		define("recurring_run", "Record a recurring rule today. When today is in the same period as next_run_on, the server advances next_run_on so the period does not run twice.", fields{"id!": ""},
			func(ctx context.Context, a actor.Actor, input byID) (Result, error) {
				item, undoID, _, err := s.Rules.RunNow(ctx, a, input.ID, nil)
				return saved("transactions_saved", newTransactionsCard("transaction_create", []transaction.Transaction{item}), undoID), err
			}).writes(nil),
		deletion("recurring_delete", "Delete a recurring rule; past transactions stay. The user confirms first.",
			func(ctx context.Context, a actor.Actor, id uuid.UUID) (Named, error) {
				item, err := s.Rules.Get(ctx, a, id)
				return Named{Name: item.Name, Icon: item.CategoryIcon, Color: item.CategoryColor, Amount: item.Amount, Kind: item.Kind}, err
			}, s.Rules.Delete),

		define("quick_save", "Save an expense as a one-tap quick entry, or change one when id is given.",
			fields{"id": "Only to change an existing one.", "name!": "", "amount!": moneyText, "category_id": "", "wallet_id": "Omit for the default wallet."}, s.saveQuick).writes(one),
		deletion("quick_delete", "Delete a quick entry. The user confirms first.",
			func(ctx context.Context, a actor.Actor, id uuid.UUID) (Named, error) {
				item, err := s.Transactions.GetQuick(ctx, a, id)
				return Named{Name: item.Name, Icon: item.CategoryIcon, Color: item.CategoryColor, Amount: item.Amount}, err
			}, s.Transactions.DeleteQuick),
	}
}

// with replaces what the model reads, usually to include ids.
func (r Result) with(data any) Result {
	r.Data = data
	return r
}

func (s Services) debtResult(ctx context.Context, a actor.Actor, entry debt.Entry, undoID *uuid.UUID) (Result, error) {
	person, err := s.Debts.Get(ctx, a, entry.PersonID)
	return saved("debt_saved", debtCard{Entry: entry, Person: person.Person}, undoID), err
}

// goalEntry finds an entry and its goal.
func (s Services) goalEntry(ctx context.Context, a actor.Actor, id uuid.UUID) (goal.Entry, goal.Goal, error) {
	goals, err := s.Goals.List(ctx, a)
	if err != nil {
		return goal.Entry{}, goal.Goal{}, err
	}
	for _, item := range goals {
		detail, err := s.Goals.Get(ctx, a, item.ID)
		if err != nil {
			return goal.Entry{}, goal.Goal{}, err
		}
		for _, entry := range detail.Entries {
			if entry.ID == id {
				return entry, item, nil
			}
		}
	}
	return goal.Entry{}, goal.Goal{}, apperr.Missing("The entry")
}

func (s Services) saveQuick(ctx context.Context, a actor.Actor, input transaction.NewQuickEntry) (Result, error) {
	var item transaction.QuickEntry
	var undoID *uuid.UUID
	var err error
	if input.ID == nil {
		item, undoID, _, err = s.Transactions.CreateQuick(ctx, a, input)
	} else {
		item, undoID, err = s.Transactions.UpdateQuick(ctx, a, *input.ID, input.Patch())
	}
	named := Named{Operation: "quick_save", Name: item.Name, Icon: item.CategoryIcon, Color: item.CategoryColor, Amount: item.Amount}
	return saved("changed", named, undoID).with(item), err
}
