package feeengine

import (
	"testing"

	"github.com/shopspring/decimal"
)

var yamlRules = []byte(`
- name: vip_discount
  description: "10 USD discount for VIP users"
  requires: [amount, user_type]
  condition: 'user_type == "vip"'
  operation:
    type: flat_fee
    amount: "-10"
    currency: USD

- name: tiered_fee
  requires: [amount]
  operation:
    type: tiered_fee
    basis: amount
    mode: marginal
    tiers:
      - up_to: "1000"
        rate: "0.03"
      - rate: "0.01"
    currency: USD

- name: decompose
  requires: [gross, rate]
  operation:
    type: derive_var
    outputs:
      base: "gross / (1 + rate)"

- name: percent
  requires: [amount]
  operation:
    type: percent_fee
    basis: amount
    rate: "0.02"
    currency: EUR
`)

func TestParseRules_FlatFee(t *testing.T) {
	rules, err := ParseRules(yamlRules)
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 4 {
		t.Fatalf("expected 4 rules, got %d", len(rules))
	}
	r := rules[0]
	if r.Name != "vip_discount" {
		t.Errorf("expected name vip_discount, got %q", r.Name)
	}
	if len(r.Requires) != 2 {
		t.Errorf("expected 2 requires, got %d", len(r.Requires))
	}
	if r.Condition == "" {
		t.Error("expected condition to be set")
	}
	_, ok := r.Operation.(FlatFee)
	if !ok {
		t.Errorf("expected FlatFee operation, got %T", r.Operation)
	}
}

func TestParseRules_TieredFee(t *testing.T) {
	rules, _ := ParseRules(yamlRules)
	r := rules[1]
	tf, ok := r.Operation.(TieredFee)
	if !ok {
		t.Fatalf("expected TieredFee, got %T", r.Operation)
	}
	if tf.Mode != "marginal" {
		t.Errorf("expected mode=marginal, got %q", tf.Mode)
	}
	if len(tf.Tiers) != 2 {
		t.Errorf("expected 2 tiers, got %d", len(tf.Tiers))
	}
	if tf.Tiers[1].UpTo != nil {
		t.Error("last tier should have nil UpTo")
	}
}

func TestParseRules_DeriveVar(t *testing.T) {
	rules, _ := ParseRules(yamlRules)
	r := rules[2]
	dv, ok := r.Operation.(DeriveVar)
	if !ok {
		t.Fatalf("expected DeriveVar, got %T", r.Operation)
	}
	if dv.Outputs["base"] != "gross / (1 + rate)" {
		t.Errorf("unexpected output expr: %q", dv.Outputs["base"])
	}
}

func TestParseRules_CanCreateEngine(t *testing.T) {
	rules, err := ParseRules(yamlRules)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := New(rules...)
	if err != nil {
		t.Fatal(err)
	}
	session := engine.NewSession(map[string]interface{}{
		"amount":    decimal.NewFromInt(500),
		"user_type": "vip",
	})
	result, err := session.StepAll()
	if err != nil {
		t.Fatal(err)
	}
	// vip_discount: -10 USD (condition matches)
	// tiered_fee: 500 * 0.03 = 15 USD (marginal, all in first tier)
	// percent: 500 * 0.02 = 10 EUR
	usd := result.Summary["USD"]
	eur := result.Summary["EUR"]
	if !usd.Equal(decimal.NewFromInt(5)) { // -10 + 15 = 5
		t.Errorf("USD summary: got %s, want 5", usd)
	}
	if !eur.Equal(decimal.NewFromInt(10)) {
		t.Errorf("EUR summary: got %s, want 10", eur)
	}
}

func TestParseRules_UnknownType(t *testing.T) {
	bad := []byte(`
- name: x
  operation:
    type: unknown_op
`)
	_, err := ParseRules(bad)
	if err == nil {
		t.Error("expected error for unknown operation type")
	}
}
