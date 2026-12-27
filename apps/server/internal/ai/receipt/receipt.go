// Package receipt validates receipt drafts, splits discounts and fees across
// category groups, and formats transaction notes.
package receipt

import (
	"math/big"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/fold"
	"simo/server/internal/money"
)

const (
	// MaxLines is the maximum number of items allowed on one receipt.
	MaxLines = 100
	// MaxLineName is the maximum rune length of an item name.
	MaxLineName = 200
	// MaxShop is the maximum rune length of a shop name.
	MaxShop = 100
	// MaxNote is the maximum rune length of a generated transaction note.
	MaxNote = 500
)

// Line is a single item read from a receipt or edited by the user.
type Line struct {
	Name       string
	Amount     money.Amount
	CategoryID *uuid.UUID
}

// Draft is a receipt as read by the model or edited by the user.
type Draft struct {
	Shop         string
	Kind         string
	OccurredOn   calendar.Date
	WalletID     uuid.UUID
	Lines        []Line
	Discount     money.Amount
	Fees         money.Amount
	PrintedTotal *money.Amount
}

// Share is one category group on a receipt with its gross and final amount.
type Share struct {
	CategoryID *uuid.UUID
	Names      []string
	Gross      money.Amount
	Amount     money.Amount
}

// Split validates the draft, groups lines by category, and spreads discount and
// fees across the groups. The shares always add up to total.
func Split(draft Draft, currency string) (shares []Share, total money.Amount, err error) {
	var check apperr.Checker
	shop := strings.TrimSpace(draft.Shop)
	check.Text(shop, "shop", false, MaxShop)
	check.Require(draft.Kind == "expense" || draft.Kind == "income", "kind", "INVALID")
	check.Require(len(draft.Lines) > 0, "lines", "REQUIRED")
	check.Require(len(draft.Lines) <= MaxLines, "lines", "TOO_MANY")
	check.Require(draft.Discount >= 0 && draft.Discount <= money.MaxTotal, "discount", "OUT_OF_RANGE")
	check.Require(draft.Fees >= 0 && draft.Fees <= money.MaxTotal, "fees", "OUT_OF_RANGE")

	var gross money.Amount
	for _, line := range draft.Lines {
		name := strings.TrimSpace(line.Name)
		check.Text(name, "lines", true, MaxLineName)
		check.Require(line.Amount > 0 && line.Amount <= money.Max, "lines", "OUT_OF_RANGE")
		gross += line.Amount
	}
	if err := check.Err(); err != nil {
		return nil, 0, err
	}

	total = gross + draft.Fees - draft.Discount
	check.Require(total > 0 && total <= money.Max, "total", "OUT_OF_RANGE")
	if err := check.Err(); err != nil {
		return nil, 0, err
	}

	step := smallestUnit(draft, currency)
	groups := groupLines(draft.Lines)
	diff := draft.Fees - draft.Discount
	if diff != 0 {
		distribute(groups, gross, diff, step)
	}

	return groups, total, nil
}

// smallestUnit returns the rounding step for the receipt: 1 dong for whole-dong
// VND receipts, and 0.01 for other currencies or VND receipts with fractional amounts.
func smallestUnit(draft Draft, currency string) money.Amount {
	if !strings.EqualFold(currency, "VND") {
		return 1
	}
	if draft.Discount%money.Unit != 0 || draft.Fees%money.Unit != 0 {
		return 1
	}
	for _, line := range draft.Lines {
		if line.Amount%money.Unit != 0 {
			return 1
		}
	}
	return money.Unit
}

