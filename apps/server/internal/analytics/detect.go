package analytics

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/fold"
	"simo/server/internal/money"
	"simo/server/internal/postgres"
	"simo/server/internal/recurring"
)

const (
	watchDays          = 30 // how far back to look for something odd
	detectDays         = 180
	minForMedian       = 10
	minRepetitions     = 3
	minWeeklyGap       = 6
	maxWeeklyGap       = 8
	minMonthlyGap      = 25
	maxMonthlyGap      = 35
	minSkippedMonthGap = 53
	maxSkippedMonthGap = 66
	maxSkippedMonths   = 1
	maxMonthlyStale    = 45
	maxWeeklyStale     = 14
	minBeforeChange    = 2
	weeksPerYear       = 52
	monthsPerYear      = 12
)

// Notable is an entry worth a second look. It is not proof of a mistake.
type Notable struct {
	TransactionID uuid.UUID     `json:"transaction_id"`
	Note          string        `json:"note"`
	Category      string        `json:"category"`
	Wallet        string        `json:"wallet"`
	Amount        money.Amount  `json:"amount"`
	OccurredOn    calendar.Date `json:"occurred_on"`
	Typical       money.Amount  `json:"typical,omitempty"` // median of the category
}

// Surge is a category growing faster than usual.
type Surge struct {
	Category string       `json:"category"`
	Current  money.Amount `json:"current"`
	Average  money.Amount `json:"average"` // same days of the three previous months
	Change   money.Amount `json:"change"`
}

// Anomalies lists everything unusual in recent spending.
type Anomalies struct {
	From          calendar.Date `json:"from"`
	To            calendar.Date `json:"to"`
	Checked       int           `json:"checked"`
	Large         []Notable     `json:"unusually_large"`
	Duplicates    [][]Notable   `json:"possible_duplicates"`
	Surges        []Surge       `json:"category_surges"`
	LowConfidence bool          `json:"low_confidence"`
}

// Repetition is a payment that looks recurring but has no rule.
type Repetition struct {
	Key            string        `json:"key"`
	Name           string        `json:"name"`
	Kind           string        `json:"kind"`
	Amount         money.Amount  `json:"amount"`
	PreviousAmount *money.Amount `json:"previous_amount,omitempty"`
	Frequency      string        `json:"frequency"`
	Count          int           `json:"count"`
	LastOn         calendar.Date `json:"last_on"`
	NextOn         calendar.Date `json:"next_on"`
	Yearly         money.Amount  `json:"yearly"`
	CategoryID     *uuid.UUID    `json:"category_id"`
	CategoryIcon   *string       `json:"category_icon"`
	CategoryColor  *string       `json:"category_color"`
	WalletID       uuid.UUID     `json:"wallet_id"`
}

// FindAnomalies checks the last 30 days against the previous months.
func (s *Service) FindAnomalies(ctx context.Context, a actor.Actor) (Anomalies, error) {
	today := a.Today()
	// Three full months back also covers the 90 days needed for medians.
	items, err := s.entries(ctx, a, today.Month().Add(-3).First(), today)
	if err != nil {
		return Anomalies{}, err
	}
	expenses := slices.DeleteFunc(items, func(item entry) bool { return item.Kind != category.Expense })
	return findAnomalies(expenses, today, a.Currency), nil
}

