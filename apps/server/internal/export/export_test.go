package export

import (
	"bytes"
	"encoding/csv"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/calendar"
	"simo-online/server/internal/money"
)

func sample(count int) report {
	food, salary := "Ăn uống", "Lương"
	rows := []row{
		{calendar.NewDate(2026, time.December, 1), "income", "Lương tháng 12", &salary, "Techcombank", money.FromUnits(20_000_000)},
		{calendar.NewDate(2026, time.December, 2), "expense", "Rút tiền", nil, "Techcombank", money.FromUnits(3_300)},
		{calendar.NewDate(2026, time.December, 2), "expense", "=HYPERLINK(\"x\")", nil, "Tiền mặt", money.FromUnits(10_000)},
	}
	for index := range count {
		rows = append(rows, row{
			calendar.NewDate(2026, time.December, 3).AddDays(index / 5), "expense",
			"Cơm gà xối mỡ quán đầu hẻm với nước mía thêm trứng 🍗", &food, "Tiền mặt", money.FromUnits(45_000),
		})
	}
	return newReport(rows, Request{}, actor.Actor{Currency: "VND", Language: "vi"})
}

func TestCSVIsReadableAndInert(t *testing.T) {
	data, err := renderCSV(sample(1))
	require.NoError(t, err)
	records, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\uFEFF")))).ReadAll()
	require.NoError(t, err)
	assert.Equal(t, []string{"Ngày", "Loại", "Nội dung", "Danh mục", "Ví", "Số tiền"}, records[0])
	assert.Equal(t, "Chưa phân loại", records[2][3])
	assert.True(t, strings.HasPrefix(records[3][2], "'="))
	assert.Equal(t, "45000", records[4][5])
}

func TestExcelHoldsNumbers(t *testing.T) {
	data, err := renderExcel(sample(10))
	require.NoError(t, err)
	file, err := excelize.OpenReader(bytes.NewReader(data))
	require.NoError(t, err)
	defer func() { require.NoError(t, file.Close()) }()
	assert.Equal(t, []string{"Tổng hợp", "Giao dịch"}, file.GetSheetList())
	net, err := file.GetCellValue("Tổng hợp", "C6", excelize.Options{RawCellValue: true})
	require.NoError(t, err)
	assert.Equal(t, "19536700", net)
	kind, err := file.GetCellType("Giao dịch", "F2")
	require.NoError(t, err)
	assert.Contains(t, []excelize.CellType{excelize.CellTypeNumber, excelize.CellTypeUnset}, kind)
}

func TestPDFSpansPages(t *testing.T) {
	data, err := renderPDF(sample(120))
	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(data, []byte("%PDF")))
	// Set EXPORT_SAMPLE_DIR to look at the result.
	if directory := os.Getenv("EXPORT_SAMPLE_DIR"); directory != "" {
		require.NoError(t, os.WriteFile(directory+"/sample.pdf", data, 0o600))
	}
}

func TestDisplay(t *testing.T) {
	assert.Equal(t, "1,234,567", display(money.FromUnits(1_234_567)))
	assert.Equal(t, "-1,234.50", display(-123_450))
	assert.Equal(t, "999", display(money.FromUnits(999)))
}
