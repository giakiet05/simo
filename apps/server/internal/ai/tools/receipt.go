package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/ai/receipt"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/money"
	"simo/server/internal/page"
	"simo/server/internal/transaction"
	"simo/server/internal/wallet"
)

const receiptDuplicateLimit = 100

// receiptInput is the argument sent by the model to receipt_create.
type receiptInput struct {
	Shop         string          `json:"shop"`
	Kind         string          `json:"kind"`
	OccurredOn   *calendar.Date  `json:"occurred_on"`
	WalletID     *uuid.UUID      `json:"wallet_id"`
	Lines        []receiptLineIn `json:"lines"`
	Discounts    []money.Amount  `json:"discounts"`
	Fees         []money.Amount  `json:"fees"`
	PrintedTotal *money.Amount   `json:"printed_total"`
	Replaces     *uuid.UUID      `json:"replaces"`
}

// receiptLineIn is one item read by the model from a receipt photo.
type receiptLineIn struct {
	Name       string       `json:"name"`
	Amount     money.Amount `json:"amount"`
	CategoryID *uuid.UUID   `json:"category_id"`
}

// receiptEdit is the edited receipt body sent by a client when confirming.
type receiptEdit struct {
	Shop         string            `json:"shop"`
	Kind         string            `json:"kind"`
	OccurredOn   calendar.Date     `json:"occurred_on"`
	WalletID     uuid.UUID         `json:"wallet_id"`
	Lines        []receiptLineView `json:"lines"`
	Discount     money.Amount      `json:"discount"`
	Fees         money.Amount      `json:"fees"`
	PrintedTotal *money.Amount     `json:"printed_total"`
}

// receiptRef is a display reference to a wallet or category inside a receipt card.
type receiptRef struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Icon  string    `json:"icon"`
	Color string    `json:"color"`
}

// receiptLineView is one line item stored in the receipt card payload.
type receiptLineView struct {
	Name       string       `json:"name"`
	Amount     money.Amount `json:"amount"`
	CategoryID *uuid.UUID   `json:"category_id"`
}

// receiptGroup is one category group stored in the receipt card payload.
type receiptGroup struct {
	Category *receiptRef  `json:"category"`
	Names    []string     `json:"names"`
	Gross    money.Amount `json:"gross"`
	Amount   money.Amount `json:"amount"`
}

// receiptDuplicate describes existing transactions that look like the same receipt.
type receiptDuplicate struct {
	OccurredOn     calendar.Date `json:"occurred_on"`
	Amount         money.Amount  `json:"amount"`
	TransactionIDs []uuid.UUID   `json:"transaction_ids"`
}

// receiptView is both the receipt card payload and the stored arguments of a
// pending or settled receipt_create action.
type receiptView struct {
	Shop         string            `json:"shop"`
	Kind         string            `json:"kind"`
	OccurredOn   calendar.Date     `json:"occurred_on"`
	Wallet       receiptRef        `json:"wallet"`
	Lines        []receiptLineView `json:"lines"`
	Groups       []receiptGroup    `json:"groups"`
	Discount     money.Amount      `json:"discount"`
	Fees         money.Amount      `json:"fees"`
	Total        money.Amount      `json:"total"`
	PrintedTotal *money.Amount     `json:"printed_total"`
	Duplicate    *receiptDuplicate `json:"duplicate"`
}

// receiptTool defines the receipt_create tool that turns a scanned receipt into
// a pending proposal for the user to review and confirm.
func (s Services) receiptTool() *Tool {
	tool := define("receipt_create",
		"Create a receipt proposal from a photo or update a pending one. Nothing is saved until the user confirms.",
		fields{
			"shop!":             "Short name of the shop or receiver, as people call it.",
			"kind":              "enum(expense,income) Omit for an expense.",
			"occurred_on":       "YYYY-MM-DD as printed. Omit when it is not readable.",
			"wallet_id":         "Only when the user or the photo names one.",
			"lines!":            "One entry per product. One single entry when only a total is shown.",
			"lines.name!":       "Readable name in normal case, without codes.",
			"lines.amount!":     "Line total as printed, after its own discount.",
			"lines.category_id": "Best matching category of the same kind. Omit when unsure.",
			"discounts":         "Each reduction printed below the lines, separately and positive.",
			"fees":              "Each tax, service or shipping amount added on top of the lines, separately. Never tax that is already included.",
			"printed_total":     "Amount to pay as printed. Not the cash given or the change.",
			"replaces":          "Action id of the pending receipt this one corrects.",
		},
		func(context.Context, actor.Actor, receiptInput) (Result, error) {
			return Result{}, malformed("receipt_create must be confirmed before running")
		},
	)
	tool.Writes = true
	tool.Confirm = true
	tool.prepare = func(ctx context.Context, a actor.Actor, arguments json.RawMessage) (Prepared, error) {
		if err := verify(arguments, tool.Schema); err != nil {
			return Prepared{}, err
		}
		return s.prepareReceipt(ctx, a, arguments)
	}
	tool.revise = s.reviseReceipt
	tool.run = s.runReceipt
	return tool
}

