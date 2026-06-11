package feeengine

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/expr-lang/expr"
	"github.com/shopspring/decimal"
)

func init() {
	decimal.DivisionPrecision = 27
}

// resolveValue resolves an operation parameter string to a decimal.Decimal.
// Accepts: decimal constant ("50"), variable reference ("$rate"), or arithmetic expression ("gross - base").
func resolveValue(s string, vars map[string]interface{}) (decimal.Decimal, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return decimal.Zero, fmt.Errorf("empty value")
	}
	// Decimal constant
	if d, err := decimal.NewFromString(s); err == nil {
		return d, nil
	}
	// Variable reference
	if strings.HasPrefix(s, "$") {
		name := s[1:]
		v, ok := vars[name]
		if !ok {
			return decimal.Zero, fmt.Errorf("variable %q not found", name)
		}
		return toDecimal(v)
	}
	// Arithmetic expression
	return evalArithmetic(s, vars)
}

// toDecimal converts common numeric types to decimal.Decimal.
func toDecimal(v interface{}) (decimal.Decimal, error) {
	switch val := v.(type) {
	case decimal.Decimal:
		return val, nil
	case float64:
		return decimal.NewFromFloat(val), nil
	case float32:
		return decimal.NewFromFloat32(val), nil
	case int:
		return decimal.NewFromInt(int64(val)), nil
	case int64:
		return decimal.NewFromInt(val), nil
	case string:
		d, err := decimal.NewFromString(val)
		if err != nil {
			return decimal.Zero, fmt.Errorf("cannot convert string %q to decimal: %w", val, err)
		}
		return d, nil
	default:
		return decimal.Zero, fmt.Errorf("unsupported type %T for decimal conversion", v)
	}
}

// evalCondition evaluates a boolean expression against vars.
// Numeric decimal.Decimal values are normalized to float64 for the condition evaluator.
func evalCondition(cond string, vars map[string]interface{}) (bool, error) {
	env := make(map[string]interface{}, len(vars))
	for k, v := range vars {
		if d, ok := v.(decimal.Decimal); ok {
			f, _ := d.Float64()
			env[k] = f
		} else {
			env[k] = v
		}
	}
	program, err := expr.Compile(cond, expr.AsBool())
	if err != nil {
		return false, fmt.Errorf("invalid condition %q: %w", cond, err)
	}
	out, err := expr.Run(program, env)
	if err != nil {
		return false, fmt.Errorf("condition %q failed: %w", cond, err)
	}
	return out.(bool), nil
}

// evalArithmetic parses and evaluates a decimal arithmetic expression.
// Supports: +, -, *, /, parentheses, numeric literals, variable names, registered functions.
func evalArithmetic(s string, vars map[string]interface{}) (decimal.Decimal, error) {
	tokens, err := tokenize(s)
	if err != nil {
		return decimal.Zero, err
	}
	p := &arithParser{tokens: tokens, vars: vars}
	result, err := p.parseExpr()
	if err != nil {
		return decimal.Zero, fmt.Errorf("arithmetic %q: %w", s, err)
	}
	if p.pos < len(p.tokens) && p.tokens[p.pos].kind != tokEOF {
		return decimal.Zero, fmt.Errorf("arithmetic %q: unexpected token %q", s, p.tokens[p.pos].val)
	}
	return result, nil
}

// --- tokenizer ---

type tokenKind int

const (
	tokNumber tokenKind = iota
	tokIdent
	tokPlus
	tokMinus
	tokStar
	tokSlash
	tokLParen
	tokRParen
	tokComma
	tokEOF
)

type arithToken struct {
	kind tokenKind
	val  string
}

func tokenize(s string) ([]arithToken, error) {
	var tokens []arithToken
	i := 0
	for i < len(s) {
		ch := rune(s[i])
		switch {
		case unicode.IsSpace(ch):
			i++
		case ch == '+':
			tokens = append(tokens, arithToken{tokPlus, "+"})
			i++
		case ch == '-':
			tokens = append(tokens, arithToken{tokMinus, "-"})
			i++
		case ch == '*':
			tokens = append(tokens, arithToken{tokStar, "*"})
			i++
		case ch == '/':
			tokens = append(tokens, arithToken{tokSlash, "/"})
			i++
		case ch == '(':
			tokens = append(tokens, arithToken{tokLParen, "("})
			i++
		case ch == ')':
			tokens = append(tokens, arithToken{tokRParen, ")"})
			i++
		case ch == ',':
			tokens = append(tokens, arithToken{tokComma, ","})
			i++
		case unicode.IsDigit(ch) || ch == '.':
			j := i
			for j < len(s) && (unicode.IsDigit(rune(s[j])) || s[j] == '.') {
				j++
			}
			tokens = append(tokens, arithToken{tokNumber, s[i:j]})
			i = j
		case unicode.IsLetter(ch) || ch == '_':
			j := i
			for j < len(s) && (unicode.IsLetter(rune(s[j])) || unicode.IsDigit(rune(s[j])) || s[j] == '_') {
				j++
			}
			tokens = append(tokens, arithToken{tokIdent, s[i:j]})
			i = j
		default:
			return nil, fmt.Errorf("unexpected character %q at position %d", ch, i)
		}
	}
	tokens = append(tokens, arithToken{tokEOF, ""})
	return tokens, nil
}

