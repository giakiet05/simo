package analytics

import (
	"errors"
	"math/big"
	"strings"

	"simo-online/server/internal/apperr"
)

const (
	maxExpression = 500
	maxDepth      = 50
)

var errExpression = errors.New("invalid expression")

// Calculate evaluates + - * / ( ) and % with exact decimals. It only understands
// numbers, so nothing in the text can run code. The result has at most six decimals.
func Calculate(expression string) (string, error) {
	if len(expression) > maxExpression {
		return "", apperr.Invalid("expression", "TOO_LONG")
	}
	parser := parser{text: strings.NewReplacer(" ", "", "×", "*", "÷", "/", "−", "-", "_", "").Replace(expression)}
	value, err := parser.sum(0)
	if err != nil || parser.position != len(parser.text) {
		return "", apperr.Invalid("expression", "INVALID")
	}
	text := value.FloatString(6)
	return strings.TrimSuffix(strings.TrimRight(text, "0"), "."), nil
}

// parser is a recursive descent parser over rational numbers.
type parser struct {
	text     string
	position int
}

func (p *parser) take(options string) byte {
	if p.position < len(p.text) && strings.IndexByte(options, p.text[p.position]) >= 0 {
		p.position++
		return p.text[p.position-1]
	}
	return 0
}

func (p *parser) sum(depth int) (*big.Rat, error) {
	left, err := p.product(depth)
	for err == nil {
		operator := p.take("+-")
		if operator == 0 {
			return left, nil
		}
		var right *big.Rat
		if right, err = p.product(depth); err == nil {
			if operator == '-' {
				right.Neg(right)
			}
			left.Add(left, right)
		}
	}
	return nil, err
}

func (p *parser) product(depth int) (*big.Rat, error) {
	left, err := p.factor(depth)
	for err == nil {
		operator := p.take("*/")
		if operator == 0 {
			return left, nil
		}
		var right *big.Rat
		if right, err = p.factor(depth); err != nil {
			break
		}
		if operator == '/' {
			if right.Sign() == 0 {
				return nil, errExpression
			}
			right.Inv(right)
		}
		left.Mul(left, right)
	}
	return nil, err
}

// factor reads a signed number or a group, with an optional percent sign.
func (p *parser) factor(depth int) (*big.Rat, error) {
	if depth > maxDepth {
		return nil, errExpression
	}
	if sign := p.take("+-"); sign != 0 {
		value, err := p.factor(depth + 1)
		if err == nil && sign == '-' {
			value.Neg(value)
		}
		return value, err
	}
	value := new(big.Rat)
	if p.take("(") != 0 {
		var err error
		if value, err = p.sum(depth + 1); err != nil {
			return nil, err
		}
		if p.take(")") == 0 {
			return nil, errExpression
		}
	} else {
		start := p.position
		for p.take("0123456789.") != 0 {
		}
		if _, ok := value.SetString(p.text[start:p.position]); !ok || start == p.position {
			return nil, errExpression
		}
	}
	if p.take("%") != 0 {
		value.Mul(value, big.NewRat(1, 100))
	}
	return value, nil
}
