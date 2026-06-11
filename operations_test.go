package feeengine

import (
	"testing"

	"github.com/shopspring/decimal"
)

var testVars = map[string]interface{}{
	"amount":    decimal.NewFromFloat(1000),
	"rate":      decimal.NewFromFloat(0.05),
	"user_type": "vip",
}

func TestFlatFee_Constant(t *testing.T) {
	op := FlatFee{Amount: "50", Currency: "USD"}
	res, err := op.execute(testVars)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.FeeItems) != 1 {
		t.Fatalf("expected 1 fee item, got %d", len(res.FeeItems))
	}
	if !res.FeeItems[0].Amount.Equal(decimal.NewFromInt(50)) {
		t.Errorf("got %s", res.FeeItems[0].Amount)
	}
	if res.FeeItems[0].Currency != "USD" {
		t.Errorf("got currency %s", res.FeeItems[0].Currency)
	}
}

func TestFlatFee_VarRef(t *testing.T) {
	op := FlatFee{Amount: "$amount", Currency: "EUR"}
	res, err := op.execute(testVars)
	if err != nil {
		t.Fatal(err)
	}
	if !res.FeeItems[0].Amount.Equal(decimal.NewFromFloat(1000)) {
		t.Errorf("got %s", res.FeeItems[0].Amount)
	}
}

func TestFlatFee_Expression(t *testing.T) {
	vars := map[string]interface{}{
		"gross": decimal.NewFromFloat(103),
		"base":  decimal.NewFromFloat(100),
	}
	op := FlatFee{Amount: "gross - base", Currency: "USD"}
	res, err := op.execute(vars)
	if err != nil {
		t.Fatal(err)
	}
	if !res.FeeItems[0].Amount.Equal(decimal.NewFromInt(3)) {
		t.Errorf("got %s", res.FeeItems[0].Amount)
	}
}

func TestPercentFee(t *testing.T) {
	op := PercentFee{Basis: "amount", Rate: "0.05", Currency: "USD"}
	res, err := op.execute(testVars)
	if err != nil {
		t.Fatal(err)
	}
	// 1000 * 0.05 = 50
	if !res.FeeItems[0].Amount.Equal(decimal.NewFromInt(50)) {
		t.Errorf("got %s", res.FeeItems[0].Amount)
	}
}

func TestPercentFee_VarRate(t *testing.T) {
	op := PercentFee{Basis: "amount", Rate: "$rate", Currency: "USD"}
	res, err := op.execute(testVars)
	if err != nil {
		t.Fatal(err)
	}
	if !res.FeeItems[0].Amount.Equal(decimal.NewFromInt(50)) {
		t.Errorf("got %s", res.FeeItems[0].Amount)
	}
}

func TestTieredFee_Marginal(t *testing.T) {
	// Tiers: 0-1000 @ 3%, 1000-5000 @ 2%, >5000 @ 1%
	// amount=3000: (1000*0.03) + (2000*0.02) = 30 + 40 = 70
	op := TieredFee{
		Basis: "amount",
		Mode:  "marginal",
		Tiers: []Tier{
			{UpTo: strPtr("1000"), Rate: "0.03"},
			{UpTo: strPtr("5000"), Rate: "0.02"},
			{Rate: "0.01"},
		},
		Currency: "USD",
	}
	vars := map[string]interface{}{"amount": decimal.NewFromInt(3000)}
	res, err := op.execute(vars)
	if err != nil {
		t.Fatal(err)
	}
	if !res.FeeItems[0].Amount.Equal(decimal.NewFromInt(70)) {
		t.Errorf("got %s, want 70", res.FeeItems[0].Amount)
	}
}

func TestTieredFee_Flat(t *testing.T) {
	// Tiers: 0-1000 @ 3%, 1000-5000 @ 2%, >5000 @ 1%
	// amount=3000: falls in 1000-5000 band → 3000*0.02 = 60
	op := TieredFee{
		Basis: "amount",
		Mode:  "flat",
		Tiers: []Tier{
			{UpTo: strPtr("1000"), Rate: "0.03"},
			{UpTo: strPtr("5000"), Rate: "0.02"},
			{Rate: "0.01"},
		},
		Currency: "USD",
	}
	vars := map[string]interface{}{"amount": decimal.NewFromInt(3000)}
	res, err := op.execute(vars)
	if err != nil {
		t.Fatal(err)
	}
	if !res.FeeItems[0].Amount.Equal(decimal.NewFromInt(60)) {
		t.Errorf("got %s, want 60", res.FeeItems[0].Amount)
	}
}

func TestTieredFee_ExactBoundary(t *testing.T) {
	// amount exactly at tier boundary: 1000 → should use first tier (0-1000 inclusive)
	op := TieredFee{
		Basis: "amount",
		Mode:  "flat",
		Tiers: []Tier{
			{UpTo: strPtr("1000"), Rate: "0.03"},
			{Rate: "0.02"},
		},
		Currency: "USD",
	}
	vars := map[string]interface{}{"amount": decimal.NewFromInt(1000)}
	res, err := op.execute(vars)
	if err != nil {
		t.Fatal(err)
	}
	// 1000 <= 1000 → first tier → 1000 * 0.03 = 30
	if !res.FeeItems[0].Amount.Equal(decimal.NewFromInt(30)) {
		t.Errorf("got %s, want 30", res.FeeItems[0].Amount)
	}
}

func strPtr(s string) *string { return &s }

func TestDeriveVar(t *testing.T) {
	op := DeriveVar{
		Outputs: map[string]string{
			"base": "gross / (1 + rate)",
		},
	}
	vars := map[string]interface{}{
		"gross": decimal.NewFromFloat(103),
		"rate":  decimal.NewFromFloat(0.03),
	}
	res, err := op.execute(vars)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.FeeItems) != 0 {
		t.Errorf("DeriveVar should produce no fee items")
	}
	base, ok := res.DerivedVars["base"]
	if !ok {
		t.Fatal("expected derived var 'base'")
	}
	d, err := toDecimal(base)
	if err != nil {
		t.Fatal(err)
	}
	expected := decimal.NewFromFloat(103).Div(decimal.NewFromFloat(1.03))
	if !d.Equal(expected) {
		t.Errorf("got %s, want %s", d, expected)
	}
}

func TestConditional_FirstMatch(t *testing.T) {
	op := Conditional{
		Cases: []ConditionalCase{
			{
				Condition: `user_type == "vip"`,
				Operation: FlatFee{Amount: "-10", Currency: "USD"},
			},
			{
				Condition: `user_type == "basic"`,
				Operation: FlatFee{Amount: "-5", Currency: "USD"},
			},
		},
	}
	vars := map[string]interface{}{"user_type": "vip"}
	res, err := op.execute(vars)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.FeeItems) != 1 {
		t.Fatalf("expected 1 fee item, got %d", len(res.FeeItems))
	}
	if !res.FeeItems[0].Amount.Equal(decimal.NewFromInt(-10)) {
		t.Errorf("got %s", res.FeeItems[0].Amount)
	}
}

func TestConditional_NoMatch(t *testing.T) {
	op := Conditional{
		Cases: []ConditionalCase{
			{Condition: `user_type == "vip"`, Operation: FlatFee{Amount: "-10", Currency: "USD"}},
		},
	}
	vars := map[string]interface{}{"user_type": "basic"}
	res, err := op.execute(vars)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.FeeItems) != 0 {
		t.Errorf("expected no fee items when no case matches")
	}
}
