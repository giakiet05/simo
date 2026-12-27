package notice

import (
	"encoding/json"
	"slices"

	"github.com/google/uuid"

	"simo/server/internal/analytics"
	"simo/server/internal/calendar"
	"simo/server/internal/money"
)

// Findings collects the precomputed analytics inputs for one user's daily check.
type Findings struct {
	Limits     []analytics.LimitForecast
	Shortfalls []analytics.Shortfall
	Regular    []analytics.Repetition
	Week       *analytics.Week
}

// draft is a candidate notice selected for persistence, together with the dedup keys it
// reserves in notice_keys.
type draft struct {
	Kind string
	Data json.RawMessage
	Keys []string
}

type limitSoonData struct {
	CategoryID uuid.UUID     `json:"category_id"`
	Name       string        `json:"name"`
	Icon       string        `json:"icon"`
	Color      string        `json:"color"`
	On         calendar.Date `json:"on"`
	Limit      money.Amount  `json:"limit"`
}

type limitOverData struct {
	CategoryID uuid.UUID    `json:"category_id"`
	Name       string       `json:"name"`
	Icon       string       `json:"icon"`
	Color      string       `json:"color"`
	Over       money.Amount `json:"over"`
	Limit      money.Amount `json:"limit"`
}

type shortData struct {
	WalletID   uuid.UUID     `json:"wallet_id"`
	WalletName string        `json:"wallet_name"`
	Icon       string        `json:"icon"`
	Color      string        `json:"color"`
	RuleID     uuid.UUID     `json:"rule_id"`
	RuleName   string        `json:"rule_name"`
	On         calendar.Date `json:"on"`
	Missing    money.Amount  `json:"missing"`
}

type priceData struct {
	Key            string       `json:"key"`
	Name           string       `json:"name"`
	CategoryID     *uuid.UUID   `json:"category_id,omitempty"`
	Icon           *string      `json:"icon,omitempty"`
	Color          *string      `json:"color,omitempty"`
	Amount         money.Amount `json:"amount"`
	PreviousAmount money.Amount `json:"previous_amount"`
}

type regularData struct {
	Count      int        `json:"count"`
	Name       string     `json:"name,omitempty"`
	Frequency  string     `json:"frequency,omitempty"`
	CategoryID *uuid.UUID `json:"category_id,omitempty"`
	Icon       *string    `json:"icon,omitempty"`
	Color      *string    `json:"color,omitempty"`
}

type weekCategory struct {
	CategoryID *uuid.UUID   `json:"category_id,omitempty"`
	Name       *string      `json:"name,omitempty"`
	Icon       *string      `json:"icon,omitempty"`
	Color      *string      `json:"color,omitempty"`
	Total      money.Amount `json:"total"`
}

type weekData struct {
	From     calendar.Date  `json:"from"`
	To       calendar.Date  `json:"to"`
	Spent    money.Amount   `json:"spent"`
	Previous *money.Amount  `json:"previous,omitempty"`
	Top      []weekCategory `json:"top"`
}

// mustJSON marshals a notice payload. Payload structs only contain JSON-safe types.
func mustJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

