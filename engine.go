package feego

import (
	"fmt"

	"github.com/expr-lang/expr"
	"github.com/shopspring/decimal"
)

// Engine holds compiled rules and creates Sessions.
// Engine is stateless and safe to use concurrently.
type Engine struct {
	rules []Rule
}

// New creates an Engine from the given rules.
// Returns error if any rule has no name, no operation, a duplicate name, or invalid condition syntax.
func New(rules ...Rule) (*Engine, error) {
	seen := make(map[string]bool)
	for i, r := range rules {
		if r.Name == "" {
			return nil, fmt.Errorf("rule at index %d has no name", i)
		}
		if r.Operation == nil {
			return nil, fmt.Errorf("rule %q has no operation", r.Name)
		}
		if seen[r.Name] {
			return nil, fmt.Errorf("duplicate rule name %q", r.Name)
		}
		seen[r.Name] = true
		if r.Condition != "" {
			if _, err := expr.Compile(r.Condition, expr.AsBool()); err != nil {
				return nil, fmt.Errorf("rule %q has invalid condition: %w", r.Name, err)
			}
		}
	}
	return &Engine{rules: rules}, nil
}

// SolveInclusive finds the value of basisVar such that basisVar + fees ≈ targetTotal
// for the given currency. Useful for fee-included (gross-up) calculations where the
// caller knows the total the payer will pay but needs to determine the net base amount.
//
// It iterates using Newton's method, estimating the effective rate from the first
// iteration to set the step size. Converges within 0.001 of targetTotal or returns error.
func (e *Engine) SolveInclusive(
	vars map[string]interface{},
	basisVar string,
	targetTotal decimal.Decimal,
	currency string,
) (*SolveResult, error) {
	const maxIterations = 50
	tolerance := decimal.NewFromFloat(0.001)
	one := decimal.NewFromInt(1)

	estimate := targetTotal.Mul(decimal.NewFromFloat(0.9))
	divisor := one // calibrated after first iteration

	for i := 0; i < maxIterations; i++ {
		v := make(map[string]interface{}, len(vars)+1)
		for k, val := range vars {
			v[k] = val
		}
		v[basisVar] = estimate

		result, err := e.NewSession(v).StepAll()
		if err != nil {
			return nil, fmt.Errorf("solve_inclusive iteration %d: %w", i+1, err)
		}

		fees := result.Summary[currency]
		total := estimate.Add(fees)

		if total.Sub(targetTotal).Abs().LessThan(tolerance) {
			return &SolveResult{Result: result, BasisValue: estimate, Iterations: i + 1}, nil
		}

		// After first pass, estimate marginal rate via finite difference:
		// d(total)/d(estimate) ≈ 1 + combined_rate (e.g. 1.03).
		// Using fees/estimate (average rate) overestimates when fixed fees are present,
		// producing a too-small Newton step and more iterations.
		if i == 0 && estimate.IsPositive() {
			eps := estimate.Mul(decimal.NewFromFloat(0.001))
			vc := make(map[string]interface{}, len(vars)+1)
			for k, val := range vars {
				vc[k] = val
			}
			vc[basisVar] = estimate.Add(eps)
			if rc, err2 := e.NewSession(vc).StepAll(); err2 == nil {
				total2 := estimate.Add(eps).Add(rc.Summary[currency])
				if d := total2.Sub(total).Div(eps); d.IsPositive() {
					divisor = d
				}
			}
		}

		next := estimate.Add(targetTotal.Sub(total).Div(divisor))
		if next.IsNegative() || next.GreaterThan(targetTotal) {
			next = targetTotal.Mul(decimal.NewFromFloat(0.9))
		}
		estimate = next
	}

	return nil, fmt.Errorf("solve_inclusive: did not converge within %d iterations", maxIterations)
}

// NewSession creates a new Session with the given initial variables.
// Pass nil for vars to start with an empty variable set.
func (e *Engine) NewSession(vars map[string]interface{}) *Session {
	v := make(map[string]interface{})
	for k, val := range vars {
		v[k] = val
	}
	return &Session{
		engine: e,
		vars:   v,
		done:   make(map[string]bool),
	}
}
