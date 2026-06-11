package feeengine

import "fmt"

// Engine holds compiled rules and creates Sessions.
// Engine is stateless and safe to use concurrently.
type Engine struct {
	rules []Rule
}

// New creates an Engine from the given rules.
// Returns error if any rule has no name or no operation.
func New(rules ...Rule) (*Engine, error) {
	for i, r := range rules {
		if r.Name == "" {
			return nil, fmt.Errorf("rule at index %d has no name", i)
		}
		if r.Operation == nil {
			return nil, fmt.Errorf("rule %q has no operation", r.Name)
		}
	}
	return &Engine{rules: rules}, nil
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
