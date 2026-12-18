---
name: implement-validator
description: Add or modify Terraform Plugin Framework validators in this provider using the enforced canonical unknown-safe shapes and regression-test conventions.
---

# Implement Validator

Use this skill whenever adding or changing validation of Terraform configuration values.

## Choose the Validator Kind

- Use an attribute validator (`validator.String`, `validator.List`, and related interfaces) when validity depends only on that attribute and its nested values.
- Use a resource, data-source, or provider `ConfigValidator` when validity depends on multiple attributes.
- Put entity-specific validators in `<entity>_validator.go` (or `<entity>_<topic>_validator.go` when split by topic; never plural `*_validators.go`). Shared validators follow the same suffix, as in `cost_anomaly_validator.go`. `TestValidatorFileNaming` checks the filename of each validator implementation. The entity’s own `ValidateConfig` stays alongside its other lifecycle methods.
- Add compile-time interface checks for configuration validators.
- Use a state-aware `ModifyPlan` check when the rule applies to the stored object merged with the request (see [Rules on the Merged Result Need State](#rules-on-the-merged-result-need-state)); a config validator cannot see state.
- Use a `ModifyPlan` check on the planned values when the rule depends on a value that the configuration does not show: one that `lifecycle.ignore_changes` keeps, or a stored value that an omitted attribute inherits. A `ConfigValidator` sees the raw configuration and judges the wrong value (see [Guards that read an omitted Optional+Computed attribute](../implement-resource/SKILL.md#guards-that-read-an-omitted-optionalcomputed-attribute-in-modifyplan)). The trade-off is that `terraform validate` no longer reports the rule. If you keep the rule in `ValidateConfig` anyway, document the limitation in the attribute's description.

## When Not to Write a Validator

A validator belongs where the rule is a **static property of the configuration**: enum membership, a range, or two fields that must agree.

- **Do not mirror a rule the API computes** from the date, the clock, or several interacting fields (which time ranges contain a complete interval, for example). Such a validator has to follow every API change, and every miss either blocks a request the API accepts or lets through one it rejects. Let the API reject the request; its error reaches the user at apply.
- **To find out whether a rule is static, read the API's source.** A probe of a clock-dependent rule on one day misleads: a rule that fails only on the 1st and 2nd of the month passes every other day.
- **A value the API saves but fails to run:** probe the write (create and update) and the run separately. If the API saves the value, Read can write it to state, so a resource validator may at most warn (see [Tests](#tests)). A data source that always runs the value may reject it with an error.

## Canonical Unknown-Safe Shapes

Validity that depends on an unknown value must be deferred. Keep state predicates direct; never store `IsUnknown()` or `IsNull()` in raw Boolean aliases.

Scalar or whole collection:

```go
if value.IsNull() || value.IsUnknown() {
    return
}
```

Multiple values:

```go
if left.IsUnknown() || right.IsUnknown() {
    return
}
```

Definite presence requires both predicates, in this order:

```go
if !value.IsUnknown() && !value.IsNull() {
    // value is definitely present
}
```

Partially unknown collections must scan every element. Record uncertainty and continue:

```go
unknownCount := 0
for _, element := range elements {
    if element.IsUnknown() {
        unknownCount++
        continue
    }
    // validate known element
}

if knownCount == 0 && unknownCount == 0 {
    // definite minimum-count failure
}
if knownCount > maximum {
    // definite upper-bound failures remain valid despite unknown elements
}
```

A Boolean `hasUnknown` flag may replace the counter. The uncertainty update and `continue` must be the only statements in the unknown-element guard.

## Ordering and Helpers

- Emit errors that are provably independent of an unknown value before its deferral guard.
- Do not mix business conditions with an unknown guard. Guard first, then evaluate known business values.
- Do not put Terraform state predicates in switches or closures. Business-only switches are allowed after the relevant values are known.
- Any helper that receives Terraform values and emits diagnostics must establish its own null/unknown guards. Never rely on a caller's facts.
- If one large validator checks independent attributes, extract self-guarding diagnostic helpers so one unknown attribute does not suppress unrelated definite errors.
- Each independent helper checks the diagnostics of its own `GetAttribute` call, never `resp.Diagnostics.HasError()`:

  ```go
  var amount types.Float64
  diags := req.Config.GetAttribute(ctx, path.Root("amount"), &amount)
  resp.Diagnostics.Append(diags...)
  if diags.HasError() {
      return
  }
  ```

  `resp.Diagnostics.HasError()` is right at an entry point (a CRUD method) but wrong in a helper that runs after others: the first reported error makes every later helper return, so only one of several independent errors is shown. Reference: `validateBudgetSeasonalAmount` and its siblings in `budget_validator.go`.
- Track "seen yet" with a separate `bool` when the zero value is a legal value. `first := ""` as "no id seen yet" skips an empty id listed first but reports it listed second. See `first`/`haveFirst` in `validateAttributionTierRefsSameID` (`report_validator.go`).

`validatorshape` enforces these control-flow forms. `validatordefer` consumes the verified form and detects unsafe presence and collection-count diagnostics.

## Rules on the Merged Result Need State

Some API rules apply to the current object merged with the PATCH request, for example "removing `seasonalAmounts` requires `amount` or `use_prev_spend` in the same request". Whether the rule is broken depends on what is stored, so a config validator cannot decide it. Put a state-aware check in `ModifyPlan` (`validateBudgetSeasonalRemoval`, `budget_validator.go`).

- List the transitions before writing it: X→Y, Y→X, removal alone, removal together with another change, and the no-op. Test each one (unit tests with framework-shaped plan, state and config, plus an acceptance case for the rejected ones).
- Read the configuration, not the plan, to tell an omitted attribute from a configured one (see [Guards that read an omitted Optional+Computed attribute](../implement-resource/SKILL.md#guards-that-read-an-omitted-optionalcomputed-attribute-in-modifyplan)).
- Skip on create (no state) and defer on unknown values, as in the shapes above.

## Null Elements in Collections

`listvalidator.ValueStringsAre(...)` and `UniqueValues()` skip null elements, so `ids = [null]` passes plan. A request builder that converts the collection with `ElementsAs` into a non-pointer slice (`[]string`, `[]float64`) then fails at apply with "This is always an error in the provider".

- Every Required or Optional list or set of primitives needs `listvalidator.NoNullValues()` / `setvalidator.NoNullValues()`.
- Generated schemas get it from `rejectNullCollectionElements(s.Attributes)` (`rejectNullDataSourceCollectionElements` for data sources), called right before `resp.Schema = s`. It walks nested attributes too. Hand-written schemas add the validator directly.
- `TestResourceCollectionsRejectNullElements` and `TestDataSourceCollectionsRejectNullElements` fail for any registered resource or data source that skips this, so a new resource cannot forget it.
- A config validator that already rejects null elements (cost-anomaly `allocations.ids`) is an alternative, but the attribute validator is the default.

## Tests

- Store validator unit tests in `_internal_test.go` files.
- Construct generated nested values only with generated `NewXxxValue`, `NewXxxValueMust`, `NewXxxValueNull`, or `NewXxxValueUnknown` constructors.
- Cover the full null/unknown/known decision table, including unknown collection elements before and after known-invalid elements.
- Assert diagnostic count, error/warning severity, exact summary, and attribute path when present. Also preserve known-valid and known-invalid behavior.
- For each input that can be unknown, add a row that leaves it unknown for every rule that does not depend on it, and assert that the rule still fails. An unknown input defers only the rules that read it. A first version of a validator that returned early on any unknown passed its own table because the table expected the same thing.
- Include one row that triggers every independent error at once and assert all of them are reported. A helper that checks `resp.Diagnostics.HasError()` instead of its own diagnostics passes every single-error row and fails only this one.
- Test a legal zero value (e.g. an empty string) in both first and later positions; the result must not depend on order.
- When a data source derives its schema from a resource's (as `doit_report_query` does), pin its value lists with a test that checks them against the resource's, as `TestReportQueryAttributionValuesExtendReportResource` does.
- A validator must accept every value Read can write to state (empty lists, API-filled defaults): `-generate-config-out` copies state into configuration. #440's `attachments = []` on a commitment entry was rejected this way; the `GenerateConfig` import step in the resource's import test catches it. Run that step on a minimal configuration too: omitted lists read back as `[]` and only show up there (see [testing](../testing/SKILL.md#generated-import-configuration)).
- Add a plan-only acceptance regression when the bug requires Terraform evaluation to produce the unknown value.

## Verification

```bash
cd tools/linters && go test -count=1 ./validatorshape/... ./validatordefer/... -v
make test
make lint
make lint-tools
```

Run the relevant plan-only acceptance test with `make testacc-run TEST=<name>`. Do not run code generation unless the schema itself changed.
