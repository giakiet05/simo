package tools

import (
	"context"

	"github.com/google/uuid"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/analytics"
	"simo-online/server/internal/calendar"
	"simo-online/server/internal/category"
	"simo-online/server/internal/money"
	"simo-online/server/internal/page"
	"simo-online/server/internal/transaction"
)

const maxRows = 50

// recentMonths is how much of the monthly trend the model reads.
const recentMonths = 6

// monthInput is the argument of tools about one month.
type monthInput struct {
	Month *calendar.Month `json:"month"`
	shown
}

func (m monthInput) month(a actor.Actor) calendar.Month {
	if m.Month != nil {
		return *m.Month
	}
	return a.Today().Month()
}

// transactionQuery is the argument of transaction_view.
type transactionQuery struct {
	From          *calendar.Date `json:"from"`
	To            *calendar.Date `json:"to"`
	Kind          string         `json:"kind"`
	WalletIDs     []uuid.UUID    `json:"wallet_ids"`
	CategoryIDs   []uuid.UUID    `json:"category_ids"`
	Uncategorized bool           `json:"uncategorized"`
	Text          string         `json:"text"`
	Min           *money.Amount  `json:"min_amount"`
	Max           *money.Amount  `json:"max_amount"`
	Sort          string         `json:"sort"`
	Cursor        string         `json:"cursor"`
	shown
}

// transactionPage tells the model how much it is not seeing.
type transactionPage struct {
	transaction.List
	NextCursor string `json:"next_cursor,omitempty"`
}

// transactionCard lets the client open the same filter on its own screen.
type transactionCard struct {
	transaction.List
	Filter transactionQuery `json:"filter"`
}

// limitList is the categories that have a limit, the fullest first.
type limitList struct {
	Month calendar.Month     `json:"month"`
	Items []analytics.Status `json:"items"`
}

