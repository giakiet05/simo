// Package money represents amounts exactly, as a whole number of hundredths.
package money

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// Amount is a signed amount in hundredths of the currency unit. It is never a float.
type Amount int64

// Unit is one whole currency unit, for example one dong.
const Unit Amount = 100

const (
	// Max is the largest absolute amount a single record may hold.
	Max = 999_999_999 * Unit
	// MaxBalance is the largest balance a user may type in, which can be the sum of many records.
	MaxBalance = 999_999_999_999 * Unit
	// MaxTotal is the most money one account may record altogether. Every sum stays below
	// it, which leaves room in the type for the arithmetic done on sums.
	MaxTotal = 99_999_999_999_999 * Unit
	// MaxRuns is how often a rule can run until the last day a forecast can show.
	MaxRuns = 731
)

// ErrInvalid reports text that is not a plain decimal with at most two decimals.
var ErrInvalid = errors.New("invalid amount")

// FromUnits builds an amount from whole currency units.
func FromUnits(units int64) Amount { return Amount(units) * Unit }

// Parse reads a plain decimal such as "45000" or "-12.5".
//
// It returns ErrInvalid for grouping separators, exponents, more than two
// significant decimals, or values too large for the type.
func Parse(text string) (Amount, error) {
	body, negative := strings.CutPrefix(text, "-")
	whole, frac, hasPoint := strings.Cut(body, ".")
	if whole == "" || len(whole) > 15 || (hasPoint && frac == "") {
		return 0, ErrInvalid
	}
	// NUMERIC aggregates may carry extra zeros, for example "12.5000".
	frac = strings.TrimRight(frac, "0")
	if len(frac) > 2 {
		return 0, ErrInvalid
	}
	var value int64
	for _, char := range whole + (frac + "00")[:2] {
		if char < '0' || char > '9' {
			return 0, ErrInvalid
		}
		value = value*10 + int64(char-'0')
	}
	if negative {
		value = -value
	}
	return Amount(value), nil
}

// String formats the amount without trailing zero decimals.
func (a Amount) String() string {
	sign, value := "", int64(a)
	if value < 0 {
		sign, value = "-", -value
	}
	whole, frac := value/100, value%100
	if frac == 0 {
		return fmt.Sprintf("%s%d", sign, whole)
	}
	return sign + strings.TrimRight(fmt.Sprintf("%d.%02d", whole, frac), "0")
}

// Abs returns the amount without its sign.
func (a Amount) Abs() Amount {
	if a < 0 {
		return -a
	}
	return a
}

// MulDiv returns a*num/den rounded half away from zero. It returns 0 when den is 0 and
// stops at MaxTotal instead of overflowing.
func (a Amount) MulDiv(num, den int64) Amount {
	if den == 0 {
		return 0
	}
	product := new(big.Int).Mul(big.NewInt(int64(a)), big.NewInt(num))
	divisor := big.NewInt(den)
	if den < 0 {
		product.Neg(product)
		divisor.Neg(divisor)
	}
	half := new(big.Int).Quo(divisor, big.NewInt(2))
	if product.Sign() < 0 {
		product.Sub(product, half)
	} else {
		product.Add(product, half)
	}
	product.Quo(product, divisor)
	if product.CmpAbs(big.NewInt(int64(MaxTotal))) > 0 {
		return Amount(product.Sign()) * MaxTotal
	}
	return Amount(product.Int64())
}

// RoundUnits rounds to whole currency units, which reads better in forecasts.
func (a Amount) RoundUnits() Amount { return a.MulDiv(1, int64(Unit)) * Unit }

// MarshalJSON encodes the amount as a decimal string so no client loses precision.
func (a Amount) MarshalJSON() ([]byte, error) { return json.Marshal(a.String()) }

// UnmarshalJSON accepts only a decimal string.
func (a *Amount) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return ErrInvalid
	}
	value, err := Parse(text)
	if err != nil {
		return err
	}
	*a = value
	return nil
}

// Value stores the amount as NUMERIC text.
func (a Amount) Value() (driver.Value, error) { return a.String(), nil }

// Scan reads a NUMERIC column.
func (a *Amount) Scan(source any) error {
	var text string
	switch value := source.(type) {
	case string:
		text = value
	case []byte:
		text = string(value)
	case int64:
		text = strconv.FormatInt(value, 10)
	default:
		return fmt.Errorf("cannot scan %T into money.Amount", source)
	}
	value, err := Parse(text)
	if err != nil {
		return fmt.Errorf("scan amount %q: %w", text, err)
	}
	*a = value
	return nil
}
