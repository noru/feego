package feeengine

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestResolveValue_Constant(t *testing.T) {
	d, err := resolveValue("50.5", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Equal(decimal.NewFromFloat(50.5)) {
		t.Errorf("got %s", d)
	}
}

func TestResolveValue_VarRef(t *testing.T) {
	vars := map[string]interface{}{"rate": decimal.NewFromFloat(0.02)}
	d, err := resolveValue("$rate", vars)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Equal(decimal.NewFromFloat(0.02)) {
		t.Errorf("got %s", d)
	}
}

func TestResolveValue_MissingVar(t *testing.T) {
	_, err := resolveValue("$missing", map[string]interface{}{})
	if err == nil {
		t.Fatal("expected error for missing variable")
	}
}

func TestEvalArithmetic_Basic(t *testing.T) {
	vars := map[string]interface{}{
		"gross": decimal.NewFromFloat(103),
		"rate":  decimal.NewFromFloat(0.03),
	}
	d, err := evalArithmetic("gross / (1 + rate)", vars)
	if err != nil {
		t.Fatal(err)
	}
	// 103 / 1.03 = 100
	expected, _ := decimal.NewFromString("100")
	if !d.Equal(expected) {
		t.Errorf("got %s, want %s", d, expected)
	}
}

func TestEvalArithmetic_FourOps(t *testing.T) {
	vars := map[string]interface{}{
		"a": decimal.NewFromInt(10),
		"b": decimal.NewFromInt(3),
	}
	cases := []struct {
		expr string
		want string
	}{
		{"a + b", "13"},
		{"a - b", "7"},
		{"a * b", "30"},
		{"a / b", "3.333333333333333333333333333"},
	}
	for _, c := range cases {
		d, err := evalArithmetic(c.expr, vars)
		if err != nil {
			t.Fatalf("expr %q: %v", c.expr, err)
		}
		want, _ := decimal.NewFromString(c.want)
		if !d.Equal(want) {
			t.Errorf("expr %q: got %s, want %s", c.expr, d, want)
		}
	}
}

func TestEvalCondition_Comparisons(t *testing.T) {
	vars := map[string]interface{}{
		"amount":    1500.0,
		"user_type": "vip",
	}
	cases := []struct {
		cond string
		want bool
	}{
		{"amount > 1000", true},
		{"amount < 1000", false},
		{`user_type == "vip"`, true},
		{`user_type == "basic"`, false},
		{`amount > 1000 && user_type == "vip"`, true},
		{`amount > 2000 || user_type == "vip"`, true},
	}
	for _, c := range cases {
		got, err := evalCondition(c.cond, vars)
		if err != nil {
			t.Fatalf("cond %q: %v", c.cond, err)
		}
		if got != c.want {
			t.Errorf("cond %q: got %v, want %v", c.cond, got, c.want)
		}
	}
}

func TestEvalCondition_WithDecimalVar(t *testing.T) {
	vars := map[string]interface{}{
		"amount": decimal.NewFromFloat(1500),
	}
	got, err := evalCondition("amount > 1000", vars)
	if err != nil {
		t.Fatal(err)
	}
	if !got {
		t.Error("expected true")
	}
}
