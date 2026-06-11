package feeengine

import (
	"fmt"

	"github.com/shopspring/decimal"
)

// --- FlatFee ---

// FlatFee produces a fixed-amount FeeItem.
// Amount accepts: decimal constant ("50"), variable reference ("$amount"), or arithmetic expression ("gross - base").
type FlatFee struct {
	Amount   string
	Currency string
}

func (f FlatFee) execute(vars map[string]interface{}) (OperationResult, error) {
	d, err := resolveValue(f.Amount, vars)
	if err != nil {
		return OperationResult{}, fmt.Errorf("flat_fee amount: %w", err)
	}
	return OperationResult{
		FeeItems: []FeeItem{{Amount: d, Currency: f.Currency}},
	}, nil
}

func (f FlatFee) opType() string { return "flat_fee" }

// --- PercentFee ---

// PercentFee produces a FeeItem equal to Basis * Rate.
// Rate accepts: decimal constant ("0.05"), variable reference ("$rate"), or arithmetic expression.
type PercentFee struct {
	Basis    string // variable name holding the base amount
	Rate     string
	Currency string
}

func (p PercentFee) execute(vars map[string]interface{}) (OperationResult, error) {
	basisVal, ok := vars[p.Basis]
	if !ok {
		return OperationResult{}, fmt.Errorf("percent_fee: basis variable %q not found", p.Basis)
	}
	basis, err := toDecimal(basisVal)
	if err != nil {
		return OperationResult{}, fmt.Errorf("percent_fee basis: %w", err)
	}
	rate, err := resolveValue(p.Rate, vars)
	if err != nil {
		return OperationResult{}, fmt.Errorf("percent_fee rate: %w", err)
	}
	return OperationResult{
		FeeItems: []FeeItem{{Amount: basis.Mul(rate), Currency: p.Currency}},
	}, nil
}

func (p PercentFee) opType() string { return "percent_fee" }

// --- TieredFee ---

// Tier is one band in a tiered fee schedule.
// UpTo nil means "catch-all" (applies to any amount above the previous tier).
type Tier struct {
	UpTo *string // decimal string; nil = no upper bound
	Rate string  // constant, $var, or expression
}

// TieredFee applies a stepped fee schedule to a basis variable.
// Mode "marginal": each band's rate applies only to the amount within that band.
// Mode "flat": the rate of the matching band applies to the full amount.
type TieredFee struct {
	Basis    string
	Mode     string // "marginal" or "flat"
	Tiers    []Tier
	Currency string
}

func (t TieredFee) execute(vars map[string]interface{}) (OperationResult, error) {
	basisVal, ok := vars[t.Basis]
	if !ok {
		return OperationResult{}, fmt.Errorf("tiered_fee: basis variable %q not found", t.Basis)
	}
	amount, err := toDecimal(basisVal)
	if err != nil {
		return OperationResult{}, fmt.Errorf("tiered_fee basis: %w", err)
	}

	var fee decimal.Decimal
	switch t.Mode {
	case "marginal":
		fee, err = t.calcMarginal(amount, vars)
	case "flat":
		fee, err = t.calcFlat(amount, vars)
	default:
		return OperationResult{}, fmt.Errorf("tiered_fee: unknown mode %q (use 'marginal' or 'flat')", t.Mode)
	}
	if err != nil {
		return OperationResult{}, err
	}
	return OperationResult{
		FeeItems: []FeeItem{{Amount: fee, Currency: t.Currency}},
	}, nil
}

func (t TieredFee) calcMarginal(amount decimal.Decimal, vars map[string]interface{}) (decimal.Decimal, error) {
	total := decimal.Zero
	prev := decimal.Zero
	for _, tier := range t.Tiers {
		if amount.LessThanOrEqual(prev) {
			break
		}
		rate, err := resolveValue(tier.Rate, vars)
		if err != nil {
			return decimal.Zero, err
		}
		if tier.UpTo == nil {
			total = total.Add(amount.Sub(prev).Mul(rate))
			break
		}
		upTo, err := decimal.NewFromString(*tier.UpTo)
		if err != nil {
			return decimal.Zero, fmt.Errorf("tiered_fee: invalid up_to %q", *tier.UpTo)
		}
		band := decimal.Min(amount, upTo).Sub(prev)
		if band.IsPositive() {
			total = total.Add(band.Mul(rate))
		}
		prev = upTo
	}
	return total, nil
}

func (t TieredFee) calcFlat(amount decimal.Decimal, vars map[string]interface{}) (decimal.Decimal, error) {
	for _, tier := range t.Tiers {
		if tier.UpTo == nil {
			rate, err := resolveValue(tier.Rate, vars)
			if err != nil {
				return decimal.Zero, err
			}
			return amount.Mul(rate), nil
		}
		upTo, err := decimal.NewFromString(*tier.UpTo)
		if err != nil {
			return decimal.Zero, fmt.Errorf("tiered_fee: invalid up_to %q", *tier.UpTo)
		}
		if amount.LessThanOrEqual(upTo) {
			rate, err := resolveValue(tier.Rate, vars)
			if err != nil {
				return decimal.Zero, err
			}
			return amount.Mul(rate), nil
		}
	}
	return decimal.Zero, nil
}

func (t TieredFee) opType() string { return "tiered_fee" }

// --- DeriveVar ---

// DeriveVar computes new variables from existing ones using arithmetic expressions.
// Derived variables are injected into the session and available to subsequent rules.
type DeriveVar struct {
	Outputs map[string]string // varName → arithmetic expression
}

func (d DeriveVar) execute(vars map[string]interface{}) (OperationResult, error) {
	derived := make(map[string]interface{}, len(d.Outputs))
	for name, expr := range d.Outputs {
		val, err := evalArithmetic(expr, vars)
		if err != nil {
			return OperationResult{}, fmt.Errorf("derive_var %q: %w", name, err)
		}
		derived[name] = val
	}
	return OperationResult{DerivedVars: derived}, nil
}

func (d DeriveVar) opType() string { return "derive_var" }

// --- Conditional ---

// ConditionalCase is one branch in a Conditional operation.
type ConditionalCase struct {
	Condition string
	Operation Operation
}

// Conditional selects the first case whose condition evaluates to true and executes its operation.
// If no case matches, it produces no output (recorded in audit as no-match).
type Conditional struct {
	Cases []ConditionalCase
}

func (c Conditional) execute(vars map[string]interface{}) (OperationResult, error) {
	for _, cas := range c.Cases {
		matched, err := evalCondition(cas.Condition, vars)
		if err != nil {
			return OperationResult{}, fmt.Errorf("conditional case condition: %w", err)
		}
		if matched {
			return cas.Operation.execute(vars)
		}
	}
	return OperationResult{}, nil // no case matched
}

func (c Conditional) opType() string { return "conditional" }