// findAnomalies expects expenses sorted by date.
func findAnomalies(expenses []entry, today calendar.Date, currency string) Anomalies {
	from := today.AddDays(1 - watchDays)
	result := Anomalies{From: from, To: today, Large: []Notable{}, Duplicates: [][]Notable{}, Surges: []Surge{}}
	result.LowConfidence = len(expenses) == 0 || today.DaysSince(expenses[0].OccurredOn) < confidentDays

	history := map[string][]money.Amount{}
	var recent []entry
	for _, item := range expenses {
		if !item.OccurredOn.Before(today.AddDays(1 - paceDays)) {
			history[item.CategoryName] = append(history[item.CategoryName], item.Amount)
		}
		if !item.OccurredOn.Before(from) {
			recent = append(recent, item)
		}
	}
	result.Checked = len(recent)
	typical := map[string]money.Amount{}
	for name, amounts := range history {
		if len(amounts) >= minForMedian {
			slices.Sort(amounts)
			typical[name] = median(amounts)
		}
	}
	type fingerprint struct {
		amount money.Amount
		wallet uuid.UUID
		note   string
	}
	same := map[fingerprint][]entry{}
	var order []fingerprint
	for _, item := range recent {
		if usual := typical[item.CategoryName]; usual > 0 && item.Amount > 3*usual {
			found := notable(item)
			found.Typical = usual
			result.Large = append(result.Large, found)
		}
		key := fingerprint{item.Amount, item.WalletID, fold.String(item.Note)}
		if same[key] == nil {
			order = append(order, key)
		}
		same[key] = append(same[key], item)
	}
	for _, key := range order {
		result.Duplicates = append(result.Duplicates, duplicates(same[key])...)
	}
	result.Surges = surges(expenses, today, currency)
	return result
}

func notable(item entry) Notable {
	return Notable{
		TransactionID: item.ID, Note: item.Note, Category: item.CategoryName, Wallet: item.WalletName,
		Amount: item.Amount, OccurredOn: item.OccurredOn,
	}
}

// duplicates groups equal entries made within a day of each other. Entries created by
// a rule repeat on purpose.
func duplicates(items []entry) [][]Notable {
	items = slices.DeleteFunc(slices.Clone(items), func(item entry) bool { return item.RecurringRuleID != nil })
	slices.SortFunc(items, func(x, y entry) int { return x.CreatedAt.Compare(y.CreatedAt) })
	var groups [][]Notable
	for start := 0; start < len(items); {
		end := start + 1
		for end < len(items) && items[end].CreatedAt.Sub(items[end-1].CreatedAt) <= 24*time.Hour &&
			max(items[end].OccurredOn.DaysSince(items[end-1].OccurredOn), items[end-1].OccurredOn.DaysSince(items[end].OccurredOn)) <= 1 {
			end++
		}
		if end-start > 1 {
			group := make([]Notable, 0, end-start)
			for _, item := range items[start:end] {
				group = append(group, notable(item))
			}
			groups = append(groups, group)
		}
		start = end
	}
	return groups
}

// surges compares this month so far with the same days of the three previous months.
func surges(expenses []entry, today calendar.Date, currency string) []Surge {
	threshold := 10 * money.Unit
	if currency == "VND" {
		threshold = 200_000 * money.Unit
	}
	current, previous := map[string]money.Amount{}, map[string]money.Amount{}
	for _, item := range expenses {
		switch months := today.Month().Sub(item.OccurredOn.Month()); {
		case months == 0:
			current[item.CategoryName] += item.Amount
		case months <= 3 && item.OccurredOn.Day() <= today.Day():
			previous[item.CategoryName] += item.Amount
		}
	}
	result := []Surge{}
	for name, amount := range current {
		average := previous[name].MulDiv(1, 3).RoundUnits()
		if average > 0 && amount-average > threshold && amount*10 > average*13 {
			result = append(result, Surge{Category: name, Current: amount, Average: average, Change: amount - average})
		}
	}
	slices.SortFunc(result, func(x, y Surge) int {
		return cmp.Or(cmp.Compare(y.Change, x.Change), cmp.Compare(x.Category, y.Category))
	})
	return result
}

// DetectRecurring finds repeated entries that could become rules.
func (s *Service) DetectRecurring(ctx context.Context, a actor.Actor) ([]Repetition, error) {
	today := a.Today()
	items, err := s.entries(ctx, a, today.AddDays(-detectDays), today)
	if err != nil {
		return nil, err
	}
	rules, err := s.rules.All(ctx, a)
	if err != nil {
		return nil, err
	}
	ignored, err := s.ignoredKeys(ctx, a)
	if err != nil {
		return nil, err
	}
	return detectRecurring(items, knownPayments(rules, ignored), today), nil
}

