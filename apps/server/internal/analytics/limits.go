package analytics

import (
	"cmp"
	"context"
	"math/big"
	"slices"
	"strings"

	"github.com/google/uuid"

	"simo/server/internal/actor"
	"simo/server/internal/apperr"
	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/money"
	"simo/server/internal/postgres"
	"simo/server/internal/transaction"
)

const (
	minLimitMonths  = 2
	maxLimitMonths  = 3
	maxCutPercent   = 30
	vndRoundingStep = 10_000
)

// FixedLimit names an explicit monthly limit requested by the user for one category.
type FixedLimit struct {
	CategoryID uuid.UUID    `json:"category_id"`
	Limit      money.Amount `json:"limit"`
}

// LimitRequest asks for monthly limits. Save is what the user wants to free each month.
type LimitRequest struct {
	Save    *money.Amount `json:"save"`
	Only    []uuid.UUID   `json:"category_ids"`
	Exclude []uuid.UUID   `json:"keep_category_ids"`
	Fixed   []FixedLimit  `json:"fixed"`
}

// ProposedLimit is one category's proposed monthly limit.
type ProposedLimit struct {
	CategoryID uuid.UUID    `json:"category_id"`
	Name       string       `json:"name"`
	Icon       string       `json:"icon"`
	Color      string       `json:"color"`
	Usual      money.Amount `json:"usual"`
	Limit      money.Amount `json:"limit"`
	Cut        money.Amount `json:"cut"`
}

// LimitPlan is the full set of proposed monthly category limits.
type LimitPlan struct {
	Items  []ProposedLimit `json:"items"`
	Save   *money.Amount   `json:"save"`
	Freed  money.Amount    `json:"freed"`
	Enough bool            `json:"enough"`
	Months int             `json:"months_used"`
}

// PlanLimits computes proposed monthly limits from the last 2 to 3 full months of spending.
func (s *Service) PlanLimits(ctx context.Context, a actor.Actor, request LimitRequest) (LimitPlan, error) {
	today := a.Today()
	oldest, err := postgres.Scalar[*calendar.Date](ctx, s.pool, `SELECT min(occurred_on) FROM transactions WHERE user_id = $1`, a.UserID)
	if err != nil {
		return LimitPlan{}, err
	}
	months := fullMonthsSince(oldest, today)
	if len(months) < minLimitMonths {
		return LimitPlan{}, notEnoughHistoryErr()
	}
	items, err := s.entries(ctx, a, months[0].First(), months[len(months)-1].Last())
	if err != nil {
		return LimitPlan{}, err
	}
	cats, err := s.categories.List(ctx, a, today.Month())
	if err != nil {
		return LimitPlan{}, err
	}
	return planLimits(items, cats, months, request, a.Currency)
}

// notEnoughHistoryErr reports that fewer than two full months of history exist.
func notEnoughHistoryErr() error {
	err := apperr.Invalid("history", "NOT_ENOUGH")
	err.Message = "At least two full months of spending history are needed to suggest limits."
	return err
}

// fullMonthsSince returns up to 3 complete months strictly after the oldest transaction's
// month and strictly before today's month, oldest first.
func fullMonthsSince(oldest *calendar.Date, today calendar.Date) []calendar.Month {
	if oldest == nil {
		return nil
	}
	oldestMonth := oldest.Month()
	currentMonth := today.Month()
	var result []calendar.Month
	for offset := maxLimitMonths; offset >= 1; offset-- {
		m := currentMonth.Add(-offset)
		if m.Sub(oldestMonth) > 0 {
			result = append(result, m)
		}
	}
	return result
}

// limitCandidate holds one category's baseline stats for limit planning.
type limitCandidate struct {
	cat       category.Category
	usualFlex money.Amount
	usualRec  money.Amount
	usual     money.Amount
	maxCut    money.Amount
}