// viewTools read data. There is exactly one per kind of record.
func (s Services) viewTools() []*Tool {
	month := "YYYY-MM. Omit for the current month."
	return []*Tool{
		define("overview_view", "Total assets, income, expense, cash flow, categories and recent transactions of a month.",
			fields{"month": month, "show!": showText},
			func(ctx context.Context, a actor.Actor, input monthInput) (Result, error) {
				data, err := s.Stats.Overview(ctx, a, input.month(a))
				// The screen charts every month; the model only needs the recent ones.
				data.ExpenseByMonth = data.ExpenseByMonth[max(0, len(data.ExpenseByMonth)-recentMonths):]
				return Result{Data: data, Card: input.card("overview", data)}, err
			}),
		define("transaction_view", "Find income, expenses and transfers. summary covers every match, items at most 50; transfers count but add nothing to its income and expense. Also the way to get the id of a transaction before changing it.",
			fields{
				"from": "First day.", "to": "Last day.", "kind": "enum(expense,income,transfer)", "wallet_ids": "", "category_ids": "",
				"uncategorized": "Only transactions without a category.", "text": "Words in the note, category or wallet. Accents, sound-alike spelling (cafe, cà phê) and small typos do not matter. Use the other fields for time, amount and kind.",
				"min_amount": moneyText, "max_amount": moneyText, "sort": "enum(newest,largest)", "cursor": "next_cursor of the previous page.", "show!": showText,
			}, s.viewTransactions),
		define("wallet_view", "Wallets, balances and total assets. With id: one wallet, its flows in a month and its latest movements, including transfers and their ids.",
			fields{"id": "", "month": month, "show!": showText},
			func(ctx context.Context, a actor.Actor, input struct {
				ID *uuid.UUID `json:"id"`
				monthInput
			}) (Result, error) {
				if input.ID == nil {
					data, err := s.Wallets.List(ctx, a)
					return Result{Data: data, Card: input.card("wallets", data)}, err
				}
				detail, err := s.Wallets.Get(ctx, a, *input.ID, input.month(a))
				if err != nil {
					return Result{}, err
				}
				period := input.month(a)
				movements, _, err := s.Wallets.Movements(ctx, a, *input.ID, &period, nil, page.Request{Limit: maxRows})
				return Result{Data: map[string]any{"wallet": detail, "movements": movements}, Card: input.card("wallet", detail)}, err
			}),
		define("category_view", "Categories with limits and spending of a month, or one of them with id.",
			fields{"id": "", "month": month, "show!": showText},
			func(ctx context.Context, a actor.Actor, input struct {
				ID *uuid.UUID `json:"id"`
				monthInput
			}) (Result, error) {
				if input.ID != nil {
					item, err := s.Categories.Get(ctx, a, *input.ID, input.month(a))
					return Result{Data: item, Card: input.card("categories", map[string]any{"month": input.month(a), "items": []category.Category{item}})}, err
				}
				items, err := s.Categories.List(ctx, a, input.month(a))
				data := map[string]any{"month": input.month(a), "items": items}
				return Result{Data: data, Card: input.card("categories", data)}, err
			}),
		define("limit_view", "Categories that have a monthly limit with the percentage used, the closest to or furthest over its limit first.",
			fields{"month": month, "show!": showText},
			func(ctx context.Context, a actor.Actor, input monthInput) (Result, error) {
				items, err := s.Stats.Limits(ctx, a, input.month(a))
				data := limitList{Month: input.month(a), Items: items}
				return Result{Data: data, Card: input.card("limits", data)}, err
			}),
		define("debt_view", "Who owes the user and whom the user owes. A positive balance means the person owes the user. With id: one person and every entry.",
			fields{"id": "Person id.", "show!": showText},
			func(ctx context.Context, a actor.Actor, input optionalID) (Result, error) {
				if input.ID != nil {
					data, err := s.Debts.Get(ctx, a, *input.ID)
					return Result{Data: data, Card: input.card("debt_person", data)}, err
				}
				data, err := s.Debts.List(ctx, a)
				return Result{Data: data, Card: input.card("debts", data)}, err
			}),
		define("goal_view", "Saving goals and progress. With id: one goal and every deposit and withdrawal.",
			fields{"id": "", "show!": showText},
			func(ctx context.Context, a actor.Actor, input optionalID) (Result, error) {
				if input.ID != nil {
					data, err := s.Goals.Get(ctx, a, *input.ID)
					return Result{Data: data, Card: input.card("goals", map[string]any{"items": []any{data.Goal}})}, err
				}
				items, err := s.Goals.List(ctx, a)
				data := map[string]any{"items": items}
				return Result{Data: data, Card: input.card("goals", data)}, err
			}),
		define("recurring_view", "Recurring income and expenses, their next run and the totals of the next 30 days.",
			fields{"show!": showText},
			func(ctx context.Context, a actor.Actor, input shown) (Result, error) {
				data, err := s.Rules.List(ctx, a)
				return Result{Data: data, Card: input.card("recurring", data)}, err
			}),
		define("quick_view", "Saved quick entries.",
			fields{"show!": showText},
			func(ctx context.Context, a actor.Actor, input shown) (Result, error) {
				items, err := s.Transactions.ListQuick(ctx, a)
				data := map[string]any{"items": items}
				return Result{Data: data, Card: input.card("quick_entries", data)}, err
			}),
	}
}

func (s Services) viewTransactions(ctx context.Context, a actor.Actor, input transactionQuery) (Result, error) {
	list, err := s.Transactions.List(ctx, a, transaction.Filter{
		From: input.From, To: input.To, Kind: input.Kind, WalletIDs: input.WalletIDs, CategoryIDs: input.CategoryIDs,
		Uncategorized: input.Uncategorized, Min: input.Min, Max: input.Max, Query: input.Text, SortByAmount: input.Sort == "largest",
	}, page.Request{Cursor: input.Cursor, Limit: maxRows})
	if err != nil {
		return Result{}, err
	}
	return Result{Data: transactionPage{List: list, NextCursor: list.Next}, Card: input.card("transactions", transactionCard{List: list, Filter: input})}, nil
}