// ignoredKeys loads the payment keys the user asked not to suggest again.
func (s *Service) ignoredKeys(ctx context.Context, a actor.Actor) ([]string, error) {
	return postgres.Column[string](ctx, s.pool, `SELECT key FROM ignored_payments WHERE user_id = $1`, a.UserID)
}

// knownPayments builds the exclusion set from existing rules (active or paused) and ignored expense keys.
func knownPayments(rules []recurring.Rule, ignored []string) map[string]bool {
	known := make(map[string]bool, len(rules)+len(ignored))
	for _, rule := range rules {
		if key := paymentKey(rule.Name); key != "" {
			known[rule.Kind+key] = true
		}
	}
	for _, key := range ignored {
		known[category.Expense+key] = true
	}
	return known
}

// detectRecurring groups entries by normalized payment key. known holds the kind and
// payment key of existing rules and ignored payments.
func detectRecurring(items []entry, known map[string]bool, today calendar.Date) []Repetition {
	type groupID struct {
		kind string
		key  string
	}
	groups := map[groupID][]entry{}
	for _, item := range items {
		if item.RecurringRuleID != nil {
			continue
		}
		key := paymentKey(item.Note)
		if key == "" || known[item.Kind+key] {
			continue
		}
		id := groupID{kind: item.Kind, key: key}
		groups[id] = append(groups[id], item)
	}
	result := []Repetition{}
	for id, group := range groups {
		if found, ok := repetition(id.key, group, today); ok {
			result = append(result, found)
		}
	}
	slices.SortFunc(result, func(x, y Repetition) int {
		return cmp.Or(cmp.Compare(y.Yearly, x.Yearly), cmp.Compare(x.Name, y.Name))
	})
	return result
}

// repetition checks that a group of entries repeats weekly or monthly (allowing one
// skipped month), is still active relative to today, and has either a steady amount or
// a single price change.
func repetition(key string, items []entry, today calendar.Date) (Repetition, bool) {
	if len(items) < minRepetitions {
		return Repetition{}, false
	}
	last := items[len(items)-1]
	// A deleted rule leaves past runs prefixed with "Định kỳ:". Do not re-suggest it
	// unless the user later entered a manual transaction.
	if recurring.FromRule(last.Note) {
		return Repetition{}, false
	}
	amounts := make([]money.Amount, len(items))
	for index, item := range items {
		amounts[index] = item.Amount
	}
	previous, ok := checkAmounts(amounts)
	if !ok {
		return Repetition{}, false
	}
	weekly, monthly := true, true
	skippedMonths := 0
	for index := 1; index < len(items); index++ {
		gap := items[index].OccurredOn.DaysSince(items[index-1].OccurredOn)
		weekly = weekly && gap >= minWeeklyGap && gap <= maxWeeklyGap
		switch {
		case gap >= minMonthlyGap && gap <= maxMonthlyGap:
		case gap >= minSkippedMonthGap && gap <= maxSkippedMonthGap:
			skippedMonths++
			if skippedMonths > maxSkippedMonths {
				monthly = false
			}
		default:
			monthly = false
		}
	}
	stale := today.DaysSince(last.OccurredOn)
	weekly = weekly && stale <= maxWeeklyStale
	monthly = monthly && stale <= maxMonthlyStale
	if !weekly && !monthly {
		return Repetition{}, false
	}
	frequency := recurring.Weekly
	yearly := last.Amount * weeksPerYear
	if monthly {
		frequency = recurring.Monthly
		yearly = last.Amount * monthsPerYear
	}
	schedule, err := recurring.NewSchedule(frequency, last.OccurredOn)
	if err != nil {
		return Repetition{}, false
	}
	nextOn := schedule.CatchUp(last.OccurredOn, today.AddDays(1))
	_, name := splitPaymentNote(last.Note)
	return Repetition{
		Key: key, Name: name, Kind: last.Kind, Amount: last.Amount, PreviousAmount: previous,
		Frequency: frequency, Count: len(items), LastOn: last.OccurredOn, NextOn: nextOn, Yearly: yearly,
		CategoryID: last.CategoryID, CategoryIcon: last.CategoryIcon, CategoryColor: last.CategoryColor,
		WalletID: last.WalletID,
	}, true
}

