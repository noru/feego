package feego

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestNew_RejectsRuleWithNoName(t *testing.T) {
	_, err := New(Rule{Operation: FlatFee{Amount: "10", Currency: "USD"}})
	if err == nil {
		t.Error("expected error for rule with no name")
	}
}

func TestNew_RejectsRuleWithNoOperation(t *testing.T) {
	_, err := New(Rule{Name: "fee"})
	if err == nil {
		t.Error("expected error for rule with no operation")
	}
}

func TestNew_RejectsDuplicateRuleName(t *testing.T) {
	_, err := New(
		Rule{Name: "fee", Operation: FlatFee{Amount: "10", Currency: "USD"}},
		Rule{Name: "fee", Operation: FlatFee{Amount: "20", Currency: "USD"}},
	)
	if err == nil {
		t.Error("expected error for duplicate rule name")
	}
}

func TestNew_RejectsInvalidConditionSyntax(t *testing.T) {
	_, err := New(Rule{
		Name:      "fee",
		Condition: "amount >>>< 100",
		Operation: FlatFee{Amount: "10", Currency: "USD"},
	})
	if err == nil {
		t.Error("expected error for invalid condition syntax")
	}
}

func TestEngine_NewSession_NilVars(t *testing.T) {
	e, _ := New(Rule{Name: "fee", Operation: FlatFee{Amount: "5", Currency: "USD"}})
	s := e.NewSession(nil)
	if s == nil {
		t.Fatal("expected non-nil session")
	}
}

func TestEngine_SolveInclusive_PureRate(t *testing.T) {
	// fee = 3% of amount; targetTotal=103 → amount≈100, fees≈3
	engine := makeTestEngine(Rule{
		Name:     "fee",
		Requires: []string{"amount"},
		Operation: PercentFee{Basis: "amount", Rate: "0.03", Currency: "USD"},
	})
	sr, err := engine.SolveInclusive(nil, "amount", decimal.NewFromFloat(103), "USD")
	if err != nil {
		t.Fatal(err)
	}
	if sr.BasisValue.Sub(decimal.NewFromFloat(100)).Abs().GreaterThan(decimal.NewFromFloat(0.01)) {
		t.Errorf("BasisValue: got %s, want ~100", sr.BasisValue)
	}
	if sr.Summary["USD"].Sub(decimal.NewFromFloat(3)).Abs().GreaterThan(decimal.NewFromFloat(0.01)) {
		t.Errorf("fees: got %s, want ~3", sr.Summary["USD"])
	}
}

func TestEngine_SolveInclusive_WithFixedFee(t *testing.T) {
	// fee = 10% of amount + 10 fixed; targetTotal=120 → amount≈100, fees≈20
	engine := makeTestEngine(
		Rule{
			Name:     "rate_fee",
			Requires: []string{"amount"},
			Operation: PercentFee{Basis: "amount", Rate: "0.10", Currency: "USD"},
		},
		Rule{
			Name:      "fixed_fee",
			Operation: FlatFee{Amount: "10", Currency: "USD"},
		},
	)
	sr, err := engine.SolveInclusive(nil, "amount", decimal.NewFromFloat(120), "USD")
	if err != nil {
		t.Fatal(err)
	}
	total := sr.BasisValue.Add(sr.Summary["USD"])
	if total.Sub(decimal.NewFromFloat(120)).Abs().GreaterThan(decimal.NewFromFloat(0.01)) {
		t.Errorf("total: got %s, want ~120", total)
	}
}
