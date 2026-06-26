package main

import (
	"fmt"

	"github.com/noru/feego"
	"github.com/shopspring/decimal"
)

func main() {
	fmt.Println("=== feego demo ===")
	fmt.Println()

	demo1Basic()
	demo2NegativeFees()
	demo3DeriveVar()
	demo4MultiCurrency()
	demo5StepByStep()
	demo6ExpressionAmount()
	demo7DecimalPrecision()
	demo8DeriveAndEmit()
	demo9AuditTrace()
	demo10OnRamp()
	demo11FeeIncluded()
}

// demo1Basic: basic percent fee — amount * rate
func demo1Basic() {
	fmt.Println("--- Demo 1: Basic fee calculation ---")
	engine, _ := feego.New(feego.Rule{
		Name:     "service_fee",
		Requires: []string{"amount", "rate"},
		Operation: feego.PercentFee{Basis: "amount", Rate: "$rate", Currency: "USD"},
	})
	result, _ := engine.NewSession(map[string]interface{}{
		"amount": decimal.NewFromFloat(1000),
		"rate":   decimal.NewFromFloat(0.02),
	}).StepAll()
	fmt.Printf("  amount=1000, rate=2%% → fee: %s USD\n\n", result.Summary["USD"])
}

// demo2NegativeFees: base fee + discount + extra charge
func demo2NegativeFees() {
	fmt.Println("--- Demo 2: Multiple rules with negative fees ---")
	engine, _ := feego.New(
		feego.Rule{Name: "base_fee",  Operation: feego.FlatFee{Amount: "100", Currency: "USD"}},
		feego.Rule{Name: "discount",  Operation: feego.FlatFee{Amount: "-20", Currency: "USD"}},
		feego.Rule{Name: "extra_fee", Operation: feego.FlatFee{Amount: "10", Currency: "USD"}},
	)
	result, _ := engine.NewSession(nil).StepAll()
	fmt.Printf("  base=100, discount=-20, extra=10 → total: %s USD\n\n", result.Summary["USD"])
}

// demo3DeriveVar: update a session variable (equivalent of context assignment)
func demo3DeriveVar() {
	fmt.Println("--- Demo 3: Derive variable (context update) ---")
	engine, _ := feego.New(
		feego.Rule{
			Name:     "double_value",
			Requires: []string{"value"},
			Operation: feego.DeriveVar{Outputs: map[string]string{
				"value": "value * 2",
			}},
		},
		feego.Rule{
			Name:     "emit_fee",
			Requires: []string{"value"},
			Operation: feego.FlatFee{Amount: "$value", Currency: "USD"},
		},
	)
	// double_value runs first (declared first), injects value=20 immediately;
	// emit_fee then sees value=20 in the same Step pass.
	result, _ := engine.NewSession(map[string]interface{}{
		"value": decimal.NewFromFloat(10),
	}).StepAll()
	fmt.Printf("  value=10, doubled → fee: %s USD\n\n", result.Summary["USD"])
}

// demo4MultiCurrency: fees in multiple currencies in one engine
func demo4MultiCurrency() {
	fmt.Println("--- Demo 4: Multiple currencies ---")
	engine, _ := feego.New(
		feego.Rule{Name: "flat_usd",    Operation: feego.FlatFee{Amount: "100", Currency: "USD"}},
		feego.Rule{Name: "flat_eur",    Operation: feego.FlatFee{Amount: "200", Currency: "EUR"}},
		feego.Rule{Name: "percent_usd", Requires: []string{"amount"},
			Operation: feego.PercentFee{Basis: "amount", Rate: "0.01", Currency: "USD"}},
	)
	result, _ := engine.NewSession(map[string]interface{}{
		"amount": decimal.NewFromFloat(5000),
	}).StepAll()
	fmt.Printf("  fee items: %d\n", len(result.FeeItems))
	for currency, total := range result.Summary {
		fmt.Printf("  %s: %s\n", currency, total)
	}
	fmt.Println()
}

