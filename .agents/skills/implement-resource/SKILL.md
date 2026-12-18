---
name: implement-resource
description: How to add or modify a Terraform resource in this provider. Covers scaffolding, the plan-first overlay pattern, state consistency, CRUD implementation, and import support.
---

# Implement Resource

Step-by-step guide for adding a new resource or modifying an existing one. Before starting, also read the [implementation-conventions](../implementation-conventions/SKILL.md) skill for shared patterns. When adding or changing validation, also read [implement-validator](../implement-validator/SKILL.md).

## Step 1: Add to resources.yml

Add the resource to `OpenAPI/v2/resources.yml` for v2 endpoints or `OpenAPI/1_tfplugingen-openapi/resources.yml` for v1 endpoints.

## Step 2: Generate Code

Run `make generate-v2` for v2 endpoints or `make generate` for v1. The respective clients are generated in `models/v2/models_gen.go` and `models/models_gen.go` under `internal/provider/`. See [v2 endpoints](../implementation-conventions/SKILL.md#v2-endpoints) for client selection and concurrency handling.

This generates the schema and model types in `internal/provider/resource_<name>/`.

> **After regenerating**, any new attribute on a nested object makes the generated
> `NewXxxValue` / `NewConfigValue` constructors require an entry for it. Update every
> call site — **including internal test helpers** (`*_internal_test.go`) — or they
> fail with "a missing attribute value was detected" under `make test`. See the
> [testing](../testing/SKILL.md#unit-tests-run-these-too--ci-does) skill.

## Step 3: Scaffold the Resource

**Always use the scaffold command** — do NOT write the file from scratch:

```bash
go run github.com/doitintl/terraform-plugin-codegen-framework/cmd/tfplugingen-framework scaffold resource \
  --name <name> \
  --output-file <name>_resource.go \
  --package provider \
  --output-dir internal/provider
```

> **NOTE:** `--output-file` must be the **basename only** (e.g., `<name>_resource.go`), not a full path.

Required interface declarations (verify in scaffolded file):

```go
var _ resource.Resource = (*myResource)(nil)
var _ resource.ResourceWithConfigure = (*myResource)(nil)
var _ resource.ResourceWithImportState = (*myResource)(nil)
```

## Step 4: Implement CRUD Methods

All resources use the **plan-first overlay pattern** and the **standard helper functions** defined in [implementation-conventions](../implementation-conventions/SKILL.md#standard-helper-functions). See [Overlay Pattern Reference](references/overlay-pattern.md) for the overlay deep-dive.

### Helper functions (in `<name>.go`)

Every resource must implement these in `<name>.go`:

- `populateState` — wraps API GET + `mapXxxToModel`. Sets `state.Id = null` on 404.
- `mapXxxToModel` — maps an API response to the TF model. Pass any required client explicitly.
- `overlayXxxComputedFields` — two-phase overlay for Create/Update.
- `toXxxRequest` (or `toCreateRequest` / `toUpdateRequest`) — converts TF model to API request.

### CRUD flow

| Method          | Flow                                                                                                  |
| --------------- | ----------------------------------------------------------------------------------------------------- |
| **Create**      | `plan.toXxxRequest(ctx)` → API call → `overlayXxxComputedFields()` → `resp.State.Set()`               |
| **Read**        | `r.populateState(ctx, &state)` → check `state.Id.IsNull()` → `RemoveResource()` or `resp.State.Set()` |
| **Update**      | Same as Create (get ID from state)                                                                    |
| **Delete**      | Treat 404 as success. For v2 operations with `If-Match`, use `deleteWithETagRetry` from `delete_etag.go` |
| **ImportState** | `ImportStatePassthroughID`                                                                            |

**Invariant:** Create/Update = overlay wrapper. Read/Import = full mapping via populateState. Never mix these.

**Send only the parts that change when the API checks permissions per part.** Some update endpoints authorize each part of the body separately: the subscriptions PATCH forbids report attachments in a recipient-only patch, so a request that repeats unchanged attachments can reject an edit the caller is allowed to make. Build the update request per part, from the difference between plan and state, and leave out parts that did not change. The `evaluate-api` skill records these per-part rules.

**Cite the source for framework behavior.** A claim about what the plugin framework or Terraform Core passes to a plan modifier, validator or `ModifyPlan` must come from the code (for example `github.com/hashicorp/terraform-plugin-framework/internal/fwserver/attribute_plan_modification.go` in the framework version in `go.mod`, read from the module cache) or from a plan check, not from memory. "Plan modifiers inside a set element see no prior state" was written from memory and was wrong.

> **Linters:** `overlaycheck`, `overlayinvariant` — enforce overlay pattern correctness.

## Step 5: Register the Resource

Add to `provider_registry.go` in the `Resources()` method.

Add the matching entry to `resourceLifecycleCases` in
`resource_lifecycle_contract_internal_test.go`. Use the resource name without
`doit_` and supply enough prior state to exercise both Read and Delete.
Document any exceptional API semantics in the entry. The
[Resource Lifecycle Contract Test](../testing/SKILL.md#resource-lifecycle-contract-test)
checks registration and covers the common success and failure statuses.
Keep specialized cases such as stale ETag retries in the resource's own unit tests.

## Step 6: Add Tests and Examples

- Keep unit tests for the mapper, validators and CRUD behavior in the corresponding `*_internal_test.go` files.
- Acceptance test file: `internal/provider/<name>_resource_test.go`; its import test needs the `GenerateConfig` step (see [testing](../testing/SKILL.md#generated-import-configuration))
- Example: `examples/resources/doit_<name>/resource.tf`
- Follow the [test naming and file conventions](../testing/SKILL.md#testacc-naming--single-entity-file-convention) and reuse [shared helpers](../testing/SKILL.md#shared-test-helpers). Run `make test` and `make testacc-affected`.
- Document new variables in `.envrc.example`. Use `.envrc.local` for the main tenant. For [onboarding](../testing/SKILL.md#onboarding-acceptance-tests), use `.envrc.onboarding` and run the cloud-specific onboarding target.
- **Always `terraform apply` every example at least once** to verify the config is accepted (recipe: [Applying an example](../implement-datasource/SKILL.md#applying-an-example); destroy afterwards)

## Step 7: Generate Docs

```bash
make docs
```

---

## State Consistency Patterns

### Timestamp Preservation

Use the helpers in `time_helpers.go` when the API can return a configured timestamp with a different offset or fractional precision. They keep the prior string when it represents the same instant, including trailing fractional zeros. A missing API timestamp maps to null.

```go
state.Timestamp = preserveRFC3339Timestamp(state.Timestamp, resp.Timestamp.UTC())
state.Start = preserveRFC3339TimestampPointer(state.Start, resp.Start)
state.End = preserveRFC3339TimestampNullable(state.End, resp.End)
```

The fallback uses `time.RFC3339Nano` and keeps the supplied offset. The pointer and nullable helpers keep the API offset too. If an optional field needs a UTC fallback, convert a nullable value with `nullableToPointer` first. Return `types.StringNull()` for a nil pointer. Otherwise call `preserveRFC3339Timestamp(prior, t.UTC())`.

For computed timestamps, use `apiTimestamp`, `apiTimePointer` or `apiTimeNullable` to retain the API offset. Use `timePointerToString` or `nullableTimeToString` for UTC. Preserve field-specific rules such as report forecast UTC dates and whole-second token timestamps.

### List Attribute Mapping

Terraform distinguishes an empty list from null. For fields that expose an omitted API array as `[]`, use the string-list helpers in `mapping_helpers.go`. Both preserve order, duplicates and empty strings.

```go
var d diag.Diagnostics
state.Labels, d = mapStringList(ctx, resp.Labels) // *[]string
diags.Append(d...)
state.Permissions, d = mapStringSlice(ctx, resp.Permissions) // []string
diags.Append(d...)
```

Keep field-specific transformations such as sentinel restoration before conversion. Where absence has a distinct meaning, handle it explicitly, as in allocation extraction providers. [Clearable lists](#clearable-list-attributes) normally read back as `[]`.

> **Linter:** `listnullread` flags `types.ListNull()` in Read paths for user-configurable lists.

### Type-Safe Empty Lists

For object lists, use the generated element type.

```go
emptyScopes, d := types.ListValueFrom(ctx, scopeType, []resource_report.ScopesValue{})
diags.Append(d...)
```

### API Default Echo Preservation

Some API fields return a default value instead of echoing the input. In Read paths, prefer the prior state value and fall back to API response only for ImportState:

```go
includeNullVal := types.BoolValue(false)
if i < len(existingIncludeNull) && existingIncludeNull[i] != nil {
    includeNullVal = types.BoolValue(*existingIncludeNull[i])  // state wins
} else if scope.IncludeNull != nil {
    includeNullVal = types.BoolValue(*scope.IncludeNull)       // API fallback
}
```

### API Defaults for Objects with Required Leaves

Some APIs return an object for every resource, even one that never configured it: `doit_budget.rollover` comes back as `{enabled: false, limit: 0}`. When the schema makes the object Optional+Computed and its leaves Required, mapping that default into state makes Terraform plan to remove the object on every plan (a Required leaf cannot be omitted, so the omitted block plans as removal).

- **Read**: keep the API default out of state (null) unless the prior state or plan already holds the object. A disabled object is kept out of state whatever its leaves are (`{enabled: false, limit: 5}` too) while the prior is null or unknown; once the prior holds an object, it is mapped as returned. An enabled object is always mapped, so one enabled outside Terraform shows up as a change. `TestMapBudgetRollover` covers the prior × API matrix. Reference: `mapBudgetRollover` (`budget.go`).
- **Removing a configured block** needs an object plan modifier that plans null when the configuration omits it (`useNullForOmittedBudgetRollover`, `budget_plan_modifiers.go`). Terraform proposes null for the removed block, but the framework (v1.19, `MarkComputedNilsAsUnknown`) turns that into Unknown because the attribute is Computed, and an unknown value is left out of the request, so the stored object survives. Have the request builder send the explicit "off" value for a null plan.
- Test: omit the block on create (empty plan, no state entry), configure it, remove it, and configure the default value explicitly.
- When the object with Required leaves sits inside a Category B wrapper that the configuration omits, the whole wrapper plans unknown. Handle it at the wrapper: see [Leaves below an omitted Category B wrapper](#leaves-below-an-omitted-category-b-wrapper).

### UseStateForUnknown for Stable Fields

Add `UseStateForUnknown()` plan modifiers to Computed-only fields that never change after creation:

| Safe ✅                     | NOT safe ❌                          |
| --------------------------- | ------------------------------------ |
| `id`, `create_time`, `type` | `update_time`, `current_utilization` |

> **Linter:** `usestatefunknown` — flags stable Computed-only fields missing this modifier.

### Clearing Optional+Computed Attributes

For `Optional+Computed` attributes, Terraform Core copies the prior state value into the `ProposedNewState` when the config value is null. When nothing else in the plan changes, `ProposedNewState` equals `PriorState`, so the framework skips its `MarkComputedNilsAsUnknown` phase. This makes it **impossible for users to clear** the attribute by setting it to `null` or omitting it — the plan silently preserves the old value.

> **⚠️ Only true when the resource is otherwise unchanged.** As soon as any other attribute changes, the framework runs `MarkComputedNilsAsUnknown` and plans every omitted Optional+Computed attribute as **Unknown**, not as the stored value, unless the attribute has a schema `Default` (it plans the default, always known; e.g. `doit_report.folder_id` plans `"root"`) or a plan modifier that sets the value. Measured for a nested attribute (`config.data_source` when `config.currency` changed, `TestAccReport_OmittedDataSourceIsUnknownOnUpdate`) and a top-level one (`labels`, same trigger). Code that runs at plan time (`ModifyPlan`, overlay, request builders) must not assume an omitted attribute holds the stored value. See [Guards that read an omitted Optional+Computed attribute](#guards-that-read-an-omitted-optionalcomputed-attribute-in-modifyplan).

Not all Optional+Computed attributes should be clearable. **Every Optional+Computed attribute without a `Default` requires a conscious classification decision:**

> **Linter:** `clearableattr` — flags Optional+Computed attributes without Default that are missing either the `useEmptyForUnknownWhenConfigNull()` modifier, an `acknowledgeNotClearable()` declaration, or a `//nolint:clearableattr` suppression.

#### Category A: Clearable (user-controlled)

Apply the `useEmptyForUnknownWhenConfigNull()` plan modifier. Null config means "clear this value." Use typed variants for non-string types:

| Type                                                  | Modifier                                 |
| ----------------------------------------------------- | ---------------------------------------- |
| `schema.StringAttribute`                              | `useEmptyForUnknownWhenConfigNull()`     |
| `schema.BoolAttribute`                                | `useEmptyForUnknownBoolWhenConfigNull()` |
| `schema.ListAttribute` / `schema.ListNestedAttribute` | `useNullForUnknownListWhenConfigNull()`  |

Examples of clearable attributes:

- User-authored content: `description`, `labels`, `reports`, `metadata`
- Explicit associations: `external_id`, `external_url`, `report_url`
- Resources with PUT (full-replacement) semantics where omitting means "remove"

```go
// In Schema() — scalar attribute:
if nested, ok := rrAttr.NestedObject.Attributes["metadata"].(schema.StringAttribute); ok {
    nested.PlanModifiers = append(nested.PlanModifiers, useEmptyForUnknownWhenConfigNull())
    rrAttr.NestedObject.Attributes["metadata"] = nested
}

// In Schema() — list attribute:
if attr, ok := s.Attributes["labels"].(schema.ListAttribute); ok {
    attr.PlanModifiers = append(attr.PlanModifiers, useNullForUnknownListWhenConfigNull())
    s.Attributes["labels"] = attr
}
```

> **⚠️ External change consequence:** With this modifier, if the value is changed outside Terraform (e.g., via the Console UI) and the user's config doesn't include the attribute, Terraform will plan to **clear it on the next apply**. This is "config is source of truth" behavior — if you didn't configure it, it shouldn't exist. This is correct for user-controlled fields but would cause unwanted churn for API-computed defaults.

#### Clearable List Attributes

The `useNullForUnknownListWhenConfigNull()` modifier simplifies clearable lists by proposing an **empty list `[]`** (not `null`) when the config value is null and a prior state exists. This signals "clear this field" to the Update handler.

Because it proposes `[]`, the standard overlay and Read patterns work without any special `null` tracking:

**Overlay — resolve from API response (standard pattern)**

```go
// In overlayXxxComputedFields:
// ── Labels: Optional+Computed clearable list ──
if plan.Labels.IsUnknown() {
    plan.Labels = resolved.Labels
}
```

The overlay resolves Unknown to the API response (which `mapXxxToModel` maps to `[]` when the API returns nil). This matches the `[]` proposed by the modifier, so no drift occurs.

**Read — standard empty-list mapping**

Use `mapStringList(ctx, resp.Labels)` as in [List Attribute Mapping](#list-attribute-mapping). A missing array maps to the empty list proposed by the modifier.

**Update request — send empty list to clear**

`stringListPointer` omits null or unknown attributes and sends an explicit empty array for a known empty list. Use it for optional request arrays. When the endpoint also treats a null plan value as a request to clear, handle that case explicitly.

```go
// In toUpdateRequest for a clearable *[]string field
if plan.Permissions.IsNull() {
    req.Permissions = &[]string{}
} else {
    var d diag.Diagnostics
    req.Permissions, d = stringListPointer(ctx, plan.Permissions)
    diags.Append(d...)
}
```

For nullable request arrays, wrap the result with `pointerToNullable`. Keep required arrays and fields with custom element conversions on their own request paths.

| Scenario                   | Modifier proposes | Overlay produces    | Read produces | Stable? |
| -------------------------- | ----------------- | ------------------- | ------------- | ------- |
| Create, list omitted       | `[]`              | `[]` (from API)     | `[]`          | ✅      |
| Create, list set           | `["a"]` (plan)    | `["a"]` (plan wins) | `["a"]`       | ✅      |
| Clear (remove from config) | `[]`              | `[]` (plan wins)    | `[]`          | ✅      |
| Import, no values          | n/a               | n/a                 | `[]`          | ✅      |
| Import, has values         | n/a               | n/a                 | `["a"]`       | ✅      |
| Explicit empty `[]`        | `[]` (plan)       | `[]` (plan wins)    | `[]`          | ✅      |

> **Note on Computed-only fields:** The framework marks computed values unknown only when Terraform's proposed state differs from the prior state, and attribute plan modifiers run afterwards. An update caused only by a clearing modifier therefore plans volatile fields (`etag`, `update_time`) with their stored, known values. Keep the `IsUnknown()` guard in the overlay (it avoids "inconsistent result" errors on Update), but do not rely on the next Read to fix the value: state keeps the old `etag` after apply, and the next update without a refresh sends a stale `If-Match` and fails with 412. In `ModifyPlan`, call `planVolatileAttributesUnknownOnUpdate(ctx, req, resp, path.Root("etag"), path.Root("update_time"))` (`modifyplan_volatile.go`) on every resource that has a clearing modifier and a volatile Computed-only attribute. Verify with an acceptance test that removes only the clearable attribute and asserts `plancheck.ExpectUnknownValue` on `etag` (see `TestAccServiceAccount_ClearOnlyUpdateRefreshesEtag`).

```go
// In overlayXxxComputedFields:
if plan.UpdateTime.IsUnknown() {
    plan.UpdateTime = resolved.UpdateTime
}
```

#### Clearable Nested Object Attributes (SingleNestedAttribute)

When a `SingleNestedAttribute` supports explicit `null` clearing (Category A), attach a `planmodifier.Object`. Its job is to override the Optional+Computed prior-state copy (which otherwise retains the old value when config is null) and decide the plan value: null to clear, or a resolved default. The API model field must be `nullable.Nullable[StructT]`. For Pattern A below (omitting the block always clears it) use the generic `useNullForUnknownObjectWhenConfigNull()` (`planmodifier_null_on_config_null_object.go`, first used by `doit_cloudconnect_v2_aws_account.feature_inputs`). Unlike the scalar and list modifiers, it also plans null on create, which an object with Required leaves needs. Write a dedicated `planmodifier.Object` only when the decision depends on something else (Pattern B), and add each object modifier to `TestObjectNullWhenConfigNullModifiers`.

Attach it in `Schema()`:

```go
// In Schema() — useNullForUnknownSettings() is the custom planmodifier.Object you implement (see below):
if attr, ok := parentAttr.Attributes["settings"].(schema.SingleNestedAttribute); ok {
    attr.PlanModifiers = append(attr.PlanModifiers, useNullForUnknownSettings())
    parentAttr.Attributes["settings"] = attr
}
```

The modifier takes one of two shapes depending on whether the clearing decision is self-contained or depends on a sibling attribute.

**Pattern A — simple clearing (no sibling dependency).** When a null config should always clear the object, propose the (null) config value whenever config is null. This is the object equivalent of the scalar/list clearing modifiers:

```go
func (m useNullForUnknownSettingsModifier) PlanModifyObject(_ context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse) {
    if req.ConfigValue.IsNull() {
        // Override the Optional+Computed prior-state copy so omitting the block clears it.
        resp.PlanValue = req.ConfigValue // null
    }
}
```

**Pattern B — sibling-dependent clear or default.** When whether to clear (or what default to inject) depends on another attribute, read the sibling from `req.Config` / `req.Plan` and branch. `useNullOrDefaultForForecastSettings` in `report_plan_modifiers.go` is the current example: with sibling `forecast` disabled it proposes null (clear); enabled but the block omitted it proposes a typed default (`mode = "totals"`); and while the sibling is unknown it proposes `types.ObjectUnknown(...)` to defer resolution. When the modifier builds an object value (a default), it **must** use `NewXxxValue()` + `ToObjectValue()`, never raw `types.ObjectValue()`, to preserve custom type information for nested children:

```go
func (m useNullOrDefaultForSettingsModifier) PlanModifyObject(ctx context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse) {
    if !req.ConfigValue.IsNull() {
        return // user set the block explicitly — leave it alone
    }
    attrTypes := resource_report.SettingsValue{}.AttributeTypes(ctx)
    siblingPath := path.Root("config").AtName("sibling")

    // The config decides first: a sibling the user omitted clears the block.
    var configSibling types.Bool
    resp.Diagnostics.Append(req.Config.GetAttribute(ctx, siblingPath, &configSibling)...)
    if resp.Diagnostics.HasError() {
        return
    }
    if configSibling.IsNull() {
        resp.PlanValue = req.ConfigValue // null → clears
        return
    }

    // The sibling is set or unknown in the config: the plan holds what it resolves to.
    var sibling types.Bool
    resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, siblingPath, &sibling)...)
    if resp.Diagnostics.HasError() {
        return
    }
    switch {
    case sibling.IsUnknown():
        resp.PlanValue = types.ObjectUnknown(attrTypes) // defer until the dependency resolves
    case !sibling.IsNull() && sibling.ValueBool():
        // Replaces whatever the plan holds, including the stored block when
        // nothing else changes: omitting the block resets it to the default.
        v, d := resource_report.NewSettingsValue(attrTypes, defaultAttrs)
        resp.Diagnostics.Append(d...)
        obj, d := v.ToObjectValue(ctx) // typed conversion preserves nested custom types
        resp.Diagnostics.Append(d...)
        resp.PlanValue = obj
    default:
        resp.PlanValue = req.ConfigValue // null → clears
    }
}
```

**Serialization — send explicit `null` to the API (both patterns):**

```go
// In toExternalConfig / toUpdateRequest:
if !plan.Settings.IsNull() && !plan.Settings.IsUnknown() {
    s := models.Settings{ /* map fields */ }
    req.Settings.Set(s)
} else if plan.Settings.IsNull() {
    req.Settings.SetNull()  // sends "settings": null in JSON
}
```

**Children of a clearable nested object** follow the same Category A / Category B classification as top-level attributes. A clearable parent can have Category B children (API-computed defaults that the user can't independently clear). These children go in `acknowledgeNotClearable` as usual.

**API-computed fields alongside user-configured fields:** Some APIs return computed values alongside user-configured ones (e.g., `futureTimeIntervals` computed from `futureCustomDateRange`). The read path (`mapXxxToModel`) should map all API-returned fields faithfully. The overlay preserves the user's plan values on Create/Update. On subsequent no-change plans, the framework's default Optional+Computed behavior proposes the prior state value for omitted fields, so the computed value doesn't cause drift. On an update that changes something else, the omitted field plans as Unknown and the overlay resolves it from the API response.

#### Writing a custom plan modifier: decisions to make

A modifier runs for every plan, and for an omitted Optional+Computed attribute what it receives differs by case. Decide each of these explicitly before writing it:

1. **What the plan holds when the config is null.** Unknown on create and on an update of another attribute; the stored value when nothing else changes; a known default when the schema has a `Default` or an earlier modifier set one. The modifier must give a defined answer for each (see [Guards that read an omitted Optional+Computed attribute](#guards-that-read-an-omitted-optionalcomputed-attribute-in-modifyplan)).
2. **What omitting means:** clear (null or `[]`), keep the stored value, reset to a default, or defer (unknown). `useNullOrDefaultForForecastSettings` resets: with forecast on, dropping `forecast_settings` plans the default object even though the plan held the stored settings. Say it in `Description()`.
3. **Act only on a null config value.** Return early for a configured or unknown value so what the user set, and an unknown reference, reach the plan unchanged.
4. **Read siblings from the config first, then the plan.** The config tells whether the user omitted the sibling; the plan tells what it resolves to. Append the diagnostics of every `GetAttribute` to `resp.Diagnostics` and return on error. Never write `_ = req.Config.GetAttribute(...)`: a path that stops existing then turns into a silent null instead of an error. (`diagsuppressed` catches `x, _ :=`, `_ =` and bare calls.)
5. **Know when it does not run.** The framework (v1.19.0, `NestedAttributeObjectPlanModify` in `github.com/hashicorp/terraform-plugin-framework/internal/fwserver/attribute_plan_modification.go`) runs the modifiers of an object's children only when the planned object is known and not null; for a null or unknown one it returns first ("any plan modification from a null or unknown object into a known object must occur at the object level"). A custom-typed parent such as `config.*` does not stop it. Measured with instrumented modifiers on the CI tenant (`TestAccReport_PlanShapeOfOmittedConfig`): with `config` set, the modifiers of `config.count` and `config.metrics` ran on every plan; with `config` omitted they did not run on the create plan or on an update plan that changes another attribute (the plan of `config` is unknown there, so `report.go` fills these children in the overlay), and they did run on a plan without changes, where `config` is the stored one. Pin the plan shape of the case you rely on with an acceptance test. When a stored Category B wrapper is omitted, the plan differs and the wrapper plans unknown. See [Leaves below an omitted Category B wrapper](#leaves-below-an-omitted-category-b-wrapper).
6. **Keep the other layers in step.** The overlay, the Read mapping and the request builder must agree with the value the modifier plans (`useEmptyForUnconfiguredMetricsMirror` and `mapReportToModel`, the clearing table above).
7. **Name it for what it does.** `clearableattr` classifies attributes by modifier names of the form `use{Empty,Null}ForUnknown*WhenConfigNull` as Category A. A modifier that clears nothing server-side (the metrics mirror) must not use such a name.

Tests for every custom modifier: a null/unknown/known decision table of the modifier itself and an acceptance plan-shape test, both described in the [testing skill](../testing/SKILL.md#unit-tests-for-plan-helpers).

#### Category B: Not clearable (API-computed default)

**Do not add any plan modifier.** The default framework behavior is correct: prior state sticks on a plan with no other change, and the attribute (having no `Default` and no modifier) plans as Unknown on an update (the overlay then resolves it from the API response, and `ModifyPlan` must read state explicitly, see [Guards that read an omitted Optional+Computed attribute](#guards-that-read-an-omitted-optionalcomputed-attribute-in-modifyplan)). Use `acknowledgeNotClearable(s, paths...)` in the Schema() method to declare that these attributes were consciously classified:

```go
// In Schema():
acknowledgeNotClearable(s,
    "currency",                     // API defaults to org currency
    "config.time_interval",         // API defaults time interval
    "scopes[*].inverse",            // API defaults to false
    "config.group[*].limit.value",  // API defaults limit value
)
```

**Path syntax:**

- Top-level: `"currency"`
- Nested (SingleNested): `"config.currency"`
- List element (ListNested): `"scopes[*].inverse"`
- Deeply nested: `"config.group[*].limit.metric.type"`

**Placement:** `acknowledgeNotClearable` must be a **top-level statement** in Schema() — not inside an `if` block. The schemaparser only detects calls at function scope. If you also need an if-block for the same attribute container (e.g., to add Cat A modifiers), place the `acknowledgeNotClearable` call before or after the if-block.

**Nested objects:** Category B applies to leaves **and** to a nested single-nested **object** that is silently preserved without drift — acknowledge the object's own path (e.g. `"config.settings"`). Only some nested objects drift; verify empirically. The ones that don't need Cat A (null-send) or Cat C (replace-on-clear) — a plain `acknowledgeNotClearable` entry satisfies the `clearableattr` linter. See [Category C](#category-c-replace-on-clear-cannot-be-cleared-in-place) for the full nested-object decision.

**When to use `//nolint:clearableattr` instead:** Use the inline nolint comment only when an attribute's if-block already adds a plan modifier (Cat A + needs nolint for a separate reason, e.g., `organization_id` has `RequiresReplace` + `UseStateForUnknown`).

- Fields where the API assigns a meaningful default: `currency`, `time_interval`
- Fields where the API always populates the field on Create: `recipients` (defaults to creator's email)
- Fields tied to server-side identity or assignment: `role_id`, `status`
- Fields where `null` is not a valid API state (server always provides a value)

> **Note:** `UseStateForUnknown()` is for **Computed-only** stable fields (`id`, `create_time`), not for Optional+Computed. It does not belong on Optional+Computed: when nothing else changes Terraform Core has already copied prior state, so it does nothing, and on an update it would pin a stored value the user can no longer change by omitting it. The attribute can be Unknown on an update, so read state explicitly where the stored value matters.

#### Category C: Replace-on-clear (cannot be cleared in place)

Some Optional+Computed attributes **cannot be cleared by an update at all**: the API
update is a PATCH that merges config and the field has no null representation (a nil
pointer just omits it), so the stored value always survives. Leaving such an attribute
as Category B (prior state sticks) is wrong when removal must actually take effect, or
when prior-state does **not** stick cleanly — **some** (not all) **nested**
Optional+Computed objects are re-marked "known after apply" whenever they are absent
from config, causing perpetual drift. (Whether a nested `objectplanmodifier` can fix this depends on the parent: the
framework runs it only while the parent object's plan is known and not null. With
the whole `config` block omitted that is unknown on create and on an update that
changes something else, and it runs for a known `config`, custom-typed or not; see
point 5 under "Writing a custom plan modifier". Test the case before choosing
Category C.) Whether a
given nested object actually drifts must be **verified empirically** — many are silently
preserved and are correctly handled as Category B (see below).

For these, force replacement when the attribute is removed from config, via
`ResourceWithModifyPlan` + the `requiresReplaceWhenCleared` helper
(`modifyplan_requires_replace_when_cleared.go`). Removing the block then destroys+recreates the
resource instead of drifting or hitting an API error:

```go
var _ resource.ResourceWithModifyPlan = (*xResource)(nil)

func (r *xResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
    if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
        return // create or destroy — nothing to compare
    }
    // T is the attribute's generated custom value type (typed read is required —
    // reading a custom-typed nested attr into types.Object crashes).
    requiresReplaceWhenCleared[resource_report.CountValue](ctx, req, resp, path.Root("config").AtName("count"))
}
```

`config.count` on `doit_report` is the current example. This is a stopgap until the
API/schema gains a null/clear representation for the field (then it becomes Category A,
like `forecast_settings`).

The `clearableattr` linter enforces this classification for **nested single-nested
object** attributes (an Optional+Computed object nested inside another object, such as
`config.count` / `config.forecast_settings`): each must be one of

- **Category A** — an object plan modifier plus an explicit `.SetNull()` in the request
  builder (for objects the API can clear in place);
- **Category C** — `requiresReplaceWhenCleared(...)` for its path in `ModifyPlan` (for
  objects that drift or hit an API error on removal and can't be cleared in place);
- **Category B** — `acknowledgeNotClearable("config.<obj>")`, for a nested object you
  have **verified is silently preserved without drift** (behaves like a Cat B leaf).

The linter reads the `requiresReplaceWhenCleared` path from `ModifyPlan`, so a
Category-C **object** needs no `acknowledgeNotClearable` entry; a Category-C **scalar**
still does (it is not user-clearable in place). The check applies to single-nested
objects at **any depth, including top level** (e.g. `config` on `doit_report`,
`rule` on `doit_allocation`) — an always-present
wrapper still needs a conscious `acknowledgeNotClearable("<obj>")`. The container check
is skipped (only leaves are checked) for list containers and any object nested inside a
**list element** (e.g. `config.group[*].limit`) — a list clears as a whole via `[]` and
Category C cannot target an individual element, so the list, not its element
sub-objects, is the clearable unit.

#### Leaves below an omitted Category B wrapper

A Category B wrapper object (`config` on `doit_report`) is not managed while the configuration omits it. Once the resource has a stored value, the framework does not plan it that way (v1.19.0, `github.com/hashicorp/terraform-plugin-framework/internal/fwserver/server_planresourcechange.go`):

1. It applies every leaf's schema `Default` where the configuration is null, below an omitted wrapper too. A stored value that differs from the default (set in the console) makes the plan differ from the prior state.
2. Terraform Core plans the Required leaves of a stored nested list as null below an omitted wrapper, which is what removing a configured block leaves (see [API Defaults for Objects with Required Leaves](#api-defaults-for-objects-with-required-leaves)). That also makes the plan differ.
3. Because the plan differs, `MarkComputedNilsAsUnknown` marks the wrapper and every other unconfigured computed attribute unknown. The leaf modifiers below the wrapper do not run (point 5 under [Writing a custom plan modifier](#writing-a-custom-plan-modifier-decisions-to-make)).
4. An update that leaves the unknown wrapper out of the request keeps the stored value, so every later plan shows the same change. It never converges.

Follow the wrapper's category:

- **Omitted Category B wrapper:** in `ModifyPlan`, plan the stored wrapper. When every other difference is an unknown on an attribute the configuration omits, plan the whole prior state, so the plan is empty. An unknown the configuration sets (a reference) is a change. Planning only the wrapper is not enough: the other computed attributes (`labels`) are already unknown, so every run would plan an empty update. The update request leaves the wrapper out. References: `planStoredReportConfigWhenOmitted` and `planUnchangedExceptUnconfiguredUnknowns` (`report_config_omitted.go`), and the `reportConfigOmitted` check in `Update` (`report_resource.go`).
- **Configured wrapper:** keep the generated `Default`. An omitted leaf plans its default and the update sends it, so a value set in the console plans back to the default (Category A behavior).
- **Omitted does not mean "reset the leaves to their defaults".** That contradicts the Category B classification, and stored settings can depend on each other: resetting one of them can make the API reject a stored combination it accepted before.
- **Checks stop at an omitted wrapper.** After any read-only guard, when the configuration omits the wrapper or leaves it unknown, `ModifyPlan` skips every check of the values stored under it. Those values are not managed, and they were valid when the API stored them. Reference: the `config` wrapper guard in `ModifyPlan` (`report_resource.go`), `TestReportResource_ModifyPlan_ConfigOmittedStoredCumulativeComparison`.
- **Never drop a generated `Default` in `Schema()`** to make such a diff go away. The `Default` is the API contract, and `requestguard` and `overlaycheck` read it, so an override that drops it needs a `//nolint`. Needing one is the sign that it is the wrong fix.

Before you write attribute-specific code for a diff like this, check whether sibling attributes have the same diff (in #525 every defaulted leaf under `config` did), and decide what omitting should mean first. Tests: the Category B wrapper item in the [testing checklist](../testing/SKILL.md#checklist-for-new-tests).

#### Classification rules

| Question                                                                                                      | If yes →                                     |
| ------------------------------------------------------------------------------------------------------------- | -------------------------------------------- |
| Is `null`/absent a valid, stable state in the API? (API stores null, doesn't replace with a default)          | **Category A** — clearable                   |
| Is the field purely user-authored content with no server-side semantics?                                      | **Category A** — clearable                   |
| Does the API assign a non-null default when the field is omitted from the request?                            | **Category B** — not clearable               |
| Does the API always return a value regardless of what was sent?                                               | **Category B** — not clearable               |
| Is it a nested object that is silently preserved on removal (verified: no permadiff)?                         | **Category B** — acknowledge the object path |
| Can the API not clear it at all (PATCH merge, no null repr) AND removal must take effect / it drifts if left? | **Category C** — replace-on-clear            |

#### Testing requirements

Every clearable attribute (Category A) must have a clearing lifecycle test:

```go
// Step 1: Create with attribute SET → verify value in state
// Step 2: Drift check (ExpectEmptyPlan)
// Step 3: Clear attribute (omit from config) → ExpectResourceAction(..., ResourceActionUpdate)
// Step 4: Drift check (ExpectEmptyPlan) → confirms cleared value is stable
```

**Clear it in the same step as a sibling change, too.** A leaf modifier inside an
optional nested object does not run when the object plans unknown, which is what an
omitted object does as soon as any other attribute of its parent changes (point 5 under
[Writing a custom plan modifier](#writing-a-custom-plan-modifier-decisions-to-make)).
Clearing only passes the lifecycle above because nothing else changes in that step, so
the parent's plan is the stored one. Add the variants that can differ:

```go
// Variant A: remove the leaf AND change a sibling attribute in one step
//            → value must be cleared after ONE apply, then ExpectEmptyPlan
// Variant B (leaf inside an optional nested object): remove the WHOLE object,
//            alone and together with a sibling change → assert the leaf's value
```

If variant A or B fails, clear it at the object level: a `planmodifier.Object` on the
parent that, when its config is null and a stored object exists, plans the stored
object with the clearable leaves reset (`resetChartOptionsWhenDisplaySettingsOmitted`
in `report_plan_modifiers.go`). Keep the leaf modifiers for a block that is present
with the leaf omitted. Every clearing modifier on a descendant of an Optional+Computed wrapper that is itself
preserved on omission (`config` on `doit_report`) must first skip while that wrapper is
omitted or unknown: call `isReportConfigWrapperNullOrUnknown(ctx, req.Config)`
(`report_plan_modifiers.go`), as `useNullForCount` and the other `config.*` modifiers do.
Without it, a report declared without `config` whose value changed outside Terraform
plans an update to the cleared value on every plan. A shared generic modifier cannot
know the wrapper, so wrap it (`useEmptyForUnknownBoolInReportConfigWhenConfigNull`; keep
the `use…ForUnknown…WhenConfigNull` name shape, which `clearableattr` matches). Test it
with a unit row whose `tfsdk.Config` has the wrapper null, plus the Category B wrapper
steps in the [testing checklist](../testing/SKILL.md#checklist-for-new-tests). See also
[Leaves below an omitted Category B wrapper](#leaves-below-an-omitted-category-b-wrapper).
Do not state what removing the whole object does from reasoning:
measure it, then pin it with a test. The `clearableattr` linter reads the leaf names
from a literal list, so keep the schema loop's names literal (a shared variable hides
them).

Every Category C (replace-on-clear) attribute must have a removal test:

```go
// Step 1: Create with attribute SET
// Step 2: Remove it from config → ExpectResourceAction(..., ResourceActionDestroyBeforeCreate)
//         + assert the recreated resource no longer has the value (knownvalue.Null())
// Step 3: Drift check (ExpectEmptyPlan)
```

For omitted clearable lists, verify the state is an empty list (not null):

```go
// In tests where a clearable list is omitted from config:
statecheck.ExpectKnownValue(
    "doit_annotation.omitted_lists",
    tfjsonpath.New("labels"),
    knownvalue.ListExact([]knownvalue.Check{})),  // empty [], NOT Null()
```

**Important:** Terraform does not distinguish "attribute omitted" from "attribute explicitly set to null." Both result in a null config value. With this modifier, omitting an attribute from config will clear it rather than preserve the prior value.

The overlay (`IsUnknown()` check) correctly interacts with this modifier: when the modifier sets the plan to `[]` (not unknown), the overlay leaves it as `[]`.

See: `internal/provider/planmodifier_null_on_config_null_list.go` and [framework issue #603](https://github.com/hashicorp/terraform-plugin-framework/issues/603).

### Guards that read an omitted Optional+Computed attribute in ModifyPlan

A `ModifyPlan` guard that decides on an Optional+Computed attribute the user may have omitted (e.g. reject updates of a report whose stored `data_source` is `"attribution"`) cannot read the attribute from one place:

- **An omitted attribute plans as Unknown** (when it has no schema `Default` and no plan modifier that sets it) on any update that changes something else (see [Clearing Optional+Computed Attributes](#clearing-optionalcomputed-attributes)). Skipping unknown values makes the guard never fire for the case it was written for.
- **`lifecycle.ignore_changes` makes the plan differ from the configuration.** The plan keeps the stored value while the configuration says another one. What the provider sees as config depends on the call: `ValidateConfig` gets the raw configuration, while `ModifyPlan` gets the configuration with the ignored attribute already at its stored value (measured with Terraform 1.17.1, `TestAccReport_IgnoredAggregationIsValidatedAsPlanned`). Reading the plan first is correct in both cases.
- **The update request sends the planned value**, so the plan is what the API will see; a guard that only reads config lets the update through to an apply-time rejection.

Decide in this order:

1. **Plan**: known → decide on it. For a **clearable (Category A)** attribute a null plan is authoritative: the modifier proposes null to clear the stored value (`useNullForUnknownStringWhenConfigNull`, `useNullForCount`), so validating the old state value would reject a valid clearing update. How the request expresses that null differs per attribute: a nullable object (`count`) sends an explicit JSON `null` (`.SetNull()`), while a pointer field with `omitempty` (a filter's `mode`) is simply left out. Check the generated field type before writing the request builder (`TestToExternalConfigWrite_NullPlanSerialization`).
2. Plan unknown (or, for a **state-retaining Category B** attribute, null) → **config**: unknown → defer (decide at apply); null → use **state**; known → use the config value.

```go
value := plan // from req.Plan.GetAttribute
// A null plan is authoritative only for clearable attributes. Drop the IsNull()
// term for those; keep it for a Category B attribute like data_source.
if value.IsNull() || value.IsUnknown() {
    // read config; then:
    switch {
    case config.IsUnknown():
        value = config // defer
    case config.IsNull():
        // read state into value
    default:
        value = config
    }
}
if !value.IsUnknown() && !value.IsNull() && value.ValueString() == forbidden { /* error */ }
```

An `IsUnknown()` check alone does not make a guard correct: deciding what unknown *means* (here: the stored value) is the part that matters. If the API treats an omitted field as "reset to default" rather than "keep", decide that explicitly too.

**Decide removals on the configuration, not the plan.** When a clearing modifier is the only change, the other omitted Optional+Computed attributes plan with their stored values. When the configuration changes as well (for example an explicit `[]`), they plan Unknown. A check that decides whether a removal has its replacement (`amount` or `use_prev_spend` next to a removed `seasonal_amounts`) therefore reads the configuration; the planned value cannot tell an omitted attribute from a configured one. Reference: `validateBudgetSeasonalRemoval` (`budget_validator.go`). Test removal alone and removal with another change as separate rows.

#### Validators and request builders see the same unknowns

The same unknown reaches code outside `ModifyPlan`:

- **Plan-time checks in `ModifyPlan` read the configuration on create and the plan on update.**
  - **On update**, a check that reads `req.Plan` skips an omitted Category B attribute because it is unknown. Resolve it first: `plannedOrStoredGetter` (`report_validator.go`) returns the stored value when the plan is unknown and the configuration omits the attribute. Without it, `layout = "cumulative_comparison"` on a stored report without `secondary_time_range` passed the plan and failed at the API (`TestAccReport_CumulativeComparisonOnUpdateRequiresSecondaryTimeRange`).
  - **On create** there is no stored value. An omitted Optional+Computed attribute plans whatever the framework and the attribute's plan modifiers made of it, and attribute modifiers run before `ModifyPlan`:
    - a schema `Default`, or a value a modifier set, which can be null. `useNullOrDefaultForForecastSettings` plans `{mode = "totals"}` with forecast on and null with forecast off (`TestAccReport_PlanShapeOfForecastSettings`);
    - unknown, either because nothing set it (`MarkComputedNilsAsUnknown`) or because a modifier deferred on an unknown dependency (the same modifier, while `forecast` is unknown).
  - Decide on a known or null plan as planned. When the plan is unknown and the configuration is null, look at what the attribute's modifier depends on. If a dependency is unknown, defer. If the attribute has no such modifier, it is absent, so decide on absence: a check that requires `secondary_time_range` would otherwise never fire on create. An unknown the configuration sets (a reference) defers.
  - A unit row for create with an omitted attribute gives the configuration value null and the plan value the framework would produce for that row (unknown, null or a known value). Take it from the attribute's plan-shape test or its modifier's decision table.
- **A defaulted leaf on a merge PATCH:** the spec's `default` applies when the object is created, and an update keeps a field it leaves out. A schema `Default` plans the default, so the request builder must send it on every update. Otherwise removing the attribute never resets the stored value. If the generated description says that an update keeps the current value, replace that sentence in `Schema()` with what the resource does (`report_exclude_partial_intervals_schema.go`).
- **Request builders**: `ValueStringPointer()` and the other pointer helpers return nil only for null. For an unknown they return a pointer to the zero value, so the request carries `""` or `false`. Guard every Optional+Computed read with `IsUnknown()` unless the zero value is meant.
- **The API may reset an omitted field instead of keeping it.** When a request leaves out an unknown Category B attribute, check what the API does. For `config.data_source` it resets to the tenant default, so the stored `billing` silently became `billing-datahub`; `withStoredDataSource` (`report.go`) sends the stored value (`TestAccReport_OmittedDataSourceKeepsStoredValueOnUpdate`). Probe this on the CI tenant, with a control that shows the default differs from the value you store.
- **An attribute the API requires but the spec marks Optional+Computed** (budget collaborator `role`: the API answers `400 invalid role`, there is no default) is caught at plan time with a validator, not by sending a different value (`budgetCollaboratorsRoleValidator`).

Reference: the attribution guard in `ModifyPlan` of `internal/provider/report_resource.go` (`data_source` is Category B, so it treats a null plan like an unknown one). The plan shapes this relies on are pinned by `TestAccReport_PlanShapeOfOmittedOptionalComputed` (`report_plan_shape_test.go`): unchanged plan is empty, omitted no-default attributes plan unknown, a schema `Default` stays known, a clearing modifier plans null. Tests: see [Pin the real plan shape](../testing/SKILL.md#pin-the-real-plan-shape-for-modifyplan-logic).

### Set Nested Attributes

A `SetNestedAttribute` (generated from an array with `format: set`) needs three
pieces. `doit_customer_subscription` (`subscriptions`) is the reference
implementation.

**Why:** set elements have no identity that Terraform can track. For set
*blocks*, Terraform Core matches elements to the prior state by their configured
values, but it does not do that for nested *attributes*. The framework then marks
every Computed attribute, and every omitted Optional+Computed one, of every
element unknown, so **every plan shows every element as replaced**. That
happens even when the configuration sets every Optional+Computed field: a single
Computed-only child (an ID, a timestamp, a permission flag) is enough.

Plan modifiers on attributes inside a set element cannot fix this. The
framework (v1.19) passes them the configuration and prior state of the element
**at the same index**, which is generally a different element. **Never use
`UseStateForUnknown` on a set element attribute**: it can copy another element's
value into the plan. The clearing modifiers are safe, because the value they
plan does not depend on the prior value.

**1. ModifyPlan: `planSetNestedAttributesFromState`** (`modifyplan_set_nested.go`).
Call it first in `ModifyPlan` of every resource with a set-nested attribute:

```go
var _ resource.ResourceWithModifyPlan = (*xResource)(nil)

func (r *xResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
    planSetNestedAttributesFromState(ctx, req, resp)
}
```

It does the matching Core does for set blocks, driven by the schema, so the
resource needs no key or per-attribute code:

| Element attribute (config omitted) | Matches a prior element when | Planned in a changed element |
| --- | --- | --- |
| Computed-only | always, unless a plan modifier planned a known value: then prior equals it | unknown |
| Optional+Computed, Category B | always (prior value stays), unless a default or plan modifier planned a known value: then prior equals it | unknown (overlay resolves it) |
| Optional+Computed, Category A (clearing modifier) | prior is null or the cleared value | the cleared value |
| Optional | prior is null | null |
| Configured (any class) | prior value equals config | config value |

A matched element is planned as its prior element. The planner never
changes the values it is given: `tftypes.Value.As` returns a value's own map
or slice, so helpers that build new values from it must copy it first (see
`asCopy`). When the whole
configuration equals the prior state and the plan agrees with it on every known
value, the plan becomes the prior state, so it is empty and top-level volatile
fields like `etag` are not marked unknown. A known value that differs was
planned on purpose by another plan modifier (a default, for example), so that
plan is kept. `lifecycle { ignore_changes = [<set>] }` works as usual: Terraform
hands the planner the prior value of the ignored set. An
unknown configured value (a reference to a resource that is not created yet)
never matches. The clearing modifiers expose their cleared value through
`configNullClearer`; give any new clearing modifier a `clearedValue` method,
on any attribute kind, or it is treated as Category B inside sets. Sets are
found at any depth, including inside nested objects, lists and maps. Element
matching is one-to-one: when elements differ only in values one of them omits or
leaves unknown, each still pairs with its own counterpart. Two configured elements that
become the same element once omitted attributes take their prior or cleared
values (one omits `tags`, the other sets `tags = []`) describe one remote
element twice; the planner reports them as **Duplicate Set Elements** at plan
time instead of letting the set collapse. Only fully known configurations are
reported: when a configured value is unknown (a reference to a resource not
created yet), the elements may still differ, and the planner keeps the
framework's plan for that set until the value is known.

**2. Overlay: `overlaySetElements`** (`set_nested_overlay.go`) is the set
counterpart of `overlayListElements` (`overlay_helpers.go`). It pairs each planned element with the
resolved element that agrees with all of its known values, then calls the
per-element sub-overlay. The `overlaycheck` linter validates that callback
against the nested schema, the same way as for lists:

```go
if plan.Items.IsUnknown() {
    plan.Items = resolved.Items
} else if !plan.Items.IsNull() {
    diags.Append(overlaySetElements(ctx, &resolved.Items, &plan.Items, overlayXxxItem)...)
}
```

Pairing only works if the mapping keeps the planned spelling of configured
values the API normalizes. The resolved set is built with the plan as prior
state, so it does that once Read does (point 3).

**3. Read mapping: correlate prior elements yourself.** Normalization
preservation (timestamps, email case) needs the prior element of each API
element. For lists that element is at the same index; a set has no index. Match
prior elements by a value that identifies the element (`type` for
subscriptions), or by the configured values when there is no such key.

**Classification inside sets** is unchanged: every Optional+Computed element
attribute still needs Category A or B (`acknowledgeNotClearable(s,
"items[*].field")`). Category C cannot target a set element.

> **Linter:** `setnestedplan` flags a resource whose schema has Computed
> attributes inside a set-nested attribute (at any depth) unless its
> `ModifyPlan` calls `planSetNestedAttributesFromState`, and any
> `UseStateForUnknown` on an attribute inside a set element.

### RFC3339 Timestamp Validation

Use the `rfc3339Validator` for schema-level validation of timestamp attributes. This provides early feedback at plan time instead of apply time.

```go
if timestamp, ok := s.Attributes["timestamp"]; ok {
    if strAttr, ok := timestamp.(schema.StringAttribute); ok {
        strAttr.Validators = append(strAttr.Validators, rfc3339Validator{})
        s.Attributes["timestamp"] = strAttr
    }
}
```

### Config Validators and Custom Types

When reading `SingleNestedAttribute` values in a `ConfigValidator` via `GetAttribute`, always use the generated custom type (e.g., `resource_report.ForecastSettingsValue`), **not** `types.Object`. The framework's reflect package requires the target type to match the schema's custom type — using a raw `basetypes.ObjectValue` causes a "Value Conversion Error" crash.

```go
// WRONG — crashes with "Value Conversion Error"
var settings types.Object
req.Config.GetAttribute(ctx, path.Root("config").AtName("forecast_settings"), &settings)

// CORRECT — matches the schema's custom type
var settings resource_report.ForecastSettingsValue
req.Config.GetAttribute(ctx, path.Root("config").AtName("forecast_settings"), &settings)
```

This applies to all `GetAttribute` calls in validators, not just `SingleNestedAttribute` — always use the type that matches the schema definition.

## OpenAPI Spec vs. Go Types

The Go models from OpenAPI may differ between Request and Response wrappers:

- Response `Scopes`: `[]ExternalConfigFilter`
- Request `Scopes`: `*[]ExternalConfigFilter`

Check `models/models_gen.go` when compilation fails. You may need `&slice` for requests but use the slice directly from responses.

### Nullable Fields

Fields that support explicit `null` clearing use `nullable.Nullable[T]` instead of `*T`. Check `models_gen.go` for the actual field type — both variants coexist:

| Field Type                   | Read (response → state)                                   | Write (plan → request)                                  |
| ---------------------------- | --------------------------------------------------------- | ------------------------------------------------------- |
| `*T`                         | `types.StringPointerValue(resp.Field)`                    | `req.Field = new(plan.Field.ValueString())`             |
| `nullable.Nullable[T]`       | `types.StringPointerValue(nullableToPointer(resp.Field))` | `req.Field = valueToNullable(plan.Field.ValueString())` |
| `nullable.Nullable[StructT]` | `if s := nullableToPointer(resp.Field); s != nil { ... }` | `req.Field.Set(structVal)`                              |

See the [go-conventions](../go-conventions/SKILL.md#nullable-type-helpers-nullablenullablet) skill for the full helper reference.
