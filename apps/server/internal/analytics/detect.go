package analytics

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"simo-online/server/internal/actor"
	"simo-online/server/internal/calendar"
	"simo-online/server/internal/category"
	"simo-online/server/internal/fold"
	"simo-online/server/internal/money"
	"simo-online/server/internal/recurring"
)

const (
	watchDays      = 30 // how far back to look for something odd
	detectDays     = 180
	minForMedian   = 10
	minRepetitions = 3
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
	Name       string        `json:"name"`
	Kind       string        `json:"kind"`
	Amount     money.Amount  `json:"amount"`
	Frequency  string        `json:"frequency"`
	Count      int           `json:"count"`
	LastOn     calendar.Date `json:"last_on"`
	CategoryID *uuid.UUID    `json:"category_id"`
	WalletID   uuid.UUID     `json:"wallet_id"`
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
	known := map[string]bool{}
	for _, rule := range rules {
		known[rule.Kind+fold.String(rule.Name)] = true
	}
	return detectRecurring(items, known), nil
}

// detectRecurring groups entries by note. known holds the kind and folded name of
// existing rules.
func detectRecurring(items []entry, known map[string]bool) []Repetition {
	groups := map[string][]entry{}
	for _, item := range items {
		// A run whose rule was deleted still carries the prefix of the rule.
		key := item.Kind + fold.String(recurring.PlainName(item.Note))
		if item.Note != "" && item.RecurringRuleID == nil && !known[key] {
			groups[key] = append(groups[key], item)
		}
	}
	result := []Repetition{}
	for _, group := range groups {
		if found, ok := repetition(group); ok {
			result = append(result, found)
		}
	}
	slices.SortFunc(result, func(x, y Repetition) int { return cmp.Or(cmp.Compare(y.Amount, x.Amount), cmp.Compare(x.Name, y.Name)) })
	return result
}

// repetition checks that amounts are within 10 percent of their median and that gaps
// are all about a week or all about a month.
func repetition(items []entry) (Repetition, bool) {
	if len(items) < minRepetitions {
		return Repetition{}, false
	}
	amounts := make([]money.Amount, len(items))
	for index, item := range items {
		amounts[index] = item.Amount
	}
	slices.Sort(amounts)
	usual := median(amounts)
	if (amounts[0]-usual).Abs()*10 > usual || (amounts[len(amounts)-1]-usual).Abs()*10 > usual {
		return Repetition{}, false
	}
	weekly, monthly := true, true
	for index := 1; index < len(items); index++ {
		gap := items[index].OccurredOn.DaysSince(items[index-1].OccurredOn)
		weekly = weekly && gap >= 6 && gap <= 8
		monthly = monthly && gap >= 28 && gap <= 31
	}
	if !weekly && !monthly {
		return Repetition{}, false
	}
	frequency := recurring.Weekly
	if monthly {
		frequency = recurring.Monthly
	}
	last := items[len(items)-1]
	return Repetition{
		Name: recurring.PlainName(last.Note), Kind: last.Kind, Amount: last.Amount, Frequency: frequency, Count: len(items),
		LastOn: last.OccurredOn, CategoryID: last.CategoryID, WalletID: last.WalletID,
	}, true
}
