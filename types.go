package feego

import "github.com/shopspring/decimal"

// FeeItem is a single fee amount with a currency label.
type FeeItem struct {
	RuleName string
	Amount   decimal.Decimal
	Currency string
}

// OperationResult is returned by every Operation.Execute call.
type OperationResult struct {
	FeeItems    []FeeItem
	DerivedVars map[string]interface{} // nil if no vars derived
}

// AuditOutput is the output portion of an AuditEntry.
type AuditOutput struct {
	FeeItems    []FeeItem
	DerivedVars map[string]interface{}
}

// AuditEntry records one rule execution (or skip) in an immutable chain.
type AuditEntry struct {
	StepIndex  int
	RuleName   string
	InputSnap  map[string]interface{} // snapshot of session vars at execution time
	Operation  Operation
	Output     AuditOutput
	Skipped    bool
	SkipReason string // set when Skipped=true
}

// StepResult is returned by Session.Step — what happened in one pass.
type StepResult struct {
	ExecutedRules []string
	FeeItems      []FeeItem // produced in this step only
	DerivedVars   []string  // var names derived in this step
}

// Result is a snapshot of the full session state at any point.
type Result struct {
	FeeItems []FeeItem
	Summary  map[string]decimal.Decimal // aggregated by currency
	Audit    []AuditEntry
	Pending  []string // rule names still waiting for variables
}

// SolveResult is returned by Engine.SolveInclusive.
type SolveResult struct {
	*Result
	BasisValue decimal.Decimal // converged value of the basis variable
	Iterations int
}
