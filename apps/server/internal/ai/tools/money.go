package tools

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/money"
	"simo/server/internal/transaction"
	"simo/server/internal/wallet"
)

// transactionBatch is the argument of transaction_create.
type transactionBatch struct {
	Items []transaction.New `json:"items"`
}

// transactionChange is the argument of transaction_update.
type transactionChange struct {
	IDs []uuid.UUID `json:"ids"`
	transaction.Patch
}

// idList is the argument of transaction_delete.
type idList struct {
	IDs []uuid.UUID `json:"ids"`
}

func countIDs(arguments json.RawMessage) int {
	var input idList
	if err := json.Unmarshal(arguments, &input); err != nil {
		return 0 // the tool itself reports unreadable arguments
	}
	return len(input.IDs)
}

// transactionsCard lists affected transactions. After is set for edits.
type transactionsCard struct {
	Operation string                    `json:"operation"`
	Items     []transaction.Transaction `json:"items"`
	Count     int                       `json:"count"`
	Total     money.Amount              `json:"total"`
	Set       any                       `json:"set,omitempty"`
}

// adjustInput is the argument of wallet_adjust. ExpectedBalance is added by the
// server when the user is asked, so the agreed difference is the one applied.
type adjustInput struct {
	WalletID        uuid.UUID     `json:"wallet_id"`
	ActualBalance   money.Amount  `json:"actual_balance"`
	Note            string        `json:"note"`
	ExpectedBalance *money.Amount `json:"expected_balance"`
}

// adjustCard shows a balance correction.
type adjustCard struct {
	Operation string        `json:"operation"`
	Wallet    wallet.Wallet `json:"wallet"`
	Before    money.Amount  `json:"before"`
	After     money.Amount  `json:"after"`
	Delta     money.Amount  `json:"delta"`
}

// transferCard shows a transfer with the resulting balances.
type transferCard struct {
	wallet.Transfer
	From wallet.Wallet `json:"from"`
	To   wallet.Wallet `json:"to"`
}