// demo5StepByStep: execute incrementally as parameters arrive asynchronously
func demo5StepByStep() {
	fmt.Println("--- Demo 5: Step-by-step execution ---")
	engine, _ := feego.New(
		feego.Rule{Name: "fee_a", Operation: feego.FlatFee{Amount: "10", Currency: "USD"}},
		feego.Rule{Name: "fee_b", Operation: feego.FlatFee{Amount: "10", Currency: "USD"}},
		feego.Rule{Name: "fee_c", Operation: feego.FlatFee{Amount: "10", Currency: "USD"}},
		feego.Rule{Name: "fee_d", Requires: []string{"late_param"},
			Operation: feego.FlatFee{Amount: "$late_param", Currency: "USD"}},
		feego.Rule{Name: "fee_e", Requires: []string{"late_param"},
			Operation: feego.FlatFee{Amount: "10", Currency: "USD"}},
	)
	session := engine.NewSession(nil)

	step1, _ := session.Step()
	fmt.Printf("  step 1 executed: %v → USD=%s\n", step1.ExecutedRules, session.Result().Summary["USD"])

	session.SetVars(map[string]interface{}{"late_param": decimal.NewFromFloat(15)})
	step2, _ := session.Step()
	fmt.Printf("  step 2 executed: %v → USD=%s\n\n", step2.ExecutedRules, session.Result().Summary["USD"])
}

// demo6ExpressionAmount: arithmetic expressions in fee amount fields
func demo6ExpressionAmount() {
	fmt.Println("--- Demo 6: Arithmetic expressions in fee amounts ---")
	engine, _ := feego.New(
		feego.Rule{
			Name:     "usd_fee",
			Requires: []string{"amount"},
			Operation: feego.FlatFee{Amount: "amount * 0.01", Currency: "USD"},
		},
		feego.Rule{
			Name:     "eur_fee",
			Requires: []string{"amount"},
			Operation: feego.FlatFee{Amount: "amount * 0.02", Currency: "EUR"},
		},
	)
	result, _ := engine.NewSession(map[string]interface{}{
		"amount": decimal.NewFromFloat(1000),
	}).StepAll()
	fmt.Printf("  amount=1000\n")
	fmt.Printf("  USD (1%%): %s\n", result.Summary["USD"])
	fmt.Printf("  EUR (2%%): %s\n\n", result.Summary["EUR"])
}

// demo7DecimalPrecision: decimal vs float64 precision on 100.1 * 0.015
func demo7DecimalPrecision() {
	fmt.Println("--- Demo 7: Decimal precision ---")
	engine, _ := feego.New(feego.Rule{
		Name:     "fee",
		Requires: []string{"amount", "rate"},
		Operation: feego.PercentFee{Basis: "amount", Rate: "$rate", Currency: "USD"},
	})
	result, _ := engine.NewSession(map[string]interface{}{
		"amount": decimal.NewFromFloat(100.1),
		"rate":   decimal.NewFromFloat(0.015),
	}).StepAll()

	decimalResult := result.Summary["USD"]
	floatResult := 100.1 * 0.015

	fmt.Printf("  amount=100.1, rate=1.5%%\n")
	fmt.Printf("  decimal: %s USD\n", decimalResult)
	fmt.Printf("  float64: %.15f USD\n", floatResult)
	fmt.Printf("  diff:    %s\n\n", decimal.NewFromFloat(floatResult).Sub(decimalResult).Abs())
}

// demo8DeriveAndEmit: derive a variable then immediately use it in fee calculation
func demo8DeriveAndEmit() {
	fmt.Println("--- Demo 8: Derive variable then calculate fee ---")
	engine, _ := feego.New(
		feego.Rule{
			Name:     "double_amount",
			Requires: []string{"amount"},
			Operation: feego.DeriveVar{Outputs: map[string]string{
				"amount": "amount * 2",
			}},
		},
		feego.Rule{
			Name:     "service_fee",
			Requires: []string{"amount", "rate"},
			Operation: feego.PercentFee{Basis: "amount", Rate: "$rate", Currency: "USD"},
		},
	)
	// double_amount runs first, updates amount to 2000;
	// service_fee sees the updated value: 2000 * 0.02 = 40
	result, _ := engine.NewSession(map[string]interface{}{
		"amount": decimal.NewFromFloat(1000),
		"rate":   decimal.NewFromFloat(0.02),
	}).StepAll()
	fmt.Printf("  original amount=1000, rate=2%% → fee on doubled amount: %s USD\n\n", result.Summary["USD"])
}

