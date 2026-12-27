package receipt

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"

	"simo/server/internal/apperr"
	"simo/server/internal/money"
)

func TestSplitWinMartExample(t *testing.T) {
	food := uuid.New()
	shopping := uuid.New()

	shares, total, err := Split(Draft{
		Shop: "WinMart",
		Kind: "expense",
		Lines: []Line{
			{Name: "Thịt ba chỉ", Amount: money.FromUnits(92000), CategoryID: &food},
			{Name: "Sữa tươi", Amount: money.FromUnits(68000), CategoryID: &food},
			{Name: "Rau cải", Amount: money.FromUnits(35000), CategoryID: &food},
			{Name: "Trứng gà", Amount: money.FromUnits(45000), CategoryID: &food},
			{Name: "Nước giặt", Amount: money.FromUnits(110000), CategoryID: &shopping},
			{Name: "Khăn giấy", Amount: money.FromUnits(50000), CategoryID: &shopping},
		},
		Discount: money.FromUnits(15000),
	}, "VND")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != money.FromUnits(385000) {
		t.Fatalf("total = %s, want 385000", total)
	}
	if len(shares) != 2 {
		t.Fatalf("len(shares) = %d, want 2", len(shares))
	}
	if *shares[0].CategoryID != food || shares[0].Gross != money.FromUnits(240000) || shares[0].Amount != money.FromUnits(231000) {
		t.Fatalf("shares[0] = %+v, want food gross 240000 amount 231000", shares[0])
	}
	if *shares[1].CategoryID != shopping || shares[1].Gross != money.FromUnits(160000) || shares[1].Amount != money.FromUnits(154000) {
		t.Fatalf("shares[1] = %+v, want shopping gross 160000 amount 154000", shares[1])
	}
}

func TestSplitThreeEqualGroups(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	shares, total, err := Split(Draft{
		Kind: "expense",
		Lines: []Line{
			{Name: "A", Amount: money.FromUnits(10000), CategoryID: &a},
			{Name: "B", Amount: money.FromUnits(10000), CategoryID: &b},
			{Name: "C", Amount: money.FromUnits(10000), CategoryID: &c},
		},
		Discount: money.FromUnits(10000),
	}, "VND")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != money.FromUnits(20000) {
		t.Fatalf("total = %s, want 20000", total)
	}
	// Equal remainders: earlier group gets the extra 1 dong discount.
	want := []money.Amount{money.FromUnits(6666), money.FromUnits(6667), money.FromUnits(6667)}
	var sum money.Amount
	for i, s := range shares {
		if s.Amount != want[i] {
			t.Fatalf("shares[%d].Amount = %s, want %s", i, s.Amount, want[i])
		}
		sum += s.Amount
	}
	if sum != total {
		t.Fatalf("sum = %s, want %s", sum, total)
	}
}

func TestSplitFeesAndDiscount(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	shares, total, err := Split(Draft{
		Kind: "expense",
		Lines: []Line{
			{Name: "Item A", Amount: money.FromUnits(100000), CategoryID: &a},
			{Name: "Item B", Amount: money.FromUnits(50000), CategoryID: &b},
		},
		Discount: money.FromUnits(10000),
		Fees:     money.FromUnits(25000),
	}, "VND")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != money.FromUnits(165000) {
		t.Fatalf("total = %s, want 165000", total)
	}
	// Net diff = +15000: +10000 to A, +5000 to B.
	if shares[0].Amount != money.FromUnits(110000) || shares[1].Amount != money.FromUnits(55000) {
		t.Fatalf("got amounts %s and %s, want 110000 and 55000", shares[0].Amount, shares[1].Amount)
	}
}

func TestSplitNearMaxNoOverflow(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	shares, total, err := Split(Draft{
		Kind: "expense",
		Lines: []Line{
			{Name: "Big A", Amount: money.FromUnits(600_000_000), CategoryID: &a},
			{Name: "Big B", Amount: money.FromUnits(400_000_000), CategoryID: &b},
		},
		Discount: money.FromUnits(10_000_001),
	}, "VND")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != money.FromUnits(989_999_999) {
		t.Fatalf("total = %s, want 989999999", total)
	}
	if shares[0].Amount+shares[1].Amount != total {
		t.Fatalf("sum = %s, want %s", shares[0].Amount+shares[1].Amount, total)
	}
}

func TestSplitUSDCents(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	shares, total, err := Split(Draft{
		Kind: "expense",
		Lines: []Line{
			{Name: "Coffee", Amount: 500, CategoryID: &a}, // $5.00
			{Name: "Pastry", Amount: 500, CategoryID: &b}, // $5.00
		},
		Fees: 85, // $0.85
	}, "USD")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 1085 {
		t.Fatalf("total = %s, want 10.85", total)
	}
	if shares[0].Amount != 543 || shares[1].Amount != 542 {
		t.Fatalf("got %s and %s, want 5.43 and 5.42", shares[0].Amount, shares[1].Amount)
	}
}