// moneyTools change transactions, wallets, transfers and categories.
func (s Services) moneyTools() []*Tool {
	walletText := "Omit for the default wallet."
	adjust := confirmed(define("wallet_adjust", "Correct a wallet whose balance differs from reality. Send the real balance; the difference is computed. The user confirms first.",
		fields{"wallet_id!": "", "actual_balance!": moneyText, "note": ""}, s.adjustWallet), s.previewAdjust)
	adjust.prepare = s.prepareAdjust
	return []*Tool{
		define("transaction_create", "Record one or more incomes, expenses or refunds. Never use it for transfers, debts or goals.",
			fields{
				"items!": "", "items.kind": "enum(expense,income,refund) Omit for an expense. Use refund for returned purchases (always uses an expense category).",
				"items.amount!": moneyText, "items.note": "Short description in the user's words.",
				"items.wallet_id": walletText, "items.category_id": "The best matching category (expense category for refund). Omit when none fits.",
				"items.occurred_on": dateText, "items.effective_month": "YYYY-MM. Refunds only: the month whose spending this refund reduces. Omit for the month of occurred_on.",
			}, s.createTransactions).writes(nil),
		previewed(define("transaction_update", "Change transactions. With several ids only wallet_id, category_id and occurred_on can change; when transfers are among them, only occurred_on. Use transfer_update for one transfer.",
			fields{
				"ids!": "From transaction_view or an earlier result.", "kind": "enum(expense,income,refund)", "amount": moneyText, "note": "",
				"wallet_id": "", "category_id": "null removes the category.", "occurred_on": "YYYY-MM-DD", "effective_month": "YYYY-MM, refunds only.",
			}, s.updateTransactions), s.previewUpdate).writes(countIDs),
		confirmed(define("transaction_delete", "Delete transactions, transfers among them too. The user confirms first.", fields{"ids!": ""}, s.deleteTransactions), s.previewDelete),
		s.receiptTool(),

		define("wallet_create", "Add a wallet.",
			fields{"name!": "", "icon!": walletIcons, "color!": colorText, "initial_balance": moneyText, "is_default": "", "exclude_from_total": "Keep it out of total assets."},
			func(ctx context.Context, a actor.Actor, input wallet.NewWallet) (Result, error) {
				item, undoID, _, err := s.Wallets.Create(ctx, a, input)
				return saved("wallet_saved", item, undoID), err
			}).writes(nil),
		define("wallet_update", "Rename a wallet, change its look, make it the default or exclude it from the total. Use wallet_adjust to correct a balance.",
			fields{"id!": "", "name": "", "icon": walletIcons, "color": colorText, "is_default": "", "exclude_from_total": ""},
			func(ctx context.Context, a actor.Actor, input struct {
				byID
				wallet.Patch
			}) (Result, error) {
				item, undoID, err := s.Wallets.Update(ctx, a, input.ID, input.Patch)
				return saved("wallet_saved", item, undoID), err
			}).writes(one),
		adjust,
		deletion("wallet_adjustment_delete", "Delete an earlier balance correction; the balance goes back. Its id is in the movements of wallet_view. The user confirms first.",
			func(ctx context.Context, a actor.Actor, id uuid.UUID) (Named, error) {
				item, err := s.Wallets.GetAdjustment(ctx, a, id)
				return Named{Name: item.WalletName, Amount: item.Delta, Detail: item.OccurredOn.String()}, err
			}, s.Wallets.DeleteAdjustment),
		deletion("wallet_delete", "Delete a wallet; its history stays in statistics. The user confirms first.",
			func(ctx context.Context, a actor.Actor, id uuid.UUID) (Named, error) {
				item, err := s.Wallets.Get(ctx, a, id, a.Today().Month())
				return Named{Name: item.Name, Icon: &item.Icon, Color: &item.Color, Amount: item.Balance}, err
			}, s.Wallets.Delete),
		define("transfer_create", "Move money between two wallets. When it returns WALLET_WOULD_BE_NEGATIVE, tell the user and only retry with allow_negative after they agree.",
			fields{
				"from_wallet_id!": "", "to_wallet_id!": "", "amount!": moneyText, "note": "",
				"occurred_on": dateText, "allow_negative": "Only after the user agreed.",
			}, s.createTransfer).writes(nil),
		define("transfer_update", "Change a transfer. Only send what changes.",
			fields{
				"id!": "From transaction_view with kind transfer, or an earlier result.", "from_wallet_id": "", "to_wallet_id": "", "amount": moneyText,
				"note": "", "occurred_on": "YYYY-MM-DD", "allow_negative": "Only after the user agreed.",
			}, s.updateTransfer).writes(one),
		deletion("transfer_delete", "Delete a transfer; both balances go back. The user confirms first.",
			func(ctx context.Context, a actor.Actor, id uuid.UUID) (Named, error) {
				item, err := s.Wallets.GetTransfer(ctx, a, id)
				return Named{Name: item.FromWalletName, Detail: item.ToWalletName, Amount: item.Amount, Kind: "transfer"}, err
			}, s.Wallets.DeleteTransfer),

		define("category_create", "Add a category. Check first that no category with this name exists.",
			fields{"kind!": "enum(expense,income)", "name!": "", "icon!": categoryIcons, "color!": colorText, "limit": "Monthly limit, expenses only. " + moneyText},
			func(ctx context.Context, a actor.Actor, input category.NewCategory) (Result, error) {
				item, undoID, _, err := s.Categories.Create(ctx, a, input)
				return saved("category_saved", item, undoID), err
			}).writes(nil),
		define("category_update", "Rename a category, change its look or its monthly limit. A limit applies from the current month on.",
			fields{"id!": "", "name": "", "icon": categoryIcons, "color": colorText, "limit": "null removes the limit. " + moneyText},
			func(ctx context.Context, a actor.Actor, input struct {
				byID
				category.Patch
			}) (Result, error) {
				item, undoID, err := s.Categories.Update(ctx, a, input.ID, input.Patch)
				return saved("category_saved", item, undoID), err
			}).writes(one),
		deletion("category_delete", "Delete a category; its transactions become uncategorized. The user confirms first.",
			func(ctx context.Context, a actor.Actor, id uuid.UUID) (Named, error) {
				item, err := s.Categories.Get(ctx, a, id, a.Today().Month())
				return Named{Name: item.Name, Icon: &item.Icon, Color: &item.Color, Kind: item.Kind}, err
			}, s.Categories.Delete),
	}
}