// groupLines merges lines by category and orders uncategorized first, then largest gross first.
func groupLines(lines []Line) []Share {
	type bucket struct {
		share    Share
		firstIdx int
	}
	byKey := make(map[uuid.UUID]int, len(lines))
	uncatIdx := -1
	buckets := make([]bucket, 0, len(lines))

	for i, line := range lines {
		name := strings.TrimSpace(line.Name)
		idx := -1
		if line.CategoryID == nil {
			if uncatIdx == -1 {
				uncatIdx = len(buckets)
				buckets = append(buckets, bucket{firstIdx: i})
			}
			idx = uncatIdx
		} else {
			if existing, ok := byKey[*line.CategoryID]; ok {
				idx = existing
			} else {
				id := *line.CategoryID
				idx = len(buckets)
				byKey[id] = idx
				buckets = append(buckets, bucket{
					share:    Share{CategoryID: &id},
					firstIdx: i,
				})
			}
		}
		buckets[idx].share.Names = append(buckets[idx].share.Names, name)
		buckets[idx].share.Gross += line.Amount
		buckets[idx].share.Amount += line.Amount
	}

	sort.Slice(buckets, func(i, j int) bool {
		a, b := buckets[i], buckets[j]
		if (a.share.CategoryID == nil) != (b.share.CategoryID == nil) {
			return a.share.CategoryID == nil
		}
		if a.share.Gross != b.share.Gross {
			return a.share.Gross > b.share.Gross
		}
		return a.firstIdx < b.firstIdx
	})

	shares := make([]Share, len(buckets))
	for i, b := range buckets {
		shares[i] = b.share
	}
	return shares
}

// distribute spreads diff across shares proportionally to each share's Gross
// using largest-remainder allocation in increments of step.
func distribute(shares []Share, gross, diff, step money.Amount) {
	sign := money.Amount(1)
	absDiff := diff
	if diff < 0 {
		sign = -1
		absDiff = -diff
	}

	units := int64(absDiff / step)
	bigUnits := big.NewInt(units)
	bigGross := big.NewInt(int64(gross))

	type part struct {
		idx int
		rem *big.Int
	}
	alloc := make([]int64, len(shares))
	parts := make([]part, len(shares))
	var used int64

	for i, s := range shares {
		num := new(big.Int).Mul(bigUnits, big.NewInt(int64(s.Gross)))
		quo, rem := new(big.Int).QuoRem(num, bigGross, new(big.Int))
		q := quo.Int64()
		alloc[i] = q
		used += q
		parts[i] = part{idx: i, rem: rem}
	}

	leftover := units - used
	if leftover > 0 {
		sort.Slice(parts, func(i, j int) bool {
			cmp := parts[i].rem.Cmp(parts[j].rem)
			if cmp != 0 {
				return cmp > 0
			}
			return parts[i].idx < parts[j].idx
		})
		for i := int64(0); i < leftover; i++ {
			alloc[parts[i].idx]++
		}
	}

	for i := range shares {
		shares[i].Amount = shares[i].Gross + sign*money.Amount(alloc[i])*step
	}
}

// Note describes the lines of one share as a transaction note.
func Note(shop string, names []string) string {
	shop = strings.TrimSpace(shop)
	clean := make([]string, 0, len(names))
	for _, n := range names {
		if trimmed := strings.TrimSpace(n); trimmed != "" {
			clean = append(clean, trimmed)
		}
	}
	if len(clean) == 0 {
		return truncateRunes(shop, MaxNote)
	}

	if len(clean) == 1 {
		item := clean[0]
		if shop == "" || strings.Contains(fold.String(item), fold.String(shop)) {
			return truncateRunes(item, MaxNote)
		}
		return truncateRunes(shop+": "+item, MaxNote)
	}

	prefix := ""
	if shop != "" {
		prefix = shop + ": "
	}
	full := prefix + strings.Join(clean, ", ")
	if utf8.RuneCountInString(full) <= MaxNote {
		return full
	}

	const ellipsis = ", \u2026"
	ellipsisRunes := utf8.RuneCountInString(ellipsis)
	var b strings.Builder
	b.WriteString(prefix)
	b.WriteString(clean[0])
	used := utf8.RuneCountInString(prefix) + utf8.RuneCountInString(clean[0])
	if used+ellipsisRunes > MaxNote {
		return truncateRunes(prefix+clean[0], MaxNote)
	}
	for _, item := range clean[1:] {
		add := 2 + utf8.RuneCountInString(item)
		if used+add+ellipsisRunes > MaxNote {
			break
		}
		b.WriteString(", ")
		b.WriteString(item)
		used += add
	}
	b.WriteString(ellipsis)
	return b.String()
}

// truncateRunes shortens text to at most limit runes, appending an ellipsis if cut.
func truncateRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	if limit <= 1 {
		return "\u2026"
	}
	var b strings.Builder
	count := 0
	for _, r := range text {
		if count >= limit-1 {
			break
		}
		b.WriteRune(r)
		count++
	}
	b.WriteRune('\u2026')
	return b.String()
}
