package feeengine

import (
	"testing"

	"github.com/shopspring/decimal"
)

// Scenario 1: fee-included (gross-up)
func TestIntegration_FeeIncluded(t *testing.T) {
	engine := makeTestEngine(
		Rule{
			Name:     "decompose",
			Requires: []string{"gross", "rate"},
			Operation: DeriveVar{Outputs: map[string]string{
				"base": "gross / (1 + rate)",
			}},
		},
		Rule{
			Name:      "included_fee",
			Requires:  []string{"gross", "base"},
			Operation: FlatFee{Amount: "gross - base", Currency: "USD"},
		},
	)
	session := engine.NewSession(map[string]interface{}{
		"gross": decimal.NewFromFloat(103),
		"rate":  decimal.NewFromFloat(0.03),
	})
	result, err := session.StepAll()
	if err != nil {
		t.Fatal(err)
	}
	// gross=103, rate=0.03 → base=103/1.03=100, fee=3
	expected := decimal.NewFromFloat(3)
	got := result.Summary["USD"]
	if !got.Equal(expected) {
		t.Errorf("fee-included: got %s, want %s", got, expected)
	}
	if len(result.Audit) != 2 {
		t.Errorf("expected 2 audit entries, got %d", len(result.Audit))
	}
	if result.Audit[0].RuleName != "decompose" {
		t.Errorf("first audit entry should be decompose")
	}
	// Decompose should have a derived var in output
	if result.Audit[0].Output.DerivedVars["base"] == nil {
		t.Error("expected base in decompose audit output")
	}
}

// Scenario 2: incremental async parameter injection
func TestIntegration_AsyncParams(t *testing.T) {
	engine := makeTestEngine(
		Rule{
			Name:      "network_fee",
			Requires:  []string{"network_fee_usd"},
			Operation: FlatFee{Amount: "$network_fee_usd", Currency: "USD"},
		},
		Rule{
			Name:      "service_fee",
			Requires:  []string{"amount", "service_rate"},
			Operation: PercentFee{Basis: "amount", Rate: "$service_rate", Currency: "USD"},
		},
	)
	// Start with nothing
	session := engine.NewSession(nil)

	// First async batch arrives
	session.SetVars(map[string]interface{}{
		"network_fee_usd": decimal.NewFromFloat(2.5),
	})
	step1, err := session.Step()
	if err != nil {
		t.Fatal(err)
	}
	if len(step1.ExecutedRules) != 1 || step1.ExecutedRules[0] != "network_fee" {
		t.Errorf("expected network_fee in step1, got %v", step1.ExecutedRules)
	}

	// Second async batch arrives
	session.SetVars(map[string]interface{}{
		"amount":       decimal.NewFromFloat(1000),
		"service_rate": decimal.NewFromFloat(0.015),
	})
	step2, err := session.Step()
	if err != nil {
		t.Fatal(err)
	}
	if len(step2.ExecutedRules) != 1 || step2.ExecutedRules[0] != "service_fee" {
		t.Errorf("expected service_fee in step2, got %v", step2.ExecutedRules)
	}

	result := session.Result()
	// network_fee=2.5, service_fee=15 → total USD=17.5
	expected := decimal.NewFromFloat(17.5)
	if !result.Summary["USD"].Equal(expected) {
		t.Errorf("async params: got %s, want %s", result.Summary["USD"], expected)
	}
	if len(result.Pending) != 0 {
		t.Errorf("expected no pending rules, got %v", result.Pending)
	}
}

