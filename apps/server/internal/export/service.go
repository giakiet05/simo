// Package export writes income and expenses to Excel, PDF or CSV files.
package export

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"slices"
	"strings"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/money"
	"simo/server/internal/postgres"
)

// Request is what to export. Nil dates mean no limit on that side.
type Request struct {
	Format string
	From   *calendar.Date
	To     *calendar.Date
}

// File is a finished export.
type File struct {
	Name        string
	ContentType string
	Data        []byte
}

// row is one line of the export.
type row struct {
	OccurredOn calendar.Date
	Kind       string
	Note       string
	Category   *string
	Wallet     string
	Amount     money.Amount
}

// report is the data every format renders.
type report struct {
	rows     []row
	from, to calendar.Date
	income   money.Amount
	expense  money.Amount
	currency string
	words    words
}

// words are the texts of a report in the user's language.
type words struct {
	title, period, date, kind, note, category, wallet, amount string
	income, expense, refund, net, none, summary, entries      string
}

var languages = map[string]words{
	"vi": {
		title: "Báo cáo thu chi", period: "Từ %s đến %s", date: "Ngày", kind: "Loại", note: "Nội dung", category: "Danh mục",
		wallet: "Ví", amount: "Số tiền", income: "Thu", expense: "Chi", refund: "Hoàn tiền", net: "Còn lại",
		none: "Chưa phân loại", summary: "Tổng hợp", entries: "Giao dịch",
	},
	"en": {
		title: "Income and expenses", period: "From %s to %s", date: "Date", kind: "Type", note: "Description", category: "Category",
		wallet: "Wallet", amount: "Amount", income: "Income", expense: "Expense", refund: "Refund", net: "Net",
		none: "Uncategorized", summary: "Summary", entries: "Entries",
	},
}

// renderers maps a format to its content type and writer.
var renderers = map[string]struct {
	contentType string
	render      func(report) ([]byte, error)
}{
	"xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", renderExcel},
	"pdf":  {"application/pdf", renderPDF},
	"csv":  {"text/csv; charset=utf-8", renderCSV},
}

// Service builds export files.
type Service struct{ pool postgres.Pool }

// NewService creates the export service.
func NewService(pool postgres.Pool) *Service { return &Service{pool: pool} }

// Validate checks a request without building the file.
func (r Request) Validate() error {
	var check apperr.Checker
	_, known := renderers[r.Format]
	check.Require(known, "format", "INVALID")
	check.Require(r.From == nil || r.To == nil || !r.To.Before(*r.From), "to", "BEFORE_FROM")
	return check.Err()
}

// Create builds a file with everything that counts as income or expense.
func (s *Service) Create(ctx context.Context, a actor.Actor, request Request) (File, error) {
	if err := request.Validate(); err != nil {
		return File{}, err
	}
	rows, err := postgres.All[row](ctx, s.pool, `
		SELECT t.occurred_on, t.kind, t.note, c.name AS category, w.name AS wallet, t.amount
		FROM transactions t
		JOIN wallets w ON w.id = t.wallet_id
		LEFT JOIN categories c ON c.id = t.category_id
		WHERE t.user_id = $1 AND ($2::date IS NULL OR t.occurred_on >= $2) AND ($3::date IS NULL OR t.occurred_on <= $3)
		ORDER BY t.occurred_on, t.created_at, t.id`, a.UserID, request.From, request.To)
	if err != nil {
		return File{}, err
	}
	data := newReport(rows, request, a)
	renderer := renderers[request.Format]
	content, err := renderer.render(data)
	if err != nil {
		return File{}, fmt.Errorf("render %s export: %w", request.Format, err)
	}
	name := fmt.Sprintf("simo_%s_%s.%s", data.from, data.to, request.Format)
	return File{Name: name, ContentType: renderer.contentType, Data: content}, nil
}

// newReport adds totals and fills open dates from the data.
func newReport(rows []row, request Request, a actor.Actor) report {
	result := report{rows: rows, from: a.Today(), to: a.Today(), currency: a.Currency, words: languages[a.Language]}
	if len(rows) > 0 {
		result.from, result.to = rows[0].OccurredOn, rows[len(rows)-1].OccurredOn
	}
	if request.From != nil {
		result.from = *request.From
	}
	if request.To != nil {
		result.to = *request.To
	}
	for _, item := range rows {
		switch item.Kind {
		case "income":
			result.income += item.Amount
		case "refund":
			result.expense -= item.Amount
		default:
			result.expense += item.Amount
		}
	}
	return result
}

func (r report) kind(item row) string {
	switch item.Kind {
	case "income":
		return r.words.income
	case "refund":
		return r.words.refund
	default:
		return r.words.expense
	}
}

func (r report) category(item row) string {
	if item.Category == nil {
		return r.words.none
	}
	return *item.Category
}

func (r report) header() []string {
	w := r.words
	return []string{w.date, w.kind, w.note, w.category, w.wallet, w.amount}
}

// categoryTotal is one line of the summary.
type categoryTotal struct {
	kind, name string
	amount     money.Amount
}

// totals sums each category, income first, largest first.
func (r report) totals() []categoryTotal {
	index := map[[2]string]int{}
	var result []categoryTotal
	for _, item := range r.rows {
		groupKind := item.Kind
		delta := item.Amount
		if item.Kind == "refund" {
			groupKind = "expense"
			delta = -item.Amount
		}
		key := [2]string{groupKind, r.category(item)}
		position, found := index[key]
		if !found {
			position = len(result)
			index[key] = position
			label := r.words.expense
			if groupKind == "income" {
				label = r.words.income
			}
			result = append(result, categoryTotal{kind: label, name: key[1]})
		}
		result[position].amount += delta
	}
	slices.SortStableFunc(result, func(x, y categoryTotal) int {
		if x.kind != y.kind {
			if x.kind == r.words.income {
				return -1
			}
			return 1
		}
		return int((y.amount - x.amount) / max(1, (y.amount-x.amount).Abs()))
	})
	return result
}

// renderCSV writes UTF-8 with a byte order mark, which Excel needs to show Vietnamese.
func renderCSV(data report) ([]byte, error) {
	var buffer bytes.Buffer
	buffer.WriteString("\uFEFF")
	writer := csv.NewWriter(&buffer)
	records := [][]string{data.header()}
	for _, item := range data.rows {
		records = append(records, []string{
			item.OccurredOn.String(), data.kind(item), inert(item.Note), inert(data.category(item)), inert(item.Wallet), item.Amount.String(),
		})
	}
	err := writer.WriteAll(records)
	return buffer.Bytes(), err
}

// inert stops spreadsheets from running text that looks like a formula.
func inert(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}