func (s Services) createTransactions(ctx context.Context, a actor.Actor, input transactionBatch) (Result, error) {
	if len(input.Items) == 0 || len(input.Items) > maxRows {
		return Result{}, apperr.Invalid("items", "OUT_OF_RANGE")
	}
	for index := range input.Items {
		if input.Items[index].Kind == "" {
			input.Items[index].Kind = "expense"
		}
	}
	items, undoID, err := s.Transactions.CreateMany(ctx, a, input.Items)
	return saved("transactions_saved", newTransactionsCard("transaction_create", items), undoID), err
}

func newTransactionsCard(operation string, items []transaction.Transaction) transactionsCard {
	card := transactionsCard{Operation: operation, Items: items, Count: len(items)}
	for _, item := range items {
		card.Total += item.Amount
	}
	return card
}

// load reads the transactions and transfers of a change and refuses unknown ids.
func (s Services) load(ctx context.Context, a actor.Actor, ids []uuid.UUID) ([]transaction.Transaction, error) {
	if len(ids) == 0 || len(ids) > maxRows {
		return nil, apperr.Invalid("ids", "OUT_OF_RANGE")
	}
	items := make([]transaction.Transaction, len(ids))
	for index, id := range ids {
		item, err := s.Transactions.Get(ctx, a, id)
		if apperr.Is(err, apperr.NotFound) {
			item, err = s.transferLine(ctx, a, id)
		}
		if err != nil {
			return nil, err
		}
		items[index] = item
	}
	return items, nil
}

// transferLine reads a transfer in the shape it has in the transaction list.
func (s Services) transferLine(ctx context.Context, a actor.Actor, id uuid.UUID) (transaction.Transaction, error) {
	item, err := s.Wallets.GetTransfer(ctx, a, id)
	return transaction.Transaction{
		ID: item.ID, Kind: transaction.Transfer, Amount: item.Amount, Note: item.Note, OccurredOn: item.OccurredOn, CreatedAt: item.CreatedAt,
		WalletID: item.FromWalletID, WalletName: item.FromWalletName, ToWalletID: &item.ToWalletID, ToWalletName: &item.ToWalletName,
	}, err
}

func (s Services) updateTransactions(ctx context.Context, a actor.Actor, input transactionChange) (Result, error) {
	before, err := s.load(ctx, a, input.IDs)
	if err != nil {
		return Result{}, err
	}
	if len(input.IDs) == 1 && before[0].Kind != transaction.Transfer {
		item, undoID, err := s.Transactions.Update(ctx, a, input.IDs[0], input.Patch)
		return saved("transaction_updated", map[string]any{"before": before[0], "after": item}, undoID), err
	}
	if input.Kind.Set || input.Amount.Set || input.Note.Set {
		return Result{}, malformed("with several ids only wallet_id, category_id and occurred_on can change; use transfer_update for one transfer")
	}
	_, undoID, err := s.Transactions.UpdateMany(ctx, a, transaction.BulkUpdate{IDs: input.IDs, Set: transaction.BulkSet{
		WalletID: input.WalletID, CategoryID: input.CategoryID, OccurredOn: input.OccurredOn,
	}})
	if err != nil {
		return Result{}, err
	}
	after, err := s.load(ctx, a, input.IDs)
	return saved("transactions_saved", newTransactionsCard("transaction_update", after), undoID), err
}

// changedFields names the new values of a bulk edit for the confirmation card.
type changedFields struct {
	Wallet     *string        `json:"wallet,omitempty"`
	Category   *string        `json:"category,omitempty"`
	OccurredOn *calendar.Date `json:"occurred_on,omitempty"`
}

func (s Services) previewUpdate(ctx context.Context, a actor.Actor, input transactionChange) (any, error) {
	items, err := s.load(ctx, a, input.IDs)
	if err != nil {
		return nil, err
	}
	card := newTransactionsCard("transaction_update", items)
	set := changedFields{OccurredOn: input.OccurredOn.Value}
	if input.WalletID.Value != nil {
		item, err := s.Wallets.Get(ctx, a, *input.WalletID.Value, a.Today().Month())
		if err != nil {
			return nil, err
		}
		set.Wallet = &item.Name
	}
	if input.CategoryID.Value != nil {
		item, err := s.Categories.Get(ctx, a, *input.CategoryID.Value, a.Today().Month())
		if err != nil {
			return nil, err
		}
		set.Category = &item.Name
	}
	card.Set = set
	return card, nil
}

