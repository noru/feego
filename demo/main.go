package main

import (
	"fmt"

	"github.com/noru/feego"
	"github.com/shopspring/decimal"
)

func main() {
	fmt.Println("=== feego demo ===")
	fmt.Println()

	demoCodeDefined()
	demoYAMLLoaded()
	demoFeeIncluded()
	demoAsyncParams()
	demoAuditTrail()
}

// demoCodeDefined shows rules defined in Go code.
func demoCodeDefined() {
	fmt.Println("--- 1. Code-defined rules ---")

	up := func(s string) *string { return &s }

	engine, _ := feego.New(
		feego.Rule{
			Name:     "vip_discount",
			Requires: []string{"amount", "user_type"},
			Condition: `user_type == "vip"`,
			Operation: feego.FlatFee{Amount: "-20", Currency: "USD"},
		},
		feego.Rule{
			Name:     "processing_fee",
			Requires: []string{"amount"},
			Operation: feego.TieredFee{
				Basis: "amount",
				Mode:  "marginal",
				Tiers: []feego.Tier{
					{UpTo: up("1000"), Rate: "0.03"},
					{UpTo: up("5000"), Rate: "0.02"},
					{Rate: "0.01"},
				},
				Currency: "USD",
			},
		},
	)

	for _, tc := range []struct {
		label    string
		amount   int64
		userType string
	}{
		{"VIP, $2000", 2000, "vip"},
		{"Basic, $500", 500, "basic"},
		{"Basic, $6000", 6000, "basic"},
	} {
		session := engine.NewSession(map[string]interface{}{
			"amount":    decimal.NewFromInt(tc.amount),
			"user_type": tc.userType,
		})
		result, _ := session.StepAll()
		fmt.Printf("  %-20s  USD total: %s\n", tc.label, result.Summary["USD"])
	}
	fmt.Println()
}

// demoYAMLLoaded shows rules loaded from YAML bytes.
func demoYAMLLoaded() {
	fmt.Println("--- 2. YAML-loaded rules ---")

	yaml := []byte(`
- name: platform_fee
  requires: [amount]
  operation:
    type: percent_fee
    basis: amount
    rate: "0.015"
    currency: USD

- name: vat
  requires: [amount]
  operation:
    type: percent_fee
    basis: amount
    rate: "0.10"
    currency: EUR
`)

	rules, _ := feego.ParseRules(yaml)
	engine, _ := feego.New(rules...)

	session := engine.NewSession(map[string]interface{}{
		"amount": decimal.NewFromInt(1000),
	})
	result, _ := session.StepAll()
	fmt.Printf("  platform_fee (USD): %s\n", result.Summary["USD"])
	fmt.Printf("  vat (EUR):          %s\n", result.Summary["EUR"])
	fmt.Println()
}

// demoFeeIncluded shows fee-included (gross-up) calculation via DeriveVar.
func demoFeeIncluded() {
	fmt.Println("--- 3. Fee-included (gross-up) ---")
	fmt.Println("  gross=103, rate=3% => base=100, fee=3")

	engine, _ := feego.New(
		feego.Rule{
			Name:     "decompose",
			Requires: []string{"gross", "rate"},
			Operation: feego.DeriveVar{Outputs: map[string]string{
				"base": "gross / (1 + rate)",
			}},
		},
		feego.Rule{
			Name:      "included_fee",
			Requires:  []string{"gross", "base"},
			Operation: feego.FlatFee{Amount: "gross - base", Currency: "USD"},
		},
	)

	session := engine.NewSession(map[string]interface{}{
		"gross": decimal.NewFromFloat(103),
		"rate":  decimal.NewFromFloat(0.03),
	})
	result, _ := session.StepAll()
	fmt.Printf("  fee: %s USD\n", result.Summary["USD"])
	fmt.Println()
}

// demoAsyncParams shows incremental variable injection between steps.
func demoAsyncParams() {
	fmt.Println("--- 4. Async parameter injection ---")

	engine, _ := feego.New(
		feego.Rule{
			Name:      "network_fee",
			Requires:  []string{"network_fee_usd"},
			Operation: feego.FlatFee{Amount: "$network_fee_usd", Currency: "USD"},
		},
		feego.Rule{
			Name:      "service_fee",
			Requires:  []string{"amount", "service_rate"},
			Operation: feego.PercentFee{Basis: "amount", Rate: "$service_rate", Currency: "USD"},
		},
	)

	session := engine.NewSession(nil)

	// First batch of params arrives
	session.SetVars(map[string]interface{}{
		"network_fee_usd": decimal.NewFromFloat(2.5),
	})
	step1, _ := session.Step()
	fmt.Printf("  step 1 executed: %v\n", step1.ExecutedRules)

	// Second batch arrives
	session.SetVars(map[string]interface{}{
		"amount":       decimal.NewFromFloat(1000),
		"service_rate": decimal.NewFromFloat(0.015),
	})
	step2, _ := session.Step()
	fmt.Printf("  step 2 executed: %v\n", step2.ExecutedRules)

	result := session.Result()
	fmt.Printf("  total USD: %s  pending: %v\n", result.Summary["USD"], result.Pending)
	fmt.Println()
}

// demoAuditTrail shows the full audit chain after execution.
func demoAuditTrail() {
	fmt.Println("--- 5. Audit trail ---")

	engine, _ := feego.New(
		feego.Rule{
			Name:      "base_fee",
			Requires:  []string{"amount"},
			Operation: feego.FlatFee{Amount: "10", Currency: "USD"},
		},
		feego.Rule{
			Name:      "high_value_surcharge",
			Requires:  []string{"amount"},
			Condition: "amount > 500",
			Operation: feego.FlatFee{Amount: "5", Currency: "USD"},
		},
	)

	session := engine.NewSession(map[string]interface{}{
		"amount": decimal.NewFromInt(200),
	})
	result, _ := session.StepAll()

	for _, entry := range result.Audit {
		if entry.Skipped {
			fmt.Printf("  [SKIP]  %s — %s\n", entry.RuleName, entry.SkipReason)
		} else {
			total := decimal.Zero
			for _, item := range entry.Output.FeeItems {
				total = total.Add(item.Amount)
				fmt.Printf("  [RUN]   %s — %s %s\n", entry.RuleName, item.Amount, item.Currency)
			}
			if len(entry.Output.DerivedVars) > 0 {
				fmt.Printf("  [RUN]   %s — derived: %v\n", entry.RuleName, entry.Output.DerivedVars)
			}
		}
	}
	fmt.Printf("  summary: USD=%s\n", result.Summary["USD"])
}
