package feeengine

// Operation is implemented by all typed fee operations.
// Execute receives the current session variables and returns fees or derived vars.
type Operation interface {
	execute(vars map[string]interface{}) (OperationResult, error)
	opType() string // used in YAML discriminator and audit
}

// Rule is a named fee calculation unit with declared variable dependencies.
type Rule struct {
	Name        string
	Description string
	Requires    []string  // variable names; rule stays pending until all are present
	Condition   string    // optional boolean expression; false → rule skipped
	Operation   Operation
}
