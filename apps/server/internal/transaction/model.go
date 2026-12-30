// Package transaction records income and expenses, including saved quick entries.
package transaction

import (
	"time"

	"github.com/google/uuid"

	"simo/server/internal/calendar"
	"simo/server/internal/money"
	"simo/server/internal/opt"
)

const (
	maxNote = 500
	maxBulk = 500
)

// Transfer is the kind of list items that move money between two wallets. They are
// created and changed by the wallet module.
const Transfer = "transfer"

// Refund is a returned purchase that adds money back to a wallet and reduces spending
// of its effective month without counting as income.
const Refund = "refund"

// Transaction is one income, expense or transfer with the names needed to show it. The
// wallet may be archived, so clients must not look names up in the active list. Only a
// transfer, found in lists, has a ToWallet: the money leaves Wallet and arrives there.
type Transaction struct {
	ID              uuid.UUID       `json:"id"`
	Kind            string          `json:"kind"`
	Amount          money.Amount    `json:"amount"`
	Formula         *string         `json:"formula"`
	Note            string          `json:"note"`
	WalletID        uuid.UUID       `json:"wallet_id"`
	WalletName      string          `json:"wallet_name"`
	WalletIcon      string          `json:"wallet_icon"`
	WalletColor     string          `json:"wallet_color"`
	ToWalletID      *uuid.UUID      `json:"to_wallet_id"`
	ToWalletName    *string         `json:"to_wallet_name"`
	ToWalletIcon    *string         `json:"to_wallet_icon"`
	ToWalletColor   *string         `json:"to_wallet_color"`
	CategoryID      *uuid.UUID      `json:"category_id"`
	CategoryName    *string         `json:"category_name"`
	CategoryIcon    *string         `json:"category_icon"`
	CategoryColor   *string         `json:"category_color"`
	OccurredOn      calendar.Date   `json:"occurred_on"`
	EffectiveMonth  *calendar.Month `json:"effective_month"`
	RecurringRuleID *uuid.UUID      `json:"recurring_rule_id"`
	CreatedAt       time.Time       `json:"created_at"`
}

// New is the input of Create. A missing wallet means the default one, a missing date
// means today.
type New struct {
	ID              *uuid.UUID      `json:"id"`
	Kind            string          `json:"kind"`
	Amount          money.Amount    `json:"amount"`
	Formula         *string         `json:"formula"`
	Note            string          `json:"note"`
	WalletID        *uuid.UUID      `json:"wallet_id"`
	CategoryID      *uuid.UUID      `json:"category_id"`
	OccurredOn      *calendar.Date  `json:"occurred_on"`
	EffectiveMonth  *calendar.Month `json:"effective_month"`
	RecurringRuleID *uuid.UUID      `json:"-"`
}

// Patch is a partial update.
type Patch struct {
	Kind           opt.Field[string]         `json:"kind"`
	Amount         opt.Field[money.Amount]   `json:"amount"`
	Formula        opt.Field[string]         `json:"formula"`
	Note           opt.Field[string]         `json:"note"`
	WalletID       opt.Field[uuid.UUID]      `json:"wallet_id"`
	CategoryID     opt.Field[uuid.UUID]      `json:"category_id"`
	OccurredOn     opt.Field[calendar.Date]  `json:"occurred_on"`
	EffectiveMonth opt.Field[calendar.Month] `json:"effective_month"`
}

// BulkUpdate applies the same change to many transactions.
type BulkUpdate struct {
	IDs []uuid.UUID `json:"ids"`
	Set BulkSet     `json:"set"`
}

// BulkSet lists the fields a bulk update may change.
type BulkSet struct {
	WalletID   opt.Field[uuid.UUID]     `json:"wallet_id"`
	CategoryID opt.Field[uuid.UUID]     `json:"category_id"`
	OccurredOn opt.Field[calendar.Date] `json:"occurred_on"`
}

// Filter narrows a list. Zero values do not filter.
type Filter struct {
	From, To      *calendar.Date
	Kind          string
	WalletIDs     []uuid.UUID
	CategoryIDs   []uuid.UUID
	Uncategorized bool
	Min, Max      *money.Amount
	Query         string
	SortByAmount  bool // largest first, without a next page

	typos bool // also accept words that are almost the ones in Query
}

// Summary totals the whole filtered result, not only the returned page. Transfers are
// counted but are neither income nor expense.
type Summary struct {
	Count   int          `json:"count"`
	Income  money.Amount `json:"income"`
	Expense money.Amount `json:"expense"`
}

// MonthTotal totals one month of the filtered result.
type MonthTotal struct {
	Month   calendar.Month `json:"month"`
	Income  money.Amount   `json:"income"`
	Expense money.Amount   `json:"expense"`
}

// YearTotal totals one year of the filtered result.
type YearTotal struct {
	Year    int          `json:"year"`
	Income  money.Amount `json:"income"`
	Expense money.Amount `json:"expense"`
}

// List is one page of transactions. Months and Years cover every year on the page.
type List struct {
	Items   []Transaction `json:"items"`
	Months  []MonthTotal  `json:"months"`
	Years   []YearTotal   `json:"years"`
	Summary Summary       `json:"summary"`
	Next    string        `json:"-"`
}

// QuickEntry is a saved expense recorded with one tap.
type QuickEntry struct {
	ID            uuid.UUID    `json:"id"`
	Name          string       `json:"name"`
	Amount        money.Amount `json:"amount"`
	CategoryID    *uuid.UUID   `json:"category_id"`
	CategoryName  *string      `json:"category_name"`
	CategoryIcon  *string      `json:"category_icon"`
	CategoryColor *string      `json:"category_color"`
	WalletID      *uuid.UUID   `json:"wallet_id"`
	WalletName    *string      `json:"wallet_name"`
	PinPosition   *int         `json:"pin_position"`
}

// NewQuickEntry is the input of CreateQuick. A missing wallet means the default one.
type NewQuickEntry struct {
	ID         *uuid.UUID   `json:"id"`
	Name       string       `json:"name"`
	Amount     money.Amount `json:"amount"`
	CategoryID *uuid.UUID   `json:"category_id"`
	WalletID   *uuid.UUID   `json:"wallet_id"`
}

// QuickPatch is a partial update of a quick entry.
type QuickPatch struct {
	Name       opt.Field[string]       `json:"name"`
	Amount     opt.Field[money.Amount] `json:"amount"`
	CategoryID opt.Field[uuid.UUID]    `json:"category_id"`
	WalletID   opt.Field[uuid.UUID]    `json:"wallet_id"`
}

// Patch turns the input into an update that keeps what was left out.
func (n NewQuickEntry) Patch() QuickPatch {
	patch := QuickPatch{Name: opt.Of(n.Name), Amount: opt.Of(n.Amount)}
	if n.CategoryID != nil {
		patch.CategoryID = opt.Of(*n.CategoryID)
	}
	if n.WalletID != nil {
		patch.WalletID = opt.Of(*n.WalletID)
	}
	return patch
}
