# feego

A Go library for rule-based fee calculation. Rules are defined as typed structs or loaded from YAML/JSON, executed in a step-by-step session that supports incremental parameter injection, and produce a full audit trail.

## Features

- **Five operation types**: flat fee, percent fee, tiered fee, conditional, derive var
- **Auditable**: every rule execution (including skips) is recorded with a variable snapshot
- **Incremental**: inject parameters in batches; rules execute as their dependencies arrive
- **YAML/JSON config**: maintainable by non-technical users without code changes
- **Extensible**: register custom operation types and arithmetic functions

## Install

```bash
go get github.com/noru/feego
```

## Quick Start

```go
engine, err := feego.New(
    feego.Rule{
        Name:     "service_fee",
        Requires: []string{"amount"},
        Operation: feego.PercentFee{
            Basis:    "amount",
            Rate:     "0.02",
            Currency: "USD",
        },
    },
)

session := engine.NewSession(map[string]interface{}{
    "amount": decimal.NewFromInt(1000),
})

result, err := session.StepAll()
// result.Summary["USD"] == 20
// result.Audit[0].RuleName == "service_fee"
```

## Operation Types

| Type | Produces | Description |
|------|----------|-------------|
| `FlatFee` | fee item | Fixed amount: constant, `$var`, or arithmetic expression |
| `PercentFee` | fee item | `basis * rate` |
| `TieredFee` | fee item | Stepped schedule; `marginal` or `flat` mode |
| `Conditional` | fee item | First matching case wins; no match = no output |
| `DeriveVar` | variables | Computes new session variables for downstream rules |

### FlatFee

```go
feego.FlatFee{Amount: "50", Currency: "USD"}        // constant
feego.FlatFee{Amount: "$surcharge", Currency: "USD"} // variable reference
feego.FlatFee{Amount: "gross - base", Currency: "USD"} // arithmetic expression
```

### PercentFee

```go
feego.PercentFee{Basis: "amount", Rate: "0.03", Currency: "USD"}
feego.PercentFee{Basis: "amount", Rate: "$rate", Currency: "USD"} // variable rate
```

### TieredFee

```go
up := func(s string) *string { return &s }

feego.TieredFee{
    Basis: "amount",
    Mode:  "marginal", // or "flat"
    Tiers: []feego.Tier{
        {UpTo: up("1000"), Rate: "0.03"}, // 0–1000 @ 3%
        {UpTo: up("5000"), Rate: "0.02"}, // 1000–5000 @ 2%
        {Rate: "0.01"},                   // >5000 @ 1% (catch-all)
    },
    Currency: "USD",
}
```

- `marginal`: each band's rate applies only to the amount within that band
- `flat`: the rate of the matching band applies to the full amount

### Conditional

```go
feego.Conditional{
    Cases: []feego.ConditionalCase{
        {Condition: `user_type == "vip"`,     Operation: feego.FlatFee{Amount: "-20", Currency: "USD"}},
        {Condition: `user_type == "premium"`, Operation: feego.FlatFee{Amount: "-10", Currency: "USD"}},
    },
}
```

### DeriveVar

Computes new variables and injects them into the session immediately, unblocking downstream rules in the same pass.

```go
feego.DeriveVar{
    Outputs: map[string]string{
        "base": "gross / (1 + rate)", // arithmetic expression
    },
}
```

**Fee-included (gross-up) pattern:**

```go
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
// gross=103, rate=0.03 → base=100, fee=3
```

## YAML Config

Rules can be loaded from YAML (or JSON) at runtime — no recompile needed.

```yaml
- name: platform_fee
  description: 1.5% platform fee
  requires: [amount]
  operation:
    type: percent_fee
    basis: amount
    rate: "0.015"
    currency: USD

- name: vip_discount
  requires: [amount, user_type]
  condition: 'user_type == "vip"'
  operation:
    type: flat_fee
    amount: "-20"
    currency: USD

- name: tiered_processing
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
```

```go
rules, err := feego.ParseRules(yamlBytes)
engine, err := feego.New(rules...)
```

## Session Model

The `Engine` is stateless; all mutable state lives in `Session`.

```go
// Create session with initial variables
session := engine.NewSession(map[string]interface{}{
    "amount": decimal.NewFromInt(1000),
})

// Inject more variables later (e.g., arrived asynchronously)
session.SetVars(map[string]interface{}{
    "user_type": "vip",
})

// Execute one pass (runs all currently-satisfiable rules)
stepResult, err := session.Step()

// Or run until no more progress
result, err := session.StepAll()

// Snapshot at any point
result = session.Result()
result.FeeItems   // all fees produced so far
result.Summary    // totals by currency
result.Audit      // full execution history
result.Pending    // rules still waiting for variables
```

### Incremental execution

```go
session := engine.NewSession(nil) // start with no variables

session.SetVars(map[string]interface{}{"network_fee": decimal.NewFromFloat(2.5)})
session.Step() // runs rules whose deps are now satisfied

session.SetVars(map[string]interface{}{"amount": decimal.NewFromInt(1000), "rate": decimal.NewFromFloat(0.015)})
session.Step() // runs remaining rules
```

## Audit Trail

Every rule execution appends an `AuditEntry`:

```go
type AuditEntry struct {
    StepIndex  int
    RuleName   string
    InputSnap  map[string]interface{} // variable snapshot at execution time
    Operation  Operation
    Output     AuditOutput            // FeeItems and DerivedVars produced
    Skipped    bool                   // true if condition evaluated false
    SkipReason string
}
```

## Expression Language

**Boolean conditions** (Rule.Condition, Conditional cases):

```
amount > 1000 && user_type == "vip"
amount >= 500 || user_type == "premium"
```

**Arithmetic expressions** (DeriveVar outputs, FlatFee.Amount, PercentFee.Rate):

```
gross / (1 + rate)
gross - base
amount * 0.02
```

Supported: `+`, `-`, `*`, `/`, parentheses, variable names, numeric literals.

## Extensibility

Register custom arithmetic functions:

```go
feego.RegisterFunc("round2", func(args ...decimal.Decimal) decimal.Decimal {
    return args[0].Round(2)
})
// then use in expressions: "round2(amount * rate)"
```

Register custom operation types (for YAML loading):

```go
feego.RegisterOperation("fx_fee", func(params map[string]interface{}) (feego.Operation, error) {
    // parse params, return your Operation implementation
})
```

## Precision

All monetary arithmetic uses [`shopspring/decimal`](https://github.com/shopspring/decimal). Float64 inputs are converted to `decimal.Decimal` at the session boundary.

## Run the demo

```bash
go run demo/main.go
```