// --- recursive descent parser ---

type arithParser struct {
	tokens []arithToken
	pos    int
	vars   map[string]interface{}
}

func (p *arithParser) peek() arithToken {
	if p.pos >= len(p.tokens) {
		return arithToken{tokEOF, ""}
	}
	return p.tokens[p.pos]
}

func (p *arithParser) consume() arithToken {
	t := p.peek()
	p.pos++
	return t
}

// parseExpr handles + and -
func (p *arithParser) parseExpr() (decimal.Decimal, error) {
	left, err := p.parseTerm()
	if err != nil {
		return decimal.Zero, err
	}
	for p.peek().kind == tokPlus || p.peek().kind == tokMinus {
		op := p.consume()
		right, err := p.parseTerm()
		if err != nil {
			return decimal.Zero, err
		}
		if op.kind == tokPlus {
			left = left.Add(right)
		} else {
			left = left.Sub(right)
		}
	}
	return left, nil
}

// parseTerm handles * and /
func (p *arithParser) parseTerm() (decimal.Decimal, error) {
	left, err := p.parseFactor()
	if err != nil {
		return decimal.Zero, err
	}
	for p.peek().kind == tokStar || p.peek().kind == tokSlash {
		op := p.consume()
		right, err := p.parseFactor()
		if err != nil {
			return decimal.Zero, err
		}
		if op.kind == tokStar {
			left = left.Mul(right)
		} else {
			if right.IsZero() {
				return decimal.Zero, fmt.Errorf("division by zero")
			}
			left = left.Div(right)
		}
	}
	return left, nil
}

// parseFactor handles literals, variable lookups, function calls, and parenthesized expressions.
func (p *arithParser) parseFactor() (decimal.Decimal, error) {
	t := p.peek()
	switch t.kind {
	case tokNumber:
		p.consume()
		d, err := decimal.NewFromString(t.val)
		if err != nil {
			return decimal.Zero, fmt.Errorf("invalid number %q", t.val)
		}
		return d, nil

	case tokIdent:
		p.consume()
		// Check if next token is '(' -> function call
		if p.peek().kind == tokLParen {
			return p.parseFuncCall(t.val)
		}
		// Variable lookup
		v, ok := p.vars[t.val]
		if !ok {
			return decimal.Zero, fmt.Errorf("variable %q not found", t.val)
		}
		return toDecimal(v)

	case tokMinus:
		p.consume()
		d, err := p.parseFactor()
		if err != nil {
			return decimal.Zero, err
		}
		return d.Neg(), nil

	case tokLParen:
		p.consume()
		d, err := p.parseExpr()
		if err != nil {
			return decimal.Zero, err
		}
		if p.peek().kind != tokRParen {
			return decimal.Zero, fmt.Errorf("expected ')'")
		}
		p.consume()
		return d, nil

	default:
		return decimal.Zero, fmt.Errorf("unexpected token %q", t.val)
	}
}

func (p *arithParser) parseFuncCall(name string) (decimal.Decimal, error) {
	p.consume() // consume '('
	var args []decimal.Decimal
	for p.peek().kind != tokRParen && p.peek().kind != tokEOF {
		arg, err := p.parseExpr()
		if err != nil {
			return decimal.Zero, err
		}
		args = append(args, arg)
		if p.peek().kind == tokComma {
			p.consume()
		}
	}
	if p.peek().kind != tokRParen {
		return decimal.Zero, fmt.Errorf("expected ')' after function call %q", name)
	}
	p.consume()

	fn, ok := registeredFuncs[name]
	if !ok {
		return decimal.Zero, fmt.Errorf("unknown function %q", name)
	}
	return fn(args...), nil
}
