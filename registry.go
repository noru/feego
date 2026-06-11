package feeengine

import "github.com/shopspring/decimal"

// registeredFuncs holds custom arithmetic functions available in expressions.
var registeredFuncs = map[string]func(args ...decimal.Decimal) decimal.Decimal{}

// registeredOps holds factories for custom operation types (used by ParseRules).
var registeredOps = map[string]func(params map[string]interface{}) (Operation, error){}

// RegisterFunc makes a function available in arithmetic expressions and DeriveVar outputs.
// Call at program startup before creating any Engine.
func RegisterFunc(name string, fn func(args ...decimal.Decimal) decimal.Decimal) {
	registeredFuncs[name] = fn
}

// RegisterOperation registers a factory for a custom operation type.
// The factory receives the raw YAML/JSON params map and must return an Operation.
// Call at program startup before calling ParseRules.
func RegisterOperation(typeName string, factory func(params map[string]interface{}) (Operation, error)) {
	registeredOps[typeName] = factory
}