// steadyAmounts reports whether every amount is within 10 percent of the median and
// returns that median.
func steadyAmounts(amounts []money.Amount) (money.Amount, bool) {
	sorted := slices.Clone(amounts)
	slices.Sort(sorted)
	med := median(sorted)
	if med <= 0 {
		return 0, false
	}
	if (sorted[0]-med).Abs()*10 > med || (sorted[len(sorted)-1]-med).Abs()*10 > med {
		return 0, false
	}
	return med, true
}

// checkAmounts accepts either one steady price or a single price change where the
// earlier price appeared at least twice and the new price is between half and double
// the old one. previous is returned only when every earlier payment had the exact same
// amount and the latest payment differs.
func checkAmounts(amounts []money.Amount) (*money.Amount, bool) {
	if _, steady := steadyAmounts(amounts); steady {
		return nil, true
	}
	last := amounts[len(amounts)-1]
	for k := minBeforeChange; k < len(amounts); k++ {
		before, after := amounts[:k], amounts[k:]
		beforeMed, okBefore := steadyAmounts(before)
		afterMed, okAfter := steadyAmounts(after)
		if !okBefore || !okAfter {
			continue
		}
		if afterMed > beforeMed*2 || afterMed*2 < beforeMed {
			continue
		}
		uniform := true
		for _, value := range before[1:] {
			if value != before[0] {
				uniform = false
				break
			}
		}
		if uniform && last != before[0] {
			prev := before[0]
			return &prev, true
		}
		return nil, true
	}
	return nil, false
}

// splitPaymentNote strips month markers, numbers and dates from note, returning the
// folded grouping key and the cleaned display name (preserving accents and case).
// When every word would be stripped, the full plain note is kept instead.
func splitPaymentNote(note string) (string, string) {
	plain := recurring.PlainName(note)
	orig := strings.Fields(plain)
	if len(orig) == 0 {
		return "", ""
	}
	folded := make([]string, len(orig))
	for index, word := range orig {
		folded[index] = fold.String(word)
	}
	var keptKey, keptName []string
	for index, word := range folded {
		if isDateOrNumber(word) || isShortMonth(word) {
			continue
		}
		if word == "thang" && index+1 < len(folded) && isDateOrNumber(folded[index+1]) {
			continue
		}
		keptKey = append(keptKey, word)
		keptName = append(keptName, orig[index])
	}
	if len(keptKey) == 0 {
		return strings.Join(folded, " "), strings.Join(orig, " ")
	}
	return strings.Join(keptKey, " "), strings.Join(keptName, " ")
}

// paymentKey returns the normalized grouping key for a payment note or rule name.
func paymentKey(note string) string {
	key, _ := splitPaymentNote(note)
	return key
}

// isDateOrNumber reports whether word is a number or date such as "12", "12/2026" or "5-12".
func isDateOrNumber(word string) bool {
	if word == "" {
		return false
	}
	hasDigit := false
	for index := 0; index < len(word); index++ {
		char := word[index]
		switch {
		case char >= '0' && char <= '9':
			hasDigit = true
		case char == '/' || char == '-':
			if index == 0 || index == len(word)-1 {
				return false
			}
		default:
			return false
		}
	}
	return hasDigit
}

// isShortMonth reports whether word is a Vietnamese month token like "t1" through "t12".
func isShortMonth(word string) bool {
	if len(word) < 2 || len(word) > 3 || word[0] != 't' {
		return false
	}
	month := 0
	for index := 1; index < len(word); index++ {
		char := word[index]
		if char < '0' || char > '9' {
			return false
		}
		month = month*10 + int(char-'0')
	}
	return month >= 1 && month <= 12
}