// planLimits computes the limit proposal purely from entries, categories and full months.
func planLimits(items []entry, current []category.Category, months []calendar.Month, request LimitRequest, currency string) (LimitPlan, error) {
	if len(months) < minLimitMonths {
		return LimitPlan{}, notEnoughHistoryErr()
	}
	if request.Save != nil && (*request.Save <= 0 || *request.Save > money.Max) {
		return LimitPlan{}, apperr.Invalid("save", "OUT_OF_RANGE")
	}

	catByID := make(map[uuid.UUID]category.Category, len(current))
	for _, c := range current {
		catByID[c.ID] = c
	}

	fixedByID := make(map[uuid.UUID]money.Amount, len(request.Fixed))
	for _, f := range request.Fixed {
		if f.Limit <= 0 || f.Limit > money.Max {
			return LimitPlan{}, apperr.Invalid("fixed.limit", "OUT_OF_RANGE")
		}
		cat, ok := catByID[f.CategoryID]
		if !ok {
			return LimitPlan{}, apperr.Invalid("fixed.category_id", "NOT_FOUND")
		}
		if cat.Kind != category.Expense {
			return LimitPlan{}, apperr.Invalid("fixed.category_id", "WRONG_KIND")
		}
		fixedByID[f.CategoryID] = f.Limit
	}

	monthIdx := make(map[calendar.Month]int, len(months))
	for i, m := range months {
		monthIdx[m] = i
	}
	flexByCat := map[uuid.UUID][]money.Amount{}
	recByCat := map[uuid.UUID][]money.Amount{}
	for _, item := range items {
		if (item.Kind != category.Expense && item.Kind != transaction.Refund) || item.CategoryID == nil {
			continue
		}
		idx, ok := monthIdx[item.effectiveMonth()]
		if !ok {
			continue
		}
		id := *item.CategoryID
		if item.RecurringRuleID != nil {
			if recByCat[id] == nil {
				recByCat[id] = make([]money.Amount, len(months))
			}
			recByCat[id][idx] += item.signedAmount()
		} else {
			if flexByCat[id] == nil {
				flexByCat[id] = make([]money.Amount, len(months))
			}
			flexByCat[id][idx] += item.signedAmount()
		}
	}

	step := limitStep(currency)
	onlySet := toIDSet(request.Only)
	excludeSet := toIDSet(request.Exclude)

	var proposed []ProposedLimit
	var freed money.Amount
	var candidates []limitCandidate
	var totalMaxCut money.Amount

	for _, cat := range current {
		if cat.Kind != category.Expense {
			continue
		}
		flexSeries := flexByCat[cat.ID]
		if flexSeries == nil {
			flexSeries = make([]money.Amount, len(months))
		}
		recSeries := recByCat[cat.ID]
		if recSeries == nil {
			recSeries = make([]money.Amount, len(months))
		}
		usualFlex, minFlex := usualAndMin(flexSeries)
		usualRec, _ := usualAndMin(recSeries)
		usual := usualFlex + usualRec

		if fixedLimit, isFixed := fixedByID[cat.ID]; isFixed {
			var cut money.Amount
			if usual > fixedLimit {
				cut = usual - fixedLimit
			}
			proposed = append(proposed, ProposedLimit{
				CategoryID: cat.ID,
				Name:       cat.Name,
				Icon:       cat.Icon,
				Color:      cat.Color,
				Usual:      usual,
				Limit:      fixedLimit,
				Cut:        cut,
			})
			freed += cut
			continue
		}

		if excludeSet[cat.ID] || (len(onlySet) > 0 && !onlySet[cat.ID]) {
			continue
		}

		if request.Save == nil {
			if usual <= 0 {
				continue
			}
			limit := roundUpStep(usual, step)
			if cat.Limit != nil && *cat.Limit <= limit {
				continue
			}
			proposed = append(proposed, ProposedLimit{
				CategoryID: cat.ID,
				Name:       cat.Name,
				Icon:       cat.Icon,
				Color:      cat.Color,
				Usual:      usual,
				Limit:      limit,
				Cut:        0,
			})
			continue
		}

		if usualFlex <= 0 {
			continue
		}
		maxCut := min(usualFlex-minFlex, usualFlex.MulDiv(maxCutPercent, 100))
		maxCut = roundDownStep(maxCut, step)
		if maxCut <= 0 {
			continue
		}
		// Never raise an existing limit; skip if even the lowest possible limit would not lower it.
		if cat.Limit != nil && *cat.Limit <= usual-maxCut {
			continue
		}
		candidates = append(candidates, limitCandidate{
			cat:       cat,
			usualFlex: usualFlex,
			usualRec:  usualRec,
			usual:     usual,
			maxCut:    maxCut,
		})
		totalMaxCut += maxCut
	}

	plan := LimitPlan{
		Items:  proposed,
		Save:   request.Save,
		Freed:  freed,
		Enough: true,
		Months: len(months),
	}

	if request.Save != nil {
		need := *request.Save - freed
		if need > 0 {
			if totalMaxCut < need {
				plan.Enough = false
				for _, cand := range candidates {
					limit := cand.usual - cand.maxCut
					if cand.cat.Limit != nil && *cand.cat.Limit <= limit {
						continue
					}
					plan.Items = append(plan.Items, ProposedLimit{
						CategoryID: cand.cat.ID,
						Name:       cand.cat.Name,
						Icon:       cand.cat.Icon,
						Color:      cand.cat.Color,
						Usual:      cand.usual,
						Limit:      limit,
						Cut:        cand.maxCut,
					})
					plan.Freed += cand.maxCut
				}
			} else {
				for _, cand := range candidates {
					raw := ceilShare(need, cand.maxCut, totalMaxCut)
					cut := min(cand.maxCut, roundUpStep(raw, step))
					if cut <= 0 {
						continue
					}
					limit := cand.usual - cut
					if cand.cat.Limit != nil && *cand.cat.Limit <= limit {
						continue
					}
					plan.Items = append(plan.Items, ProposedLimit{
						CategoryID: cand.cat.ID,
						Name:       cand.cat.Name,
						Icon:       cand.cat.Icon,
						Color:      cand.cat.Color,
						Usual:      cand.usual,
						Limit:      limit,
						Cut:        cut,
					})
					plan.Freed += cut
				}
			}
		}
	}

	if plan.Items == nil {
		plan.Items = []ProposedLimit{}
	}
	slices.SortFunc(plan.Items, func(x, y ProposedLimit) int {
		if request.Save != nil {
			return cmp.Or(cmp.Compare(y.Cut, x.Cut), cmp.Compare(y.Usual, x.Usual), strings.Compare(x.Name, y.Name))
		}
		return cmp.Or(cmp.Compare(y.Limit, x.Limit), strings.Compare(x.Name, y.Name))
	})
	return plan, nil
}