// demo9AuditTrace: full execution trace including skipped rules
func demo9AuditTrace() {
	fmt.Println("--- Demo 9: Execution trace ---")
	engine, _ := feego.New(
		feego.Rule{
			Name:     "base_fee",
			Requires: []string{"amount", "rate"},
			Operation: feego.PercentFee{Basis: "amount", Rate: "$rate", Currency: "USD"},
		},
		feego.Rule{
			Name:     "bump_amount",
			Requires: []string{"amount"},
			Operation: feego.DeriveVar{Outputs: map[string]string{
				"amount": "amount * 1.1",
			}},
		},
		feego.Rule{
			Name:     "surcharge",
			Requires: []string{"amount", "rate"},
			Operation: feego.PercentFee{Basis: "amount", Rate: "$rate", Currency: "USD"},
		},
		feego.Rule{
			Name:      "discount",
			Requires:  []string{"amount"},
			Operation: feego.FlatFee{Amount: "-10", Currency: "USD"},
		},
		feego.Rule{
			Name:      "high_value_bonus",
			Requires:  []string{"amount"},
			Condition: "amount > 2000",
			Operation: feego.FlatFee{Amount: "-50", Currency: "USD"},
		},
	)
	result, _ := engine.NewSession(map[string]interface{}{
		"amount": decimal.NewFromFloat(1000),
		"rate":   decimal.NewFromFloat(0.02),
	}).StepAll()

	for _, entry := range result.Audit {
		switch {
		case entry.Skipped:
			fmt.Printf("  [SKIP] %-20s %s\n", entry.RuleName, entry.SkipReason)
		case len(entry.Output.FeeItems) > 0:
			for _, item := range entry.Output.FeeItems {
				fmt.Printf("  [FEE]  %-20s %s %s\n", entry.RuleName, item.Amount, item.Currency)
			}
		default:
			for k, v := range entry.Output.DerivedVars {
				fmt.Printf("  [VAR]  %-20s %s = %v\n", entry.RuleName, k, v)
			}
		}
	}
	fmt.Printf("  total USD: %s\n\n", result.Summary["USD"])
}

// onrampEngine builds an OnRamp fee calculation engine:
// converts USDT network fee to KES, applies three-party fees (fiat/wello/merchant),
// deducts coupon, and emits USD equivalent.
func onrampEngine() *feego.Engine {
	engine, _ := feego.New(
		// 1. Convert network fee USDT → KES
		feego.Rule{
			Name:     "calc_network_fee_kes",
			Requires: []string{"network_fee_usdt", "crypto2usd_rate", "kes2usd_rate"},
			Operation: feego.DeriveVar{Outputs: map[string]string{
				"network_fee_kes": "network_fee_usdt * crypto2usd_rate / kes2usd_rate",
			}},
		},
		feego.Rule{
			Name:      "emit_network_fee",
			Requires:  []string{"network_fee_kes"},
			Operation: feego.FlatFee{Amount: "$network_fee_kes", Currency: "KES"},
		},
		// 2. Gross up base amount to include network fee
		feego.Rule{
			Name:     "adjust_amount",
			Requires: []string{"amount", "network_fee_kes"},
			Operation: feego.DeriveVar{Outputs: map[string]string{
				"gross_amount": "amount + network_fee_kes",
			}},
		},
		// 3. Per-party fees: rate * gross + fixed
		feego.Rule{
			Name:     "calc_fiat_fee",
			Requires: []string{"gross_amount", "fiat_fee_rate", "fiat_fee_fixed"},
			Operation: feego.DeriveVar{Outputs: map[string]string{
				"fiat_fee": "gross_amount * fiat_fee_rate + fiat_fee_fixed",
			}},
		},
		feego.Rule{
			Name:      "emit_fiat_fee",
			Requires:  []string{"fiat_fee"},
			Operation: feego.FlatFee{Amount: "$fiat_fee", Currency: "KES"},
		},
		feego.Rule{
			Name:     "calc_wello_fee",
			Requires: []string{"gross_amount", "wello_fee_rate", "wello_fee_fixed"},
			Operation: feego.DeriveVar{Outputs: map[string]string{
				"wello_fee": "gross_amount * wello_fee_rate + wello_fee_fixed",
			}},
		},
		feego.Rule{
			Name:      "emit_wello_fee",
			Requires:  []string{"wello_fee"},
			Operation: feego.FlatFee{Amount: "$wello_fee", Currency: "KES"},
		},
		feego.Rule{
			Name:     "calc_merchant_fee",
			Requires: []string{"gross_amount", "merchant_fee_rate", "merchant_fee_fixed"},
			Operation: feego.DeriveVar{Outputs: map[string]string{
				"merchant_fee": "gross_amount * merchant_fee_rate + merchant_fee_fixed",
			}},
		},
		feego.Rule{
			Name:      "emit_merchant_fee",
			Requires:  []string{"merchant_fee"},
			Operation: feego.FlatFee{Amount: "$merchant_fee", Currency: "KES"},
		},
		// 4. Coupon deduction (only when coupon > 0)
		feego.Rule{
			Name:      "coupon_deduction",
			Requires:  []string{"coupon"},
			Condition: "coupon > 0",
			Operation: feego.FlatFee{Amount: "0 - coupon", Currency: "KES"},
		},
		// 5. Net total and USD equivalent
		feego.Rule{
			Name:     "calc_total_kes",
			Requires: []string{"network_fee_kes", "fiat_fee", "wello_fee", "merchant_fee", "coupon"},
			Operation: feego.DeriveVar{Outputs: map[string]string{
				"total_fee_kes": "network_fee_kes + fiat_fee + wello_fee + merchant_fee - coupon",
			}},
		},
		feego.Rule{
			Name:     "calc_fee_usd",
			Requires: []string{"total_fee_kes", "kes2usd_rate"},
			Operation: feego.DeriveVar{Outputs: map[string]string{
				"fee_in_usd": "total_fee_kes * kes2usd_rate",
			}},
		},
		feego.Rule{
			Name:      "emit_fee_usd",
			Requires:  []string{"fee_in_usd"},
			Operation: feego.FlatFee{Amount: "$fee_in_usd", Currency: "USD"},
		},
	)
	return engine
}

