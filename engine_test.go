package feeengine

import "testing"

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