// Scenario 3: VIP discount + tiered fee + conditional
func TestIntegration_ConditionalAndTiered(t *testing.T) {
	engine := makeTestEngine(
		Rule{
			Name:     "discount",
			Requires: []string{"amount", "user_type"},
			Operation: Conditional{Cases: []ConditionalCase{
				{
					Condition: `user_type == "vip"`,
					Operation: FlatFee{Amount: "-20", Currency: "USD"},
				},
				{
					Condition: `user_type == "premium"`,
					Operation: FlatFee{Amount: "-10", Currency: "USD"},
				},
			}},
		},
		Rule{
			Name:     "processing_fee",
			Requires: []string{"amount"},
			Operation: TieredFee{
				Basis: "amount",
				Mode:  "marginal",
				Tiers: []Tier{
					{UpTo: strPtr("1000"), Rate: "0.03"},
					{Rate: "0.01"},
				},
				Currency: "USD",
			},
		},
	)

	// VIP user, amount=2000
	session := engine.NewSession(map[string]interface{}{
		"amount":    decimal.NewFromInt(2000),
		"user_type": "vip",
	})
	result, err := session.StepAll()
	if err != nil {
		t.Fatal(err)
	}
	// discount: -20 USD (vip)
	// processing_fee: (1000*0.03) + (1000*0.01) = 30 + 10 = 40 USD
	// total: 20 USD
	if !result.Summary["USD"].Equal(decimal.NewFromInt(20)) {
		t.Errorf("vip+tiered: got %s, want 20", result.Summary["USD"])
	}

	// Basic user, amount=500
	session2 := engine.NewSession(map[string]interface{}{
		"amount":    decimal.NewFromInt(500),
		"user_type": "basic",
	})
	result2, err := session2.StepAll()
	if err != nil {
		t.Fatal(err)
	}
	// discount: no case matches → 0
	// processing_fee: 500*0.03 = 15 USD
	if !result2.Summary["USD"].Equal(decimal.NewFromInt(15)) {
		t.Errorf("basic+tiered: got %s, want 15", result2.Summary["USD"])
	}
	// Discount rule should be in audit as not-skipped (it ran, but no case matched)
	if len(result2.Audit) != 2 {
		t.Errorf("expected 2 audit entries for basic user, got %d", len(result2.Audit))
	}
}

// Scenario 4: full YAML-loaded pipeline
func TestIntegration_YAMLLoaded(t *testing.T) {
	yaml := []byte(`
- name: decompose
  requires: [gross, rate]
  operation:
    type: derive_var
    outputs:
      base: "gross / (1 + rate)"

- name: included_fee
  requires: [gross, base]
  operation:
    type: flat_fee
    amount: "gross - base"
    currency: USD

- name: service_fee
  requires: [base]
  operation:
    type: percent_fee
    basis: base
    rate: "0.01"
    currency: USD
`)
	rules, err := ParseRules(yaml)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := New(rules...)
	if err != nil {
		t.Fatal(err)
	}
	session := engine.NewSession(map[string]interface{}{
		"gross": decimal.NewFromFloat(202),
		"rate":  decimal.NewFromFloat(0.01),
	})
	result, err := session.StepAll()
	if err != nil {
		t.Fatal(err)
	}
	// gross=202, rate=0.01 → base=202/1.01=200
	// included_fee = 202-200 = 2
	// service_fee = 200*0.01 = 2
	// total USD = 4
	if !result.Summary["USD"].Equal(decimal.NewFromInt(4)) {
		t.Errorf("yaml loaded: got %s, want 4", result.Summary["USD"])
	}
	if len(result.Pending) != 0 {
		t.Errorf("expected no pending rules, got %v", result.Pending)
	}
}

// Scenario 5: audit chain completeness
func TestIntegration_AuditChain(t *testing.T) {
	engine := makeTestEngine(
		Rule{
			Name:      "fee_a",
			Requires:  []string{"x"},
			Operation: FlatFee{Amount: "10", Currency: "USD"},
		},
		Rule{
			Name:      "fee_b",
			Requires:  []string{"x"},
			Condition: "x > 100",
			Operation: FlatFee{Amount: "20", Currency: "USD"},
		},
	)
	session := engine.NewSession(map[string]interface{}{"x": decimal.NewFromInt(50)})
	result, _ := session.StepAll()

	if len(result.Audit) != 2 {
		t.Fatalf("expected 2 audit entries, got %d", len(result.Audit))
	}
	entryA := result.Audit[0]
	entryB := result.Audit[1]

	if entryA.Skipped {
		t.Error("fee_a should not be skipped")
	}
	if !entryB.Skipped {
		t.Error("fee_b should be skipped (x=50 < 100)")
	}
	if entryB.SkipReason == "" {
		t.Error("expected SkipReason for skipped rule")
	}
	// InputSnap should capture x=50 for both entries
	xA, _ := toDecimal(entryA.InputSnap["x"])
	if !xA.Equal(decimal.NewFromInt(50)) {
		t.Errorf("audit InputSnap: got %s, want 50", xA)
	}
}