func onrampVars(amount decimal.Decimal) map[string]interface{} {
	v := onrampBaseVars()
	v["amount"] = amount
	return v
}

// onrampBaseVars returns the non-basis variables for SolveInclusive (no "amount").
func onrampBaseVars() map[string]interface{} {
	return map[string]interface{}{
		"network_fee_usdt":   decimal.NewFromFloat(0.27),
		"kes2usd_rate":       decimal.NewFromFloat(0.01),
		"crypto2usd_rate":    decimal.NewFromFloat(0.99231),
		"fiat_fee_rate":      decimal.NewFromFloat(0.01),
		"fiat_fee_fixed":     decimal.NewFromFloat(100),
		"wello_fee_rate":     decimal.NewFromFloat(0.01),
		"wello_fee_fixed":    decimal.NewFromFloat(200),
		"merchant_fee_rate":  decimal.NewFromFloat(0.01),
		"merchant_fee_fixed": decimal.NewFromFloat(300),
		"coupon":             decimal.NewFromFloat(200),
	}
}

// demo10OnRamp: real-world KES → USDT onramp with network fee, three-party fees, and coupon
func demo10OnRamp() {
	fmt.Println("--- Demo 10: OnRamp (KES → USDT multi-party fees) ---")

	engine := onrampEngine()
	result, _ := engine.NewSession(onrampVars(decimal.NewFromFloat(5828))).StepAll()

	fmt.Printf("  input: 5828 KES\n")
	fmt.Println("  fee items:")
	for _, item := range result.FeeItems {
		fmt.Printf("    %-30s %s %s\n", item.RuleName, item.Amount.StringFixed(4), item.Currency)
	}
	fmt.Println("  summary:")
	for currency, total := range result.Summary {
		fmt.Printf("    total %s: %s\n", currency, total.StringFixed(4))
	}
	fmt.Println()
}

// demo11FeeIncluded: fee-included gross-up via Engine.SolveInclusive.
//
// The two scenarios start from opposite directions:
//
//	Exclusive — "I have 10 000 KES net; what does the payer send?"
//	Inclusive — "The payer will send exactly 10 000 KES; what is my net?"
func demo11FeeIncluded() {
	fmt.Println("--- Demo 11: Fee included (engine-level gross-up) ---")

	engine := onrampEngine()

	// Exclusive: net base = 10 000 KES → compute payer's gross total
	netBase := decimal.NewFromFloat(10000)
	exclusiveResult, _ := engine.NewSession(onrampVars(netBase)).StepAll()
	exclusiveFees := exclusiveResult.Summary["KES"]
	exclusiveTotal := netBase.Add(exclusiveFees)
	fmt.Printf("  exclusive: net=%s KES, fees=%s KES → payer sends %s KES\n",
		netBase.StringFixed(2), exclusiveFees.StringFixed(2), exclusiveTotal.StringFixed(2))

	// Inclusive: payer budget = 10 000 KES gross → engine solves for net base
	payerBudget := decimal.NewFromFloat(10000)
	sr, err := engine.SolveInclusive(onrampBaseVars(), "amount", payerBudget, "KES")
	if err != nil {
		fmt.Printf("  error: %v\n", err)
		return
	}
	inclusiveTotal := sr.BasisValue.Add(sr.Summary["KES"])
	fmt.Printf("  inclusive: payer sends %s KES, net=%s KES, fees=%s KES → total=%s KES (converged in %d iterations)\n",
		payerBudget.StringFixed(2),
		sr.BasisValue.StringFixed(2),
		sr.Summary["KES"].StringFixed(2),
		inclusiveTotal.StringFixed(2),
		sr.Iterations)
	fmt.Println()
}
