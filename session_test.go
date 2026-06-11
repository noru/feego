package feeengine

import (
	"testing"

	"github.com/shopspring/decimal"
)

func makeTestEngine(rules ...Rule) *Engine {
	e, err := New(rules...)
	if err != nil {
		panic(err)
	}
	return e
}

func TestSession_StepAll_Simple(t *testing.T) {
	engine := makeTestEngine(Rule{
		Name:      "service_fee",
		Requires:  []string{"amount"},
		Operation: PercentFee{Basis: "amount", Rate: "0.02", Currency: "USD"},
	})
	session := engine.NewSession(map[string]interface{}{
		"amount": decimal.NewFromInt(1000),
	})
	result, err := session.StepAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(result.FeeItems) != 1 {
		t.Fatalf("expected 1 fee item, got %d", len(result.FeeItems))
	}
	if !result.FeeItems[0].Amount.Equal(decimal.NewFromInt(20)) {
		t.Errorf("got %s, want 20", result.FeeItems[0].Amount)
	}
	if result.FeeItems[0].RuleName != "service_fee" {
		t.Errorf("expected RuleName=service_fee, got %q", result.FeeItems[0].RuleName)
	}
	if len(result.Audit) != 1 {
		t.Errorf("expected 1 audit entry, got %d", len(result.Audit))
	}
}

func TestSession_PendingRule_UnlockedBySetVars(t *testing.T) {
	engine := makeTestEngine(Rule{
		Name:      "fee",
		Requires:  []string{"amount", "rate"},
		Operation: PercentFee{Basis: "amount", Rate: "$rate", Currency: "USD"},
	})
	session := engine.NewSession(map[string]interface{}{
		"amount": decimal.NewFromInt(500),
		// rate not yet provided
	})
	step1, err := session.Step()
	if err != nil {
		t.Fatal(err)
	}
	if len(step1.ExecutedRules) != 0 {
		t.Error("expected no rules executed in step1")
	}

	session.SetVars(map[string]interface{}{"rate": decimal.NewFromFloat(0.1)})
	step2, err := session.Step()
	if err != nil {
		t.Fatal(err)
	}
	if len(step2.ExecutedRules) != 1 {
		t.Fatalf("expected 1 rule in step2, got %d", len(step2.ExecutedRules))
	}
	result := session.Result()
	if !result.FeeItems[0].Amount.Equal(decimal.NewFromInt(50)) {
		t.Errorf("got %s, want 50", result.FeeItems[0].Amount)
	}
}

func TestSession_DeriveVar_UnblocksNextRule(t *testing.T) {
	engine := makeTestEngine(
		Rule{
			Name:      "decompose",
			Requires:  []string{"gross", "rate"},
			Operation: DeriveVar{Outputs: map[string]string{"base": "gross / (1 + rate)"}},
		},
		Rule{
			Name:      "fee",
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
	if len(result.FeeItems) != 1 {
		t.Fatalf("expected 1 fee item, got %d", len(result.FeeItems))
	}
	expected := decimal.NewFromFloat(103).Sub(decimal.NewFromFloat(103).Div(decimal.NewFromFloat(1.03)))
	if !result.FeeItems[0].Amount.Equal(expected) {
		t.Errorf("got %s, want %s", result.FeeItems[0].Amount, expected)
	}
}

func TestSession_SkippedRule_RecordedInAudit(t *testing.T) {
	engine := makeTestEngine(Rule{
		Name:      "vip_discount",
		Requires:  []string{"amount", "user_type"},
		Condition: `user_type == "vip"`,
		Operation: FlatFee{Amount: "-10", Currency: "USD"},
	})
	session := engine.NewSession(map[string]interface{}{
		"amount":    decimal.NewFromInt(100),
		"user_type": "basic",
	})
	result, err := session.StepAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(result.FeeItems) != 0 {
		t.Error("expected no fee items for non-vip user")
	}
	if len(result.Audit) != 1 {
		t.Fatalf("expected 1 audit entry, got %d", len(result.Audit))
	}
	if !result.Audit[0].Skipped {
		t.Error("expected audit entry to be marked Skipped")
	}
}

func TestSession_Summary(t *testing.T) {
	engine := makeTestEngine(
		Rule{
			Name:      "fee_usd",
			Requires:  []string{"amount"},
			Operation: FlatFee{Amount: "30", Currency: "USD"},
		},
		Rule{
			Name:      "fee_eur",
			Requires:  []string{"amount"},
			Operation: FlatFee{Amount: "20", Currency: "EUR"},
		},
		Rule{
			Name:      "fee_usd2",
			Requires:  []string{"amount"},
			Operation: FlatFee{Amount: "10", Currency: "USD"},
		},
	)
	session := engine.NewSession(map[string]interface{}{"amount": decimal.NewFromInt(100)})
	result, err := session.StepAll()
	if err != nil {
		t.Fatal(err)
	}
	if !result.Summary["USD"].Equal(decimal.NewFromInt(40)) {
		t.Errorf("USD summary: got %s, want 40", result.Summary["USD"])
	}
	if !result.Summary["EUR"].Equal(decimal.NewFromInt(20)) {
		t.Errorf("EUR summary: got %s, want 20", result.Summary["EUR"])
	}
}

func TestSession_Pending(t *testing.T) {
	engine := makeTestEngine(Rule{
		Name:      "needs_x",
		Requires:  []string{"x"},
		Operation: FlatFee{Amount: "$x", Currency: "USD"},
	})
	session := engine.NewSession(nil)
	result, err := session.StepAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pending) != 1 || result.Pending[0] != "needs_x" {
		t.Errorf("expected [needs_x] in Pending, got %v", result.Pending)
	}
}

func TestSession_AuditInputSnap(t *testing.T) {
	engine := makeTestEngine(Rule{
		Name:      "fee",
		Requires:  []string{"amount"},
		Operation: PercentFee{Basis: "amount", Rate: "0.1", Currency: "USD"},
	})
	vars := map[string]interface{}{"amount": decimal.NewFromInt(200)}
	session := engine.NewSession(vars)
	result, _ := session.StepAll()

	snap := result.Audit[0].InputSnap
	amountInSnap, ok := snap["amount"]
	if !ok {
		t.Fatal("expected 'amount' in InputSnap")
	}
	d, _ := toDecimal(amountInSnap)
	if !d.Equal(decimal.NewFromInt(200)) {
		t.Errorf("InputSnap amount: got %s, want 200", d)
	}
}