// usualAndMin returns the usual monthly amount (median of 3, average of 2) and the minimum.
func usualAndMin(values []money.Amount) (usual, smallest money.Amount) {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	smallest = sorted[0]
	if len(sorted) == 2 {
		return (sorted[0] + sorted[1]).MulDiv(1, 2).RoundUnits(), smallest
	}
	return sorted[len(sorted)/2], smallest
}

// limitStep returns the rounding step for the user's currency (10,000 for VND, 1 unit otherwise).
func limitStep(currency string) money.Amount {
	if strings.EqualFold(currency, "VND") || currency == "" {
		return money.FromUnits(vndRoundingStep)
	}
	return money.FromUnits(1)
}

// roundDownStep rounds a non-negative amount down to a multiple of step.
func roundDownStep(amount, step money.Amount) money.Amount {
	if amount <= 0 || step <= 0 {
		return 0
	}
	return (amount / step) * step
}

// roundUpStep rounds a positive amount up to a multiple of step.
func roundUpStep(amount, step money.Amount) money.Amount {
	if amount <= 0 || step <= 0 {
		return 0
	}
	return ((amount + step - 1) / step) * step
}

// ceilShare computes ceil(target * part / whole) without intermediate overflow.
func ceilShare(target, part, whole money.Amount) money.Amount {
	if whole <= 0 || target <= 0 || part <= 0 {
		return 0
	}
	num := new(big.Int).Mul(big.NewInt(int64(target)), big.NewInt(int64(part)))
	den := big.NewInt(int64(whole))
	num.Add(num, new(big.Int).Sub(den, big.NewInt(1)))
	num.Quo(num, den)
	if num.Cmp(big.NewInt(int64(money.MaxTotal))) > 0 {
		return money.MaxTotal
	}
	return money.Amount(num.Int64())
}

// toIDSet converts a UUID slice into a lookup map.
func toIDSet(ids []uuid.UUID) map[uuid.UUID]bool {
	set := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}
