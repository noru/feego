package feeengine

import (
	"fmt"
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
