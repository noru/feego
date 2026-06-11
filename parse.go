package feeengine

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// rawRule is the intermediate unmarshalled form before type resolution.
type rawRule struct {
	Name        string                 `yaml:"name"`
	Description string                 `yaml:"description"`
	Requires    []string               `yaml:"requires"`
	Condition   string                 `yaml:"condition"`
	Operation   map[string]interface{} `yaml:"operation"`
}

// ParseRules parses rules from YAML or JSON bytes.
// Each rule must have an operation with a "type" field matching a known or registered operation type.
func ParseRules(data []byte) ([]Rule, error) {
	var raw []rawRule
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse rules: %w", err)
	}
	rules := make([]Rule, 0, len(raw))
	for _, r := range raw {
		op, err := parseOperation(r.Operation)
		if err != nil {
			return nil, fmt.Errorf("rule %q: %w", r.Name, err)
		}
		rules = append(rules, Rule{
			Name:        r.Name,
			Description: r.Description,
			Requires:    r.Requires,
			Condition:   r.Condition,
			Operation:   op,
		})
	}
	return rules, nil
}

func parseOperation(params map[string]interface{}) (Operation, error) {
	typVal, ok := params["type"]
	if !ok {
		return nil, fmt.Errorf("operation missing 'type' field")
	}
	typ, ok := typVal.(string)
	if !ok {
		return nil, fmt.Errorf("operation 'type' must be a string")
	}

	switch typ {
	case "flat_fee":
		return parseFlatFee(params)
	case "percent_fee":
		return parsePercentFee(params)
	case "tiered_fee":
		return parseTieredFee(params)
	case "derive_var":
		return parseDeriveVar(params)
	case "conditional":
		return parseConditional(params)
	default:
		if factory, ok := registeredOps[typ]; ok {
			return factory(params)
		}
		return nil, fmt.Errorf("unknown operation type %q", typ)
	}
}

func parseFlatFee(p map[string]interface{}) (Operation, error) {
	amount, err := requireString(p, "amount")
	if err != nil {
		return nil, err
	}
	currency, err := requireString(p, "currency")
	if err != nil {
		return nil, err
	}
	return FlatFee{Amount: amount, Currency: currency}, nil
}

func parsePercentFee(p map[string]interface{}) (Operation, error) {
	basis, err := requireString(p, "basis")
	if err != nil {
		return nil, err
	}
	rate, err := requireString(p, "rate")
	if err != nil {
		return nil, err
	}
	currency, err := requireString(p, "currency")
	if err != nil {
		return nil, err
	}
	return PercentFee{Basis: basis, Rate: rate, Currency: currency}, nil
}

func parseTieredFee(p map[string]interface{}) (Operation, error) {
	basis, err := requireString(p, "basis")
	if err != nil {
		return nil, err
	}
	mode, err := requireString(p, "mode")
	if err != nil {
		return nil, err
	}
	currency, err := requireString(p, "currency")
	if err != nil {
		return nil, err
	}
	tiersRaw, ok := p["tiers"]
	if !ok {
		return nil, fmt.Errorf("tiered_fee missing 'tiers'")
	}
	tiersList, ok := tiersRaw.([]interface{})
	if !ok {
		return nil, fmt.Errorf("tiered_fee 'tiers' must be a list")
	}
	tiers := make([]Tier, 0, len(tiersList))
	for _, t := range tiersList {
		m, ok := t.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("each tier must be a map")
		}
		rate, err := requireString(m, "rate")
		if err != nil {
			return nil, err
		}
		tier := Tier{Rate: rate}
		if upTo, ok := m["up_to"]; ok {
			s := fmt.Sprintf("%v", upTo)
			tier.UpTo = &s
		}
		tiers = append(tiers, tier)
	}
	return TieredFee{Basis: basis, Mode: mode, Tiers: tiers, Currency: currency}, nil
}

func parseDeriveVar(p map[string]interface{}) (Operation, error) {
	outputsRaw, ok := p["outputs"]
	if !ok {
		return nil, fmt.Errorf("derive_var missing 'outputs'")
	}
	outputsMap, ok := outputsRaw.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("derive_var 'outputs' must be a map")
	}
	outputs := make(map[string]string, len(outputsMap))
	for k, v := range outputsMap {
		outputs[k] = fmt.Sprintf("%v", v)
	}
	return DeriveVar{Outputs: outputs}, nil
}

func parseConditional(p map[string]interface{}) (Operation, error) {
	casesRaw, ok := p["cases"]
	if !ok {
		return nil, fmt.Errorf("conditional missing 'cases'")
	}
	casesList, ok := casesRaw.([]interface{})
	if !ok {
		return nil, fmt.Errorf("conditional 'cases' must be a list")
	}
	cases := make([]ConditionalCase, 0, len(casesList))
	for _, c := range casesList {
		m, ok := c.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("each case must be a map")
		}
		cond, err := requireString(m, "condition")
		if err != nil {
			return nil, err
		}
		opMap, ok := m["operation"].(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("case missing 'operation'")
		}
		op, err := parseOperation(opMap)
		if err != nil {
			return nil, err
		}
		cases = append(cases, ConditionalCase{Condition: cond, Operation: op})
	}
	return Conditional{Cases: cases}, nil
}

func requireString(m map[string]interface{}, key string) (string, error) {
	v, ok := m[key]
	if !ok {
		return "", fmt.Errorf("missing required field %q", key)
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("field %q must be a string, got %T", key, v)
	}
	return s, nil
}