// prepareReceipt validates model arguments, applies safe fallbacks, computes the
// split, and checks for possible duplicates.
func (s Services) prepareReceipt(ctx context.Context, a actor.Actor, arguments json.RawMessage) (Prepared, error) {
	var input receiptInput
	if err := json.Unmarshal(arguments, &input); err != nil {
		return Prepared{}, malformed(err.Error())
	}

	kind := input.Kind
	if kind == "" {
		kind = category.Expense
	}
	if kind != category.Expense && kind != category.Income {
		return Prepared{}, apperr.Invalid("kind", "INVALID")
	}

	today := a.Today()
	occurredOn := today
	if input.OccurredOn != nil && !input.OccurredOn.After(today) {
		occurredOn = *input.OccurredOn
	}

	wallets, err := s.Wallets.List(ctx, a)
	if err != nil {
		return Prepared{}, err
	}
	chosenWallet, ok := pickWallet(wallets.Items, input.WalletID)
	if !ok {
		return Prepared{}, apperr.Invalid("wallet_id", "REQUIRED")
	}

	cats, err := s.Categories.List(ctx, a, occurredOn.Month())
	if err != nil {
		return Prepared{}, err
	}
	catByID := map[uuid.UUID]category.Category{}
	for _, c := range cats {
		if c.Kind == kind {
			catByID[c.ID] = c
		}
	}

	var discount money.Amount
	for _, d := range input.Discounts {
		if d < 0 || d > money.MaxTotal {
			return Prepared{}, apperr.Invalid("discounts", "OUT_OF_RANGE")
		}
		discount += d
	}
	var fees money.Amount
	for _, f := range input.Fees {
		if f < 0 || f > money.MaxTotal {
			return Prepared{}, apperr.Invalid("fees", "OUT_OF_RANGE")
		}
		fees += f
	}

	lines := make([]receipt.Line, len(input.Lines))
	for i, line := range input.Lines {
		var catID *uuid.UUID
		if line.CategoryID != nil {
			if _, ok := catByID[*line.CategoryID]; ok {
				id := *line.CategoryID
				catID = &id
			}
		}
		lines[i] = receipt.Line{
			Name:       clipRunes(strings.TrimSpace(line.Name), receipt.MaxLineName),
			Amount:     line.Amount,
			CategoryID: catID,
		}
	}

	draft := receipt.Draft{
		Shop:         clipRunes(strings.TrimSpace(input.Shop), receipt.MaxShop),
		Kind:         kind,
		OccurredOn:   occurredOn,
		WalletID:     chosenWallet.ID,
		Lines:        lines,
		Discount:     discount,
		Fees:         fees,
		PrintedTotal: input.PrintedTotal,
	}

	view, err := s.buildReceiptView(ctx, a, draft, chosenWallet, catByID)
	if err != nil {
		return Prepared{}, err
	}
	encoded, err := json.Marshal(view)
	if err != nil {
		return Prepared{}, fmt.Errorf("encode receipt view: %w", err)
	}
	return Prepared{Arguments: encoded, Preview: view, Card: "receipt", Replaces: input.Replaces}, nil
}