func TestSplitZeroShareAndUncategorizedFirst(t *testing.T) {
	cat := uuid.New()
	shares, total, err := Split(Draft{
		Kind: "expense",
		Lines: []Line{
			{Name: "Main", Amount: money.FromUnits(100000), CategoryID: &cat},
			{Name: "Tiny", Amount: money.FromUnits(1), CategoryID: nil},
		},
		Discount: money.FromUnits(100000),
	}, "VND")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != money.FromUnits(1) {
		t.Fatalf("total = %s, want 1", total)
	}
	if shares[0].CategoryID != nil {
		t.Fatalf("expected uncategorized first, got %v", shares[0].CategoryID)
	}
	if shares[0].Amount != 0 || shares[1].Amount != money.FromUnits(1) {
		t.Fatalf("got %s and %s, want 0 and 1", shares[0].Amount, shares[1].Amount)
	}
}

func TestSplitValidationErrors(t *testing.T) {
	cat := uuid.New()
	cases := []struct {
		name  string
		draft Draft
	}{
		{
			name:  "no lines",
			draft: Draft{Kind: "expense"},
		},
		{
			name: "discount equals gross",
			draft: Draft{
				Kind:     "expense",
				Lines:    []Line{{Name: "A", Amount: money.FromUnits(10000), CategoryID: &cat}},
				Discount: money.FromUnits(10000),
			},
		},
		{
			name: "discount exceeds gross",
			draft: Draft{
				Kind:     "expense",
				Lines:    []Line{{Name: "A", Amount: money.FromUnits(10000), CategoryID: &cat}},
				Discount: money.FromUnits(15000),
			},
		},
		{
			name: "negative discount",
			draft: Draft{
				Kind:     "expense",
				Lines:    []Line{{Name: "A", Amount: money.FromUnits(10000)}},
				Discount: -100,
			},
		},
		{
			name: "invalid kind",
			draft: Draft{
				Kind:  "transfer",
				Lines: []Line{{Name: "A", Amount: money.FromUnits(10000)}},
			},
		},
		{
			name: "total exceeds max",
			draft: Draft{
				Kind:  "expense",
				Lines: []Line{{Name: "A", Amount: money.Max}},
				Fees:  money.Unit,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := Split(tc.draft, "VND")
			if !apperr.Is(err, apperr.ValidationFailed) {
				t.Fatalf("err = %v, want VALIDATION_FAILED", err)
			}
		})
	}
}

func TestSplitRandomizedSumInvariant(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 99))
	cats := make([]*uuid.UUID, 6)
	for i := 1; i < len(cats); i++ {
		id := uuid.New()
		cats[i] = &id
	}

	for iter := 0; iter < 500; iter++ {
		n := 1 + rng.IntN(15)
		lines := make([]Line, n)
		var gross money.Amount
		currency := "VND"
		step := money.Unit
		if iter%3 == 0 {
			currency = "USD"
			step = 1
		}
		for i := range lines {
			units := 1 + rng.Int64N(500000)
			amt := money.Amount(units) * step
			lines[i] = Line{
				Name:       "Item",
				Amount:     amt,
				CategoryID: cats[rng.IntN(len(cats))],
			}
			gross += amt
		}
		var discount, fees money.Amount
		if rng.IntN(2) == 0 {
			maxDisc := int64(gross/step) - 1
			if maxDisc > 0 {
				discount = money.Amount(rng.Int64N(maxDisc+1)) * step
			}
		}
		if rng.IntN(2) == 0 {
			fees = money.Amount(rng.Int64N(100000)) * step
		}
		if gross+fees-discount > money.Max {
			fees = 0
		}

		shares, total, err := Split(Draft{
			Kind:     "expense",
			Lines:    lines,
			Discount: discount,
			Fees:     fees,
		}, currency)
		if err != nil {
			t.Fatalf("iter %d: unexpected err: %v", iter, err)
		}
		var sum money.Amount
		for _, s := range shares {
			if s.Amount < 0 {
				t.Fatalf("iter %d: negative share %s", iter, s.Amount)
			}
			sum += s.Amount
		}
		if sum != total {
			t.Fatalf("iter %d: sum %s != total %s", iter, sum, total)
		}
	}
}

func TestNote(t *testing.T) {
	if got := Note("WinMart", []string{"Thịt ba chỉ", "Sữa tươi", "Rau cải"}); got != "WinMart: Thịt ba chỉ, Sữa tươi, Rau cải" {
		t.Fatalf("got %q", got)
	}
	if got := Note("WinMart", []string{"Sữa tươi"}); got != "WinMart: Sữa tươi" {
		t.Fatalf("got %q", got)
	}
	// Shop already present in single item (case & accent insensitive).
	if got := Note("Phở Hòa", []string{"pho hoa đặc biệt"}); got != "pho hoa đặc biệt" {
		t.Fatalf("got %q", got)
	}
	if got := Note("", []string{"Cà phê sữa"}); got != "Cà phê sữa" {
		t.Fatalf("got %q", got)
	}

	// Long list with Vietnamese accents truncated at last fitting item with ", …".
	var items []string
	for i := 0; i < 40; i++ {
		items = append(items, "Món hàng siêu thị đặc biệt")
	}
	got := Note("WinMart", items)
	if utf8.RuneCountInString(got) > MaxNote {
		t.Fatalf("len = %d > %d", utf8.RuneCountInString(got), MaxNote)
	}
	if !strings.HasSuffix(got, ", \u2026") {
		t.Fatalf("expected ', …' suffix, got %q", got)
	}
}
