package analytics

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/money"
	"simo/server/internal/recurring"
	"simo/server/internal/undo"
)

const (
	yearHorizonDays  = 364 // today + 364 days = 365 days inclusive
	maxIgnoredKeyLen = 200
)

// TrackedRule is an active recurring expense rule paired with its annual cost.
type TrackedRule struct {
	Rule   recurring.Rule `json:"rule"`
	Yearly money.Amount   `json:"yearly"`
}

// RegularPayments is everything paid on a steady rhythm, with its cost per year.
type RegularPayments struct {
	Yearly  money.Amount  `json:"yearly"`
	Found   []Repetition  `json:"found"`   // expenses without a rule yet
	Tracked []TrackedRule `json:"tracked"` // active expense rules
}

// ruleYearly returns a rule's cost across the next 365 days, today included.
func ruleYearly(rule recurring.Rule, today calendar.Date) money.Amount {
	return rule.Amount * money.Amount(len(rule.Between(rule.NextRunOn, today.AddDays(yearHorizonDays))))
}

// RegularPayments returns newly detected regular expenses and active recurring expense
// rules, together with their combined annual total.
func (s *Service) RegularPayments(ctx context.Context, a actor.Actor) (RegularPayments, error) {
	today := a.Today()
	items, err := s.entries(ctx, a, today.AddDays(-detectDays), today)
	if err != nil {
		return RegularPayments{}, err
	}
	rules, err := s.rules.All(ctx, a)
	if err != nil {
		return RegularPayments{}, err
	}
	ignored, err := s.ignoredKeys(ctx, a)
	if err != nil {
		return RegularPayments{}, err
	}
	return regularPayments(items, rules, ignored, today), nil
}

// regularPayments computes the regular payments summary from preloaded entries, rules
// and ignored keys without touching the database.
func regularPayments(items []entry, rules []recurring.Rule, ignored []string, today calendar.Date) RegularPayments {
	detected := detectRecurring(items, knownPayments(rules, ignored), today)
	found := make([]Repetition, 0, len(detected))
	var total money.Amount
	for _, item := range detected {
		if item.Kind != category.Expense {
			continue
		}
		found = append(found, item)
		total += item.Yearly
	}
	tracked := make([]TrackedRule, 0, len(rules))
	for _, rule := range rules {
		if !rule.IsActive || rule.Kind != category.Expense {
			continue
		}
		yearly := ruleYearly(rule, today)
		tracked = append(tracked, TrackedRule{Rule: rule, Yearly: yearly})
		total += yearly
	}
	slices.SortFunc(tracked, func(x, y TrackedRule) int {
		return cmp.Or(cmp.Compare(y.Yearly, x.Yearly), cmp.Compare(x.Rule.Name, y.Rule.Name))
	})
	return RegularPayments{Yearly: total, Found: found, Tracked: tracked}
}

// IgnorePayment records a payment key so it will not be suggested again. Repeating the
// same key changes nothing and returns a nil undo ID.
func (s *Service) IgnorePayment(ctx context.Context, a actor.Actor, key string) (*uuid.UUID, error) {
	key = strings.TrimSpace(key)
	var check apperr.Checker
	check.Require(key != "" && utf8.RuneCountInString(key) <= maxIgnoredKeyLen, "key", "INVALID")
	if err := check.Err(); err != nil {
		return nil, err
	}
	return s.changes.Run(ctx, a, "regular.ignore", func(u *undo.Unit) error {
		if err := u.TrackKey(ctx, "ignored_payments", key); err != nil {
			return err
		}
		_, err := u.Exec(ctx,
			`INSERT INTO ignored_payments (user_id, key) VALUES ($1, $2) ON CONFLICT (user_id, key) DO NOTHING`,
			a.UserID, key)
		return err
	})
}