func (s Services) previewDelete(ctx context.Context, a actor.Actor, input idList) (any, error) {
	items, err := s.load(ctx, a, input.IDs)
	return newTransactionsCard("transaction_delete", items), err
}

func (s Services) deleteTransactions(ctx context.Context, a actor.Actor, input idList) (Result, error) {
	items, err := s.load(ctx, a, input.IDs)
	if err != nil {
		return Result{}, err
	}
	undoID, err := s.Transactions.DeleteMany(ctx, a, input.IDs)
	return saved("transactions_saved", newTransactionsCard("transaction_delete", items), undoID), err
}

func (s Services) createTransfer(ctx context.Context, a actor.Actor, input wallet.NewTransfer) (Result, error) {
	item, undoID, _, err := s.Wallets.CreateTransfer(ctx, a, input)
	if err != nil {
		return Result{}, err
	}
	return s.savedTransfer(ctx, a, item, undoID)
}

func (s Services) updateTransfer(ctx context.Context, a actor.Actor, input struct {
	byID
	wallet.TransferPatch
}) (Result, error) {
	item, undoID, err := s.Wallets.UpdateTransfer(ctx, a, input.ID, input.TransferPatch)
	if err != nil {
		return Result{}, err
	}
	return s.savedTransfer(ctx, a, item, undoID)
}

// savedTransfer adds the resulting balances to a stored transfer.
func (s Services) savedTransfer(ctx context.Context, a actor.Actor, item wallet.Transfer, undoID *uuid.UUID) (Result, error) {
	card := transferCard{Transfer: item}
	for id, target := range map[uuid.UUID]*wallet.Wallet{item.FromWalletID: &card.From, item.ToWalletID: &card.To} {
		detail, err := s.Wallets.Get(ctx, a, id, a.Today().Month())
		if err != nil {
			return Result{}, err
		}
		*target = detail.Wallet
	}
	return saved("transfer_saved", card, undoID), nil
}

func (s Services) previewAdjust(ctx context.Context, a actor.Actor, input adjustInput) (any, error) {
	detail, err := s.Wallets.Get(ctx, a, input.WalletID, a.Today().Month())
	if err != nil {
		return adjustCard{}, err
	}
	if detail.Balance == input.ActualBalance {
		return adjustCard{}, apperr.Invalid("actual_balance", "NO_DIFFERENCE")
	}
	return adjustCard{
		Operation: "wallet_adjust", Wallet: detail.Wallet, Before: detail.Balance,
		After: input.ActualBalance, Delta: input.ActualBalance - detail.Balance,
	}, nil
}

// prepareAdjust pins the balance the user is shown. If it changes before they agree,
// the service refuses instead of applying another difference.
func (s Services) prepareAdjust(ctx context.Context, a actor.Actor, arguments json.RawMessage) (Prepared, error) {
	var input adjustInput
	if err := json.Unmarshal(arguments, &input); err != nil {
		return Prepared{}, malformed(err.Error())
	}
	shown, err := s.previewAdjust(ctx, a, input)
	if err != nil {
		return Prepared{}, err
	}
	balance := shown.(adjustCard).Before
	input.ExpectedBalance = &balance
	stored, err := json.Marshal(input)
	return Prepared{Arguments: stored, Preview: shown}, err
}

func (s Services) adjustWallet(ctx context.Context, a actor.Actor, input adjustInput) (Result, error) {
	card, err := s.previewAdjust(ctx, a, input)
	if err != nil {
		return Result{}, err
	}
	_, undoID, _, err := s.Wallets.Adjust(ctx, a, wallet.NewAdjustment{
		WalletID: input.WalletID, ActualBalance: input.ActualBalance, ExpectedBalance: input.ExpectedBalance, Note: input.Note,
	})
	return saved("adjusted", card, undoID), err
}
