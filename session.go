package feeengine

import "github.com/shopspring/decimal"

// Session holds all mutable state for one fee calculation.
// Create via Engine.NewSession; do not construct directly.
type Session struct {
	engine  *Engine
	vars    map[string]interface{}
	audit   []AuditEntry
	done    map[string]bool // rule name → true once executed or skipped
	stepIdx int
}

// SetVars injects additional variables into the session.
// Can be called between Step() invocations to unblock pending rules.
func (s *Session) SetVars(vars map[string]interface{}) *Session {
	for k, v := range vars {
		s.vars[k] = v
	}
	return s
}

// Step executes one pass over all rules: runs every rule whose required vars are now present.
// DeriveVar outputs are injected immediately within the same pass, potentially unblocking later rules.
// Returns error on first rule failure; session state is preserved up to the failed rule.
func (s *Session) Step() (*StepResult, error) {
	step := &StepResult{}
	for _, rule := range s.engine.rules {
		if s.done[rule.Name] {
			continue
		}
		if !s.allRequiredPresent(rule) {
			continue
		}
		// Take variable snapshot before execution
		snap := s.varSnapshot()

		// Evaluate condition if present
		if rule.Condition != "" {
			matched, err := evalCondition(rule.Condition, s.vars)
			if err != nil {
				return nil, err
			}
			if !matched {
				s.audit = append(s.audit, AuditEntry{
					StepIndex:  s.stepIdx,
					RuleName:   rule.Name,
					InputSnap:  snap,
					Operation:  rule.Operation,
					Skipped:    true,
					SkipReason: "condition evaluated false: " + rule.Condition,
				})
				s.done[rule.Name] = true
				step.ExecutedRules = append(step.ExecutedRules, rule.Name)
				continue
			}
		}

		result, err := rule.Operation.execute(s.vars)
		if err != nil {
			return nil, err
		}

		// Tag fee items with rule name
		for i := range result.FeeItems {
			result.FeeItems[i].RuleName = rule.Name
		}

		// Inject derived vars immediately (may unblock later rules in same pass)
		for k, v := range result.DerivedVars {
			s.vars[k] = v
			step.DerivedVars = append(step.DerivedVars, k)
		}

		step.FeeItems = append(step.FeeItems, result.FeeItems...)
		step.ExecutedRules = append(step.ExecutedRules, rule.Name)

		s.audit = append(s.audit, AuditEntry{
			StepIndex: s.stepIdx,
			RuleName:  rule.Name,
			InputSnap: snap,
			Operation: rule.Operation,
			Output: AuditOutput{
				FeeItems:    result.FeeItems,
				DerivedVars: result.DerivedVars,
			},
		})
		s.done[rule.Name] = true
	}
	s.stepIdx++
	return step, nil
}

// StepAll calls Step() repeatedly until no more rules can be executed.
func (s *Session) StepAll() (*Result, error) {
	for {
		before := len(s.done)
		_, err := s.Step()
		if err != nil {
			return nil, err
		}
		if len(s.done) == before {
			break // no progress made
		}
	}
	return s.Result(), nil
}

// Result returns a snapshot of the current session state.
func (s *Session) Result() *Result {
	var feeItems []FeeItem
	for _, entry := range s.audit {
		feeItems = append(feeItems, entry.Output.FeeItems...)
	}

	summary := make(map[string]decimal.Decimal)
	for _, item := range feeItems {
		summary[item.Currency] = summary[item.Currency].Add(item.Amount)
	}

	var pending []string
	for _, rule := range s.engine.rules {
		if !s.done[rule.Name] {
			pending = append(pending, rule.Name)
		}
	}

	audit := make([]AuditEntry, len(s.audit))
	copy(audit, s.audit)

	return &Result{
		FeeItems: feeItems,
		Summary:  summary,
		Audit:    audit,
		Pending:  pending,
	}
}

func (s *Session) allRequiredPresent(rule Rule) bool {
	for _, req := range rule.Requires {
		if _, ok := s.vars[req]; !ok {
			return false
		}
	}
	return true
}

func (s *Session) varSnapshot() map[string]interface{} {
	snap := make(map[string]interface{}, len(s.vars))
	for k, v := range s.vars {
		snap[k] = v
	}
	return snap
}
