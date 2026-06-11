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