// reviseReceipt strictly validates a user-edited receipt before confirmation.
func (s Services) reviseReceipt(ctx context.Context, a actor.Actor, edited json.RawMessage) (Prepared, error) {
	var input receiptEdit
	dec := json.NewDecoder(bytes.NewReader(edited))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		return Prepared{}, malformed("invalid receipt arguments: " + err.Error())
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return Prepared{}, malformed("invalid receipt arguments")
	}

	if input.Kind != category.Expense && input.Kind != category.Income {
		return Prepared{}, apperr.Invalid("kind", "INVALID")
	}
	if input.OccurredOn.IsZero() || input.OccurredOn.After(a.Today()) {
		return Prepared{}, apperr.Invalid("occurred_on", "OUT_OF_RANGE")
	}

	wallets, err := s.Wallets.List(ctx, a)
	if err != nil {
		return Prepared{}, err
	}
	var chosenWallet wallet.Wallet
	foundWallet := false
	for _, w := range wallets.Items {
		if w.ID == input.WalletID {
			chosenWallet = w
			foundWallet = true
			break
		}
	}
	if !foundWallet {
		return Prepared{}, apperr.Invalid("wallet_id", "NOT_FOUND")
	}

	cats, err := s.Categories.List(ctx, a, input.OccurredOn.Month())
	if err != nil {
		return Prepared{}, err
	}
	catByID := map[uuid.UUID]category.Category{}
	for _, c := range cats {
		if c.Kind == input.Kind {
			catByID[c.ID] = c
		}
	}

	lines := make([]receipt.Line, len(input.Lines))
	for i, line := range input.Lines {
		if line.CategoryID != nil {
			if _, ok := catByID[*line.CategoryID]; !ok {
				return Prepared{}, apperr.Invalid("category_id", "NOT_FOUND")
			}
		}
		lines[i] = receipt.Line{
			Name:       strings.TrimSpace(line.Name),
			Amount:     line.Amount,
			CategoryID: line.CategoryID,
		}
	}

	draft := receipt.Draft{
		Shop:         strings.TrimSpace(input.Shop),
		Kind:         input.Kind,
		OccurredOn:   input.OccurredOn,
		WalletID:     chosenWallet.ID,
		Lines:        lines,
		Discount:     input.Discount,
		Fees:         input.Fees,
		PrintedTotal: input.PrintedTotal,
	}

	view, err := s.buildReceiptView(ctx, a, draft, chosenWallet, catByID)
	if err != nil {
		return Prepared{}, err
	}
	encoded, err := json.Marshal(view)
	if err != nil {
		return Prepared{}, fmt.Errorf("encode revised receipt: %w", err)
	}
	return Prepared{Arguments: encoded, Preview: view, Card: "receipt"}, nil
}

// runReceipt executes a confirmed receipt_create action by creating one transaction
// per non-zero category share in a single batch.
func (s Services) runReceipt(ctx context.Context, a actor.Actor, arguments json.RawMessage, _ bool) (Result, error) {
	var view receiptView
	if err := json.Unmarshal(arguments, &view); err != nil {
		return Result{}, malformed("invalid stored receipt: " + err.Error())
	}
	lines := make([]receipt.Line, len(view.Lines))
	for i, line := range view.Lines {
		lines[i] = receipt.Line{Name: line.Name, Amount: line.Amount, CategoryID: line.CategoryID}
	}
	shares, total, err := receipt.Split(receipt.Draft{
		Shop:         view.Shop,
		Kind:         view.Kind,
		OccurredOn:   view.OccurredOn,
		WalletID:     view.Wallet.ID,
		Lines:        lines,
		Discount:     view.Discount,
		Fees:         view.Fees,
		PrintedTotal: view.PrintedTotal,
	}, a.Currency)
	if err != nil {
		return Result{}, err
	}

	walletID := view.Wallet.ID
	occurredOn := view.OccurredOn
	inputs := make([]transaction.New, 0, len(shares))
	for _, share := range shares {
		if share.Amount <= 0 {
			continue
		}
		inputs = append(inputs, transaction.New{
			Kind:       view.Kind,
			Amount:     share.Amount,
			Note:       receipt.Note(view.Shop, share.Names),
			WalletID:   &walletID,
			CategoryID: share.CategoryID,
			OccurredOn: &occurredOn,
		})
	}
	items, undoID, err := s.Transactions.CreateMany(ctx, a, inputs)
	if err != nil {
		return Result{}, err
	}
	return saved("transactions_saved", transactionsCard{
		Operation: "receipt_create",
		Items:     items,
		Count:     len(items),
		Total:     total,
	}, undoID), nil
}

