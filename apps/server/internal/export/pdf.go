package export

import (
	"bytes"
	_ "embed" // fonts below
	"fmt"
	"strings"

	"codeberg.org/go-pdf/fpdf"

	"simo-online/server/internal/money"
)

//go:embed fonts/BeVietnamPro-Regular.ttf
var regularFont []byte

//go:embed fonts/BeVietnamPro-Bold.ttf
var boldFont []byte

const (
	family    = "Be Vietnam Pro"
	rowHeight = 7.0
)

// columnWidths fill the 180 mm between the margins of an A4 page.
var columnWidths = []float64{22, 14, 58, 32, 26, 28}

// renderPDF writes a summary followed by a table of every entry.
func renderPDF(data report) ([]byte, error) {
	w := data.words
	document := fpdf.New("P", "mm", "A4", "")
	document.AddUTF8FontFromBytes(family, "", regularFont)
	document.AddUTF8FontFromBytes(family, "B", boldFont)
	document.SetTitle(w.title, true)
	document.SetMargins(15, 15, 15)
	document.SetAutoPageBreak(false, 15)
	document.SetFooterFunc(func() {
		document.SetY(-12)
		document.SetFont(family, "", 8)
		document.SetTextColor(91, 103, 101)
		document.CellFormat(0, 6, fmt.Sprintf("Simo - %d", document.PageNo()), "", 0, "C", false, 0, "")
	})
	document.AddPage()
	document.SetFont(family, "B", 16)
	document.SetTextColor(11, 111, 103)
	document.CellFormat(0, 9, w.title, "", 1, "L", false, 0, "")
	document.SetFont(family, "", 10)
	document.SetTextColor(91, 103, 101)
	period := fmt.Sprintf(w.period, data.from.Format("02/01/2006"), data.to.Format("02/01/2006"))
	document.CellFormat(0, 7, period, "", 1, "L", false, 0, "")
	document.Ln(3)

	line := func(label string, amount money.Amount, style string) {
		document.SetFont(family, style, 10)
		document.SetTextColor(22, 33, 31)
		document.CellFormat(120, rowHeight, clip(document, label, 118), "", 0, "L", false, 0, "")
		document.CellFormat(60, rowHeight, display(amount), "", 1, "R", false, 0, "")
	}
	line(w.income, data.income, "B")
	line(w.expense, data.expense, "B")
	line(w.net, data.income-data.expense, "B")
	document.Ln(3)
	for _, item := range data.totals() {
		ensureRoom(document)
		line(item.kind+": "+item.name, item.amount, "")
	}
	document.Ln(5)

	ensureRoom(document)
	tableHeader(document, data.header())
	for _, item := range data.rows {
		if ensureRoom(document) {
			tableHeader(document, data.header())
		}
		cells := []string{
			item.OccurredOn.Format("02/01/2006"), data.kind(item), item.Note, data.category(item), item.Wallet, display(item.Amount),
		}
		tableRow(document, cells, "B", false)
	}
	var buffer bytes.Buffer
	err := document.Output(&buffer)
	return buffer.Bytes(), err
}

// ensureRoom starts a new page when the next row does not fit.
func ensureRoom(document *fpdf.Fpdf) bool {
	if document.GetY()+2*rowHeight < 282 {
		return false
	}
	document.AddPage()
	return true
}

func tableHeader(document *fpdf.Fpdf, names []string) {
	document.SetFont(family, "B", 9)
	document.SetTextColor(22, 33, 31)
	document.SetFillColor(221, 235, 233)
	tableRow(document, names, "", true)
	document.SetFont(family, "", 9)
	document.SetDrawColor(227, 233, 232)
}

func tableRow(document *fpdf.Fpdf, cells []string, border string, fill bool) {
	for index, text := range cells {
		align := "L"
		if index == len(cells)-1 {
			align = "R"
		}
		document.CellFormat(columnWidths[index], rowHeight, clip(document, text, columnWidths[index]-2), border, 0, align, fill, 0, "")
	}
	document.Ln(rowHeight)
}

// clip shortens text to a width in millimetres. Characters the font lacks, such as
// emoji, are replaced because they would corrupt the page.
func clip(document *fpdf.Fpdf, text string, width float64) string {
	text = strings.Map(func(char rune) rune {
		if char > 0x2FFF || char < 0x20 {
			return ' '
		}
		return char
	}, text)
	if document.GetStringWidth(text) <= width {
		return text
	}
	chars := []rune(text)
	for len(chars) > 0 && document.GetStringWidth(string(chars)+"...") > width {
		chars = chars[:len(chars)-1]
	}
	return string(chars) + "..."
}

// display groups thousands, for example 1,234,567 or 1,234.50.
func display(amount money.Amount) string {
	whole, fraction, hasFraction := strings.Cut(amount.Abs().String(), ".")
	var builder strings.Builder
	if amount < 0 {
		builder.WriteByte('-')
	}
	for index, digit := range whole {
		if index > 0 && (len(whole)-index)%3 == 0 {
			builder.WriteByte(',')
		}
		builder.WriteRune(digit)
	}
	if hasFraction {
		builder.WriteString("." + (fraction + "0")[:2])
	}
	return builder.String()
}
