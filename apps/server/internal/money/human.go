package money

import (
	"regexp"
	"strings"
)

var (
	humanPattern   = regexp.MustCompile(`^([0-9]+(?:[.,][0-9]+)*)\s*(k|ka|nghin|ngan|tr|trieu|m|cu|ty|b)?(\d{1,3})?d?$`)
	groupedPattern = regexp.MustCompile(`^\d{1,3}([.,]\d{3})+$`)
	multipliers    = map[string]int64{
		"": 1, "k": 1_000, "ka": 1_000, "nghin": 1_000, "ngan": 1_000,
		"tr": 1_000_000, "trieu": 1_000_000, "m": 1_000_000, "cu": 1_000_000,
		"ty": 1_000_000_000, "b": 1_000_000_000,
	}
)

// ParseHuman reads amounts the way people type them in the search box: "50k",
// "1.5tr", "1tr2", "45.000". The text must already be lower case without accents.
func ParseHuman(text string) (Amount, bool) {
	match := humanPattern.FindStringSubmatch(strings.TrimSpace(text))
	if match == nil {
		return 0, false
	}
	number, unit, tail := match[1], match[2], match[3]
	if tail != "" && unit == "" {
		return 0, false
	}
	if groupedPattern.MatchString(number) && unit == "" {
		number = strings.NewReplacer(".", "", ",", "").Replace(number)
	} else {
		number = strings.ReplaceAll(number, ",", ".")
	}
	whole, frac, _ := strings.Cut(number, ".")
	if strings.Contains(frac, ".") || len(frac) > 9 || len(whole) > 12 {
		return 0, false
	}
	// "1tr2" means 1.2 million.
	if tail != "" {
		if frac != "" {
			return 0, false
		}
		frac = tail
	}
	digits, err := Parse(whole + frac)
	if err != nil {
		return 0, false
	}
	scale := int64(1)
	for range frac {
		scale *= 10
	}
	value := digits.MulDiv(multipliers[unit], scale)
	return value, value > 0 && value <= Max
}