// buildReceiptView runs receipt.Split, attaches wallet/category display info, and
// checks for suspected duplicates on the same day.
func (s Services) buildReceiptView(ctx context.Context, a actor.Actor, draft receipt.Draft, w wallet.Wallet, catByID map[uuid.UUID]category.Category) (receiptView, error) {
	shares, total, err := receipt.Split(draft, a.Currency)
	if err != nil {
		return receiptView{}, err
	}

	lineViews := make([]receiptLineView, len(draft.Lines))
	for i, line := range draft.Lines {
		lineViews[i] = receiptLineView{Name: line.Name, Amount: line.Amount, CategoryID: line.CategoryID}
	}

	groups := make([]receiptGroup, len(shares))
	for i, share := range shares {
		var ref *receiptRef
		if share.CategoryID != nil {
			if c, ok := catByID[*share.CategoryID]; ok {
				ref = &receiptRef{ID: c.ID, Name: c.Name, Icon: c.Icon, Color: c.Color}
			}
		}
		groups[i] = receiptGroup{
			Category: ref,
			Names:    share.Names,
			Gross:    share.Gross,
			Amount:   share.Amount,
		}
	}

	duplicate, err := s.findReceiptDuplicate(ctx, a, draft.OccurredOn, draft.Kind, total, shares)
	if err != nil {
		return receiptView{}, err
	}

	return receiptView{
		Shop:         draft.Shop,
		Kind:         draft.Kind,
		OccurredOn:   draft.OccurredOn,
		Wallet:       receiptRef{ID: w.ID, Name: w.Name, Icon: w.Icon, Color: w.Color},
		Lines:        lineViews,
		Groups:       groups,
		Discount:     draft.Discount,
		Fees:         draft.Fees,
		Total:        total,
		PrintedTotal: draft.PrintedTotal,
		Duplicate:    duplicate,
	}, nil
}

// findReceiptDuplicate checks whether the same day and kind already has a single
// transaction equal to total, or a set of transactions matching every non-zero group.
func (s Services) findReceiptDuplicate(ctx context.Context, a actor.Actor, day calendar.Date, kind string, total money.Amount, shares []receipt.Share) (*receiptDuplicate, error) {
	list, err := s.Transactions.List(ctx, a, transaction.Filter{
		From: &day,
		To:   &day,
		Kind: kind,
	}, page.Request{Limit: receiptDuplicateLimit})
	if err != nil {
		return nil, err
	}
	if len(list.Items) == 0 {
		return nil, nil
	}

	// Single transaction matching the receipt total.
	for _, item := range list.Items {
		if item.Amount == total {
			return &receiptDuplicate{
				OccurredOn:     day,
				Amount:         total,
				TransactionIDs: []uuid.UUID{item.ID},
			}, nil
		}
	}

	// Distinct transactions matching every non-zero share amount.
	used := make([]bool, len(list.Items))
	var matched []uuid.UUID
	for _, share := range shares {
		if share.Amount <= 0 {
			continue
		}
		found := false
		for i, item := range list.Items {
			if !used[i] && item.Amount == share.Amount {
				used[i] = true
				matched = append(matched, item.ID)
				found = true
				break
			}
		}
		if !found {
			return nil, nil
		}
	}
	if len(matched) == 0 {
		return nil, nil
	}
	return &receiptDuplicate{
		OccurredOn:     day,
		Amount:         total,
		TransactionIDs: matched,
	}, nil
}

// pickWallet selects the requested wallet if present, otherwise the default wallet.
func pickWallet(wallets []wallet.Wallet, requested *uuid.UUID) (wallet.Wallet, bool) {
	if requested != nil {
		for _, w := range wallets {
			if w.ID == *requested {
				return w, true
			}
		}
	}
	for _, w := range wallets {
		if w.IsDefault {
			return w, true
		}
	}
	if len(wallets) > 0 {
		return wallets[0], true
	}
	return wallet.Wallet{}, false
}

// clipRunes truncates text to at most limit runes without splitting a character.
func clipRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	var b strings.Builder
	count := 0
	for _, r := range text {
		if count >= limit {
			break
		}
		b.WriteRune(r)
		count++
	}
	return b.String()
}