// choose selects the notices to create for today, respecting muted groups, already-told
// keys, the priority order (short -> limit -> regular), the cap of 3 daily notices, and
// the separate weekly summary card.
func choose(today calendar.Date, findings Findings, muted []string, told map[string]bool) []draft {
	isMuted := func(group string) bool { return slices.Contains(muted, group) }
	month := today.Month().String()

	var daily []draft

	// 1. Shortfalls (highest priority).
	if !isMuted(GroupShort) {
		for _, item := range findings.Shortfalls {
			key := "short:" + item.RuleID.String() + ":" + item.On.String()
			if told[key] {
				continue
			}
			daily = append(daily, draft{
				Kind: KindShort,
				Data: mustJSON(shortData{
					WalletID:   item.WalletID,
					WalletName: item.WalletName,
					Icon:       item.WalletIcon,
					Color:      item.WalletColor,
					RuleID:     item.RuleID,
					RuleName:   item.RuleName,
					On:         item.On,
					Missing:    item.Missing,
				}),
				Keys: []string{key},
			})
		}
	}

	// 2. Category limits: already-over first, then soon-to-exceed.
	if !isMuted(GroupLimit) {
		for _, item := range findings.Limits {
			if item.Spent > item.Limit {
				key := "limit_over:" + item.CategoryID.String() + ":" + month
				if told[key] {
					continue
				}
				daily = append(daily, draft{
					Kind: KindLimitOver,
					Data: mustJSON(limitOverData{
						CategoryID: item.CategoryID,
						Name:       item.Name,
						Icon:       item.Icon,
						Color:      item.Color,
						Over:       item.Spent - item.Limit,
						Limit:      item.Limit,
					}),
					Keys: []string{key},
				})
			}
		}
		for _, item := range findings.Limits {
			if item.Spent <= item.Limit && item.PassesOn != nil {
				key := "limit_soon:" + item.CategoryID.String() + ":" + month
				if told[key] {
					continue
				}
				daily = append(daily, draft{
					Kind: KindLimitSoon,
					Data: mustJSON(limitSoonData{
						CategoryID: item.CategoryID,
						Name:       item.Name,
						Icon:       item.Icon,
						Color:      item.Color,
						On:         *item.PassesOn,
						Limit:      item.Limit,
					}),
					Keys: []string{key},
				})
			}
		}
	}

	// 3. Regular payments: price changes first, then newly discovered payments collapsed
	// into one notice when two or more are found on the same morning.
	if !isMuted(GroupRegular) {
		var discovered []analytics.Repetition
		var discoveredKeys []string
		for _, item := range findings.Regular {
			if item.PreviousAmount != nil && *item.PreviousAmount != item.Amount {
				key := "price:" + item.Key + ":" + item.Amount.String()
				if told[key] {
					continue
				}
				daily = append(daily, draft{
					Kind: KindPrice,
					Data: mustJSON(priceData{
						Key:            item.Key,
						Name:           item.Name,
						CategoryID:     item.CategoryID,
						Icon:           item.CategoryIcon,
						Color:          item.CategoryColor,
						Amount:         item.Amount,
						PreviousAmount: *item.PreviousAmount,
					}),
					Keys: []string{key},
				})
				continue
			}
			key := "regular:" + item.Key
			if told[key] {
				continue
			}
			discovered = append(discovered, item)
			discoveredKeys = append(discoveredKeys, key)
		}
		if len(discovered) == 1 {
			only := discovered[0]
			daily = append(daily, draft{
				Kind: KindRegular,
				Data: mustJSON(regularData{
					Count:      1,
					Name:       only.Name,
					Frequency:  only.Frequency,
					CategoryID: only.CategoryID,
					Icon:       only.CategoryIcon,
					Color:      only.CategoryColor,
				}),
				Keys: discoveredKeys,
			})
		} else if len(discovered) > 1 {
			daily = append(daily, draft{
				Kind: KindRegular,
				Data: mustJSON(regularData{
					Count: len(discovered),
				}),
				Keys: discoveredKeys,
			})
		}
	}

	if len(daily) > maxDailyNotices {
		daily = daily[:maxDailyNotices]
	}

	// Weekly summary does not count toward the daily cap of 3.
	if !isMuted(GroupWeek) && findings.Week != nil && findings.Week.Spent > 0 {
		key := "week:" + findings.Week.From.String()
		if !told[key] {
			top := make([]weekCategory, 0, len(findings.Week.Top))
			for _, cat := range findings.Week.Top {
				top = append(top, weekCategory{
					CategoryID: cat.CategoryID,
					Name:       cat.Name,
					Icon:       cat.Icon,
					Color:      cat.Color,
					Total:      cat.Total,
				})
			}
			daily = append(daily, draft{
				Kind: KindWeek,
				Data: mustJSON(weekData{
					From:     findings.Week.From,
					To:       findings.Week.To,
					Spent:    findings.Week.Spent,
					Previous: findings.Week.Previous,
					Top:      top,
				}),
				Keys: []string{key},
			})
		}
	}

	return daily
}

// summaryMonday returns the previous week's Monday when today is Monday through Wednesday,
// or nil on Thursday through Sunday.
func summaryMonday(today calendar.Date) *calendar.Date {
	wd := today.ISOWeekday()
	if wd > 3 {
		return nil
	}
	monday := today.AddDays(-(wd - 1) - 7)
	return &monday
}
