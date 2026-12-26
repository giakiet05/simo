package export

import (
	"errors"
	"fmt"

	"github.com/xuri/excelize/v2"

	"simo-online/server/internal/money"
)

// renderExcel writes two sheets: a summary by category and every entry.
func renderExcel(data report) (_ []byte, err error) {
	file := excelize.NewFile()
	defer func() { err = errors.Join(err, file.Close()) }()
	w := data.words

	bold, err := file.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return nil, err
	}
	format := "#,##0.##"
	if data.currency == "VND" {
		format = "#,##0"
	}
	number, err := file.NewStyle(&excelize.Style{CustomNumFmt: &format})
	if err != nil {
		return nil, err
	}
	if err := file.SetSheetName("Sheet1", w.summary); err != nil {
		return nil, err
	}
	summary := [][]any{
		{w.title}, {fmt.Sprintf(w.period, data.from.Format("02/01/2006"), data.to.Format("02/01/2006"))}, {},
		{w.income, "", cell(data.income)}, {w.expense, "", cell(data.expense)}, {w.net, "", cell(data.income - data.expense)}, {},
		{w.kind, w.category, w.amount},
	}
	for _, item := range data.totals() {
		summary = append(summary, []any{item.kind, item.name, cell(item.amount)})
	}
	for index, values := range summary {
		if err := file.SetSheetRow(w.summary, fmt.Sprintf("A%d", index+1), &values); err != nil {
			return nil, err
		}
	}
	if _, err := file.NewSheet(w.entries); err != nil {
		return nil, err
	}
	// The stream writer keeps memory flat for long histories.
	stream, err := file.NewStreamWriter(w.entries)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(stream.SetColWidth(1, 2, 12), stream.SetColWidth(3, 3, 40), stream.SetColWidth(4, 6, 18)); err != nil {
		return nil, err
	}
	header := make([]any, 0, 6)
	for _, name := range data.header() {
		header = append(header, excelize.Cell{StyleID: bold, Value: name})
	}
	if err := stream.SetRow("A1", header); err != nil {
		return nil, err
	}
	for index, item := range data.rows {
		if err := stream.SetRow(fmt.Sprintf("A%d", index+2), []any{
			item.OccurredOn.Format("02/01/2006"), data.kind(item), item.Note, data.category(item), item.Wallet,
			excelize.Cell{StyleID: number, Value: cell(item.Amount)},
		}); err != nil {
			return nil, err
		}
	}
	if err := errors.Join(
		stream.Flush(),
		file.SetColWidth(w.summary, "A", "C", 24),
		file.SetCellStyle(w.summary, "A1", "A1", bold),
		file.SetCellStyle(w.summary, "A8", "C8", bold),
		file.SetCellStyle(w.summary, "C4", "C6", number),
		file.SetCellStyle(w.summary, "C9", fmt.Sprintf("C%d", len(summary)+1), number),
	); err != nil {
		return nil, err
	}
	buffer, err := file.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// cell converts to the only number type Excel has. Amounts below 10 billion with two
// decimals are exact in it.
func cell(amount money.Amount) float64 { return float64(amount) / float64(money.Unit) }
