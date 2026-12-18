---
name: implementation-conventions
description: Shared implementation conventions for Terraform provider resources and data sources. Covers timeouts, error handling, constructor style, variable naming, and API authentication patterns.
---

# Implementation Conventions

Shared patterns that apply to **both** resources and data sources in this provider. Enforced by custom linters in `tools/linters/`.

## Validator Implementations

Read [implement-validator](../implement-validator/SKILL.md) before adding or modifying attribute or configuration validators. Validators must use the repository's canonical direct null/unknown guards, defer partially unknown collections, and keep diagnostic helpers self-guarding. The `validatorshape` and `validatordefer` linters enforce that contract.

## Constructor Style

Use `&type{}` composite literal style for resource/data source constructors:

```go
// CORRECT
func NewLabelResource() resource.Resource {
    return &labelResource{}
}

// WRONG — do not use new(type) for constructors
func NewLabelResource() resource.Resource {
    return new(labelResource)
}
```

> **Linter:** `constructor` — flags `new(type)` in constructor return statements.

## File Structure & Code Organization

### Provider Core vs. Registration

| File | Contents |
|------|----------|
| `provider.go` | Core provider plumbing only: `doitProvider`, `doitProviderModel`, `HostURL`, `New`, `Metadata`, `Schema`, `Configure` |
| `provider_registry.go` | `(p *doitProvider) Resources(...)` and `(p *doitProvider) DataSources(...)` registration lists |
| `provider_data.go` | `resourceClients`, `dataSourceClients`, and `clientsFromProviderData` helpers that extract `*apiClients` (defined in `client.go`) from `ProviderData` |

Keeping entity registration out of `provider.go` ensures PRs that add a resource or data source never touch core provider plumbing.

### Entity File Layout

Every resource splits into two core files:

| File | Contents |
|------|----------|
| `<entity>_resource.go` | Type/model declarations, interface checks, `NewXxxResource()`, `Configure`, `Metadata`, `Schema`, `ImportState`, `ConfigValidators`, `ModifyPlan`, CRUD methods |
| `<entity>.go` | `populateState`, `mapXxxToModel`, `overlayXxxComputedFields`, `toXxxRequest`, and any helper functions |

Data sources follow the same companion-file pattern when they have non-trivial helper functions:

| File | Contents |
|------|----------|
| `<entity>_data_source.go` | Type/model declarations, interface checks, `NewXxxDataSource()`, `Configure`, `Metadata`, `Schema`, Read method |
| `<entity>.go` | `mapXxxToModel` and any helper functions (shared with the resource if one exists) |

Simple data sources that only do a few scalar assignments may keep mapping logic inline in Read.

Additional entity-specific companion files are always prefixed with `<entity>_`:

| Pattern | Contents |
|---------|----------|
| `<entity>_validator.go` | Entity-specific validators (always singular — never `*_validators.go`). When an entity has multiple validator files, name them `<entity>_<topic>_validator.go` (e.g. `allocation_rules_validator.go`, `report_comparative_sort_validator.go`). |
| `<entity>_plan_modifiers.go` | Entity-specific plan modifiers (e.g. `budget_plan_modifiers.go`, `report_plan_modifiers.go`) |
| `<entity>_state_upgrader.go` | Schema state upgraders (e.g. `budget_state_upgrader.go`) |
| `<entity>_<topic>.go` | Other entity-specific companions (e.g. `report_async.go`, `report_config_omitted.go`, `allocation_splits.go`) |

### Shared Helpers

A helper that more than one resource or data source family uses belongs in a shared file named after what it does, never in one entity's `<entity>.go`, `_resource.go` or `_data_source.go`. A helper hidden in an entity file is hard to find, and an edit to that file silently changes every other entity that calls it. Before writing a helper, look for one in these files; when a second family starts using a helper from an entity file, move it here first.

| File / Pattern | Holds |
|----------------|-------|
| `planmodifier_<purpose>.go` | Shared attribute `planmodifier.*` implementations attached in `Schema()` (`planmodifier_null_on_config_null*.go`, `planmodifier_requires_replace_unless_case_only.go`) |
| `modifyplan_<purpose>.go` | Shared resource `ModifyPlan` helpers taking `resource.ModifyPlanRequest` / `*resource.ModifyPlanResponse` (`modifyplan_requires_replace_when_cleared.go`, `modifyplan_set_nested.go`, `modifyplan_volatile.go`) |
| `<topic>_validator.go` | Shared attribute validators (`date_validator.go`, `dimensions_type_validator.go`, `iso8601_duration_validator.go`, `rfc3339_validator.go`, `request_timeout_validator.go`) |
| `mapping_helpers.go` | Shared `mappingTarget` policies and generic API ↔ Terraform conversions: string lists, pointer slices, int/int64 pointers and nullables, case-preserving strings, object lists, Money attributes |
| `time_helpers.go` | RFC 3339 timestamps, prior spelling for equal instants, UTC and API-offset formatting |
| `nullable_helpers.go` | `nullable.Nullable[T]` bridges (see [go-conventions](../go-conventions/SKILL.md#nullable-type-helpers-nullablenullablet)) |
| `float64_decimal.go` | API floats → decimal Float64 values |
| `freeform_json.go` | Free-form API maps → normalized JSON |
| `generated_value_convert.go` | Values between the generated types of two schemas with the same shape |
| `overlay_helpers.go`, `set_nested_overlay.go` | Element-wise overlay of nested lists and sets |
| `na_sentinel_helpers.go`, `na_sentinel_validator.go` | NullFallback sentinels (`[Service N/A]`): restore on Read, warn in validators |
| `dimensions_type_normalizer.go` | Preserve the configured spelling of dimension types and IDs |
| `problem_retry.go` | Retry selected Problem Details codes with a fresh idempotency key |
| `idempotency.go` | `Idempotency-Key` values |
| `delete_etag.go` | v2 DELETE with a strong ETag, including a single retry after HTTP 412 |
| `notification_*.go`, `cost_anomaly.go`, `cost_anomaly_validator.go` | Code shared by the notification and subscription resources |
| `cloud_diagrams.go` | Code shared by the Cloud Diagrams data sources |
| `list_data_source_pagination.go` | Smart pagination runner (`paginateList`), row-count helpers (`listRowCount`), and list pagination schema descriptions |

### Variable Initialization

Always use `var` for plan/state variables, never `new()`:

```go
// CORRECT
var plan myResourceModel
resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)

// WRONG — do not use new() for model variables
plan := new(myResourceModel)
```

### Standard Helper Functions

Every resource must implement these four functions in `<name>.go`:

| Function | Signature | Purpose |
|----------|-----------|---------|
| `populateState` | `(r *xResource) populateState(ctx, state *xResourceModel) diag.Diagnostics` | Fetches from API using the identifier in `state` (e.g. `state.Id`, `state.Name`), calls `mapXxxToModel`. Sets the identifier attribute to `types.StringNull()` on 404. Used by Read (and ImportState via Read). |
| `mapXxxToModel` | `mapXxxToModel([ctx,] apiResp, state) [diag.Diagnostics]` | Maps the API response to the TF model. **Standalone function — no receiver.** Used by `populateState` and as Phase 1 of overlay. |
| `overlayXxxComputedFields` | `overlayXxxComputedFields([ctx,] apiResp, plan) [diag.Diagnostics]` | Two-phase overlay. **Standalone function — no receiver. Always prefix with the resource name** (e.g. `overlayReportComputedFields`, not `overlayComputedFields`). Used by Create/Update only. |
| `toXxxRequest` | `(plan *xResourceModel) toXxxRequest([ctx]) (req[, diag.Diagnostics])` | **Method on the plan model**, converts TF model to API request. When create and update share a request type, name it `toUpdateRequest`. |

If create and update use different API request types, implement both `toCreateRequest` and `toUpdateRequest`.

> **Receiver rule.** `populateState` uses the resource receiver. Request builders are methods on the plan model. Keep `mapXxxToModel` standalone, as enforced by `methodreceiver`. When a mapper needs another API call, pass the client explicitly. In `allocation.go`, `overlayAllocationComputedFields` retains a receiver to pass `r.client` to `mapAllocationToModel`. Other overlays are standalone.
>
> **Sharing mappers.** Resource reads reconcile prior state. Data source reads start with a fresh model. When defaults differ, use `mapXxxToModelFor` with `resourceMapping` or `dataSourceMapping` from `mapping_helpers.go`. See the [data source mapping convention](../implement-datasource/SKILL.md#mapping-convention).

> **Signature flexibility:** The `ctx` and `diag.Diagnostics` parameters are required when the function maps nested objects (lists, objects) or can produce errors. Simple resources that only do scalar assignments (e.g. `types.StringValue`, `types.StringPointerValue`) may omit `ctx` and return nothing. Match the complexity of your resource.

### Mapping Functions and Schema Defaults

When a schema field has a `Default` (e.g., `stringdefault.StaticString("cost")`), `mapXxxToModel` must map `nil` API responses to the default value, not to `null`:

```go
// CORRECT — preserves the schema default on nil response (pointer field)
if apiResp.Metric != nil {
    state.Metric = types.StringValue(*apiResp.Metric)
} else {
    state.Metric = types.StringValue("cost") // schema default
}

// CORRECT — nullable field variant
if metric := nullableToPointer(apiResp.Metric); metric != nil {
    state.Metric = types.StringValue(*metric)
} else {
    state.Metric = types.StringValue("cost") // schema default
}

// WRONG — drifts against the schema default
state.Metric = types.StringPointerValue(apiResp.Metric) // nil → null ≠ "cost"
```

> **Linter:** `defaultdrift` — flags `PointerValue` usage on fields with schema defaults in Read-path mapping functions.

### Request Builders and IsUnknown()

In `toCreateRequest` / `toUpdateRequest` and similar request builder functions, `IsUnknown()` guards are only needed for `Optional+Computed` fields **without** a `Default`. For all other fields:

| Field class | `IsUnknown()` needed? | Why |
|---|---|---|
| Required | No | User must set it — always Known |
| Optional (no Computed) | No | Known or Null, never Unknown |
| Optional+Computed **with Default** | No | Default resolves at plan time |
| Optional+Computed **without Default** | **Yes** | May be Unknown at plan time |

For non-pointer value accessors (`ValueString()`, `ValueBool()`, `ValueFloat64()`, `ValueInt64()`), always guard with `IsUnknown()` when the field is Optional+Computed without Default — these accessors return zero values for Unknown, not nil.

**Nullable request fields:** Generated request structs may use `nullable.Nullable[T]` instead of `*T` for fields that support explicit null clearing. Use `valueToNullable(val)` for concrete values and `pointerToNullable(ptr)` for pointer values. See the [go-conventions](../go-conventions/SKILL.md#nullable-type-helpers-nullablenullablet) skill for the full helper reference.

> **Warning (Unknown State pointers):** Be extremely careful with `.ValueStringPointer()` (or equivalent accessor methods) on framework attribute values. If the framework attribute has an `Unknown` state, `.ValueStringPointer()` returns a pointer to a **zero value** (e.g. `*""` or `*0`), NOT `nil`. If you pass this zero value pointer to `pointerToNullable()`, it will mark the `Nullable` as explicitly specified rather than `null`/omitted. Always guard access with `!plan.Attribute.IsUnknown()` for `Optional+Computed` fields before using their pointer methods.

> **Linter:** `requestguard` — flags both redundant guards (dead code) and missing guards (bug risk) in request builder functions.

## Variable Naming

Variable names must match their data source:

- `req.Plan.Get(ctx, &x)` → `x` must be named `plan` (or contain "plan")
- `req.State.Get(ctx, &x)` → `x` must be named `state` (or contain "state")
- `req.State.GetAttribute(ctx, ..., &x)` → no constraint (scalar extraction)

```go
func (r *myResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
    var plan myResourceModel
    resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
}

func (r *myResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
    var state myResourceModel
    resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
}
```

> **Linter:** `crudnaming` — flags mismatches between variable names and data sources.

## Adopting a Spec Change in Existing Code

When `make sync-spec` or `make apply-pr` changes the types of an endpoint that a resource or data source already uses, `make generate` rewrites the models and schemas. The existing code is not rewritten. Check:

1. `go build ./...` finds the production breaks, for example `int` to `*int` when a field becomes optional.
2. `go vet ./internal/provider/` finds the test breaks, which `go build` skips: struct literals of the changed model types in `_test.go` files.
3. Grep the changed field names (`RowCount`, …) across `internal/provider/` and update every use, including the branches a type change makes possible. A field that becomes optional needs a fallback or a null, and its tests need a row without it.
4. Update the hand-written descriptions, the data source's documentation template, and the Pagination Guide when paging changed. Then run `make docs`.
5. Add a CHANGELOG entry for anything user-visible.

## Error Messages

Always include **both** status code and response body in HTTP error messages:

```go
if resp.StatusCode() != 201 {
    resp.Diagnostics.AddError(
        "Error Creating Resource",
        fmt.Sprintf("Could not create resource, status: %d, body: %s",
            resp.StatusCode(), string(resp.Body)),
    )
}
```

> **Linter:** `errformat` checks the detail argument of `AddError` in generic HTTP error branches (`!=` or status ranges). Include the checked response's `StatusCode()` and `Body`, or `status` and `body` for an `etagDeleteResponse`. Specific status checks (`==`) can use a semantic message. A retry that fails with `err != nil` has no new response to report. Missing-resource lookups also need no response body.

### Statuses resource code can see

`DCIRetryClient.Do` returns a response only for 2xx, 3xx, 404, 412 and 425. Every other status becomes an error: 429/502/503/504 (and a `409 idempotency_request_in_progress` on a request with an `Idempotency-Key`) after the retries, the rest as `backoff.Permanent`. A 429/502/503/504 whose Problem Details body says `"retryable": false` is not retried. The error is an `*apiError` (`api_error.go`) with `StatusCode`, `Header` and `Body` fields; its message (`non-retryable error: 403, body: ...`) carries the status and body.

To act on an error status, read the error instead of the message: `problemFromError(err)` (`api_problem.go`) decodes the Problem Details body (`Code`, `Retryable`, `Details`, `RequestID()`), and `asAPIError(err)` gives the status and headers. Branch on `Code`, never on `Title` or `Detail`. The older string markers (`invalidCursorMarker`, `resultsTooLargeMarker`) still work, because the message text is unchanged, but new code should not add more.

So never branch on `StatusCode() == 403` (or any other status outside that list), and never read `JSON403`/`ApplicationproblemJSON500`-style typed bodies for it: the call returns `nil, err`, the `err != nil` branch runs first, and the code you wrote is unreachable. Unit tests that call a helper directly will not catch this. If a resource genuinely needs another status (as 412 and 425 do), add it to the pass-through case in `DCIRetryClient.Do` and its status table in `client.go`.

> **Linter:** `retrystatus` — flags comparisons, `switch` cases and typed-body reads for statuses the retry client never passes through. It reads the pass-through set from `DCIRetryClient.Do`, so it follows that switch.

## Delete 404 Handling

Treat HTTP 404 as success in Delete — the resource is already gone:

```go
if deleteResp.StatusCode() != 200 && deleteResp.StatusCode() != 204 && deleteResp.StatusCode() != 404 {
    // error
}
```

> **Linter:** `delete404` checks direct `Delete` methods and the shared ETag DELETE handler. Exclude `404` or `http.StatusNotFound` from the error condition, or return successfully on that status first. A 404 from an ETag lookup does not cover the DELETE response.

## Read 404 Handling (Externally Deleted Resources)

When Read returns 404, the resource was deleted outside Terraform. Call `RemoveResource()`:

**Two-part pattern:**

1. In `populateState`: Set `state.Id = types.StringNull()` on 404
2. In `Read` method: Check for null ID and call `RemoveResource()`

```go
// In populateState:
if httpResp.StatusCode() == 404 {
    state.Id = types.StringNull()
    return  // No error, just mark for removal
}

// In Read method (REQUIRED):
resp.Diagnostics.Append(r.populateState(ctx, &state)...)
if resp.Diagnostics.HasError() {
    return
}
if state.Id.IsNull() {
    resp.State.RemoveResource(ctx)
    return
}
resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
```

> **Linter:** `read404` — flags Read methods that don't call `RemoveResource`.



## Configure

The provider hands every resource and data source an `*apiClients` holding the v1 client (`clients.v1`, package `models`) and the v2 client (`clients.v2`, package `modelsv2`). Both share one transport, token, User-Agent and `X-Tenant-Id`. Get them through the helper of your kind (`provider_data.go`), which holds the "Unexpected Resource/Data Source Configure Type" diagnostic:

```go
func (r *myResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
    clients, diags := resourceClients(req.ProviderData) // dataSourceClients in a data source
    resp.Diagnostics.Append(diags...)
    if clients == nil {
        return
    }
    r.client = clients.v1 // clients.v2 for an endpoint of the v2 spec
}
```

Never type-assert `req.ProviderData` yourself, and never build a client in `Configure`. `ProviderData` is untyped, so a wrong assertion compiles; `TestProviderConfigureContract` configures every registered resource and data source to catch it. In unit tests, pass `ProviderData: &apiClients{v1: client}`.

> **Linter:** `configuretype` — flags a resource calling `dataSourceClients` (or the wrong summary string), and the reverse.

## v2 endpoints

Every new endpoint is in the v2 spec (`OpenAPI/openapi_spec_v2.yml`, api-specs `external-api-v2`). The spec is changed only with `make sync-spec-v2 VERSION=<release>`; the resource or data source goes into `OpenAPI/v2/resources.yml` / `OpenAPI/v2/datasources.yml` and `make generate-v2` builds its schema and client operations.

- **Client:** `clients.v2` from `Configure` (above). There is no separate constructor.
- **Errors:** v2 errors are RFC 9457 Problem Details. Show them with `apiErrorDetail("Could not create the thing", err)`, which renders title, detail, status, code, field details and the request ID, instead of the raw body. To branch on the error, decode it: `if problem, ok := problemFromError(err); ok && problem.Code == "onboarding.connection_exists" { ... }`.
- **Headers come from the operation, not the HTTP method.** Set the per-request headers (`Idempotency-Key`, `If-Match`) exactly where the generated `...Params` struct of the operation declares them; a field that is not there must not be invented, and the resource keeps no state for it. Leave `XTenantId` nil: every v2 operation declares the optional `X-Tenant-Id`, but the shared request editor sets it from the provider's `customer_context`. Examples from the onboarding API follow.

  | Operations | `Idempotency-Key` | `If-Match` |
  |---|---|---|
  | Cloud Connect AWS / GCP / Azure: create | yes | no |
  | Cloud Connect and Azure billing subscriptions PATCH and DELETE, AWS billing accounts DELETE | yes | yes (strong `etag`) |
  | GCP billing accounts: create, DELETE; Azure billing: create, `enable-amortized-cost` | yes | no (GCP billing accounts have no `etag`) |
  | `.../requirements` and `.../actions/verify` POSTs | no | no |

- **`Idempotency-Key`**, where the operation declares it: mint it once per request with `newIdempotencyKey()` (`idempotency.go`) and put it in the generated params. Transport retries (429, 502–504, 409 `idempotency_request_in_progress`) resend the same request and key, which is what makes them safe. A request you change (a new `If-Match` after a 412) needs a new key: the API fingerprints the request and answers a reused key with a different request with `422 idempotency_key_reused`.
- **Refusals that clear by themselves** (IAM access that has not propagated, a busy account): wrap the call in `retryOnProblemCodes(ctx, []string{"<service>.<code>"}, func(key string) error {...})`. It retries only 4xx refusals with a listed code and `"retryable": true` (never a 5xx, which does not guarantee the request had no effect), waits `Retry-After` or `problemRetryInterval`, and passes a new key per attempt, because the API's idempotency store replays a refused response for the same key for 24 hours. List codes deliberately: some retryable codes last far longer than an apply should wait.
- **`If-Match`** uses the strong ETag from the response. Report a stale PATCH (HTTP 412) as a conflict so a concurrent change cannot be overwritten. GCP billing DELETE has no `If-Match` and uses only its busy-response policy.
- **DELETE with `If-Match`** uses `deleteWithETagRetry(ctx, id, state.Etag.ValueString(), op)` from `delete_etag.go`. Append the returned diagnostics. Pass an empty ETag to force an initial GET for AWS Billing, where background work can advance the revision.
  - Set `etagDelete.currentEtag` to the resource's lookup method. Return `found=false` without errors for 404. Report missing or empty ETags and other lookup failures as diagnostics. The helper also rejects an empty ETag before issuing a DELETE, including after a 412.
  - In `deleteWith(ifMatch)`, build the endpoint's generated params with the supplied ETag and return the response status and body or the client error. Mint a fresh key inside the callback with `newIdempotencyKey()` or use the key supplied by the endpoint's problem-code retry helper. A busy retry keeps the same ETag.
  - Supply `summary` and `detail` for the resource. Use `errorDetail` for special API errors such as blocked AWS billing deletes. This formatter also handles context cancellation. The helper accepts 200, 204 and 404, refetches once on 412, and reports the final status and body if the retry also fails.
  - `delete404` and `errformat` check the final `etagDeleteResponse` in `deleteWithETagRetry`. Keep the 404 exemption and the `resp.status` and `resp.body` error detail in the helper. Callers only need to pass through the response and propagate the diagnostics.
- **PATCH** bodies are `application/merge-patch+json`: use the generated `...WithApplicationMergePatchPlusJSONBody` method. An omitted key is untouched and `null` removes it (nullable fields are `nullable.Nullable`).

## Interface Satisfaction Style

Use `(*type)(nil)` nil-cast style for compile-time interface checks:

```go
// CORRECT
var _ resource.Resource = (*myResource)(nil)
var _ resource.ResourceWithConfigure = (*myResource)(nil)

// WRONG
var _ resource.Resource = &myResource{}
```

> **Linter:** `interfacestyle` — flags `&type{}` in interface checks.

## Timeout Support

All resources and data sources must include timeout support. This is a two-layer architecture:

| Layer | Controls | Default |
|-------|----------|---------|
| **Request timeout** (provider `request_timeout`) | Individual HTTP request | `DefaultRequestTimeout` |
| **Operation timeout** (resource `timeouts = {}`) | Entire Terraform operation incl. retries | `Default{Create,Read,Update,Delete}Timeout` |

> **Source of truth:** all five defaults are defined in `internal/provider/timeouts.go`, which
> also documents the ordering invariant they must satisfy
> (`operation timeout > request timeout > the API's 120s edge timeout`) and enforces it at compile
> time. Never write a literal duration at a call site — read the values from there.

### For Resources (3 steps)

**Step 1:** Add `Timeouts` field to model:

```go
import "github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"

type myResourceModel struct {
    resource_my.MyResourceModel
    Timeouts timeouts.Value `tfsdk:"timeouts"`
}
```

**Step 2:** Add `timeouts` to schema:

```go
resp.Schema.Attributes["timeouts"] = timeouts.Attributes(ctx, timeouts.Opts{
    Create: true, Read: true, Update: true, Delete: true,
})
```

> **CRITICAL:** Forgetting this step causes runtime errors (not compile errors).

**Step 3:** Wrap CRUD methods with `context.WithTimeout`:

```go
createTimeout, diags := plan.Timeouts.Create(ctx, DefaultCreateTimeout)
resp.Diagnostics.Append(diags...)
if resp.Diagnostics.HasError() { return }
ctx, cancel := context.WithTimeout(ctx, createTimeout)
defer cancel()
```

Use the matching constant for each operation: `DefaultCreateTimeout`, `DefaultReadTimeout`,
`DefaultUpdateTimeout`, `DefaultDeleteTimeout`.

> `resp.Diagnostics.HasError()` is the right check at an entry point like this. A helper
> that runs after other independent helpers (a validator) checks only the diagnostics of
> its own call instead; see [implement-validator](../implement-validator/SKILL.md#ordering-and-helpers).

### For Data Sources

Same pattern, simpler — only Read timeout. Use `datasource/timeouts` import (not `resource/timeouts`).

### Common Pitfalls

1. **Schema/struct mismatch** — model has `Timeouts` but schema doesn't → runtime error
2. **Wrong import** — resources use `resource/timeouts`, data sources use `datasource/timeouts`
3. **Nested attribute syntax** — users write `timeouts = { create = "10m" }` with `=`, not `timeouts { ... }`
4. **Literal duration as the default** — never `plan.Timeouts.Create(ctx, 5*time.Minute)`. Use the
   named constant from `internal/provider/timeouts.go` so the defaults stay changeable in one place
   and the ordering invariant holds.

> **Linter:** `timeoutcheck` — flags CRUD methods missing `context.WithTimeout`, and literal
> durations passed as a `Timeouts.*` default.

## API Authentication

All DoIT API requests require:

1. **Bearer token** in the `Authorization` header
2. **Customer context** via the `X-Tenant-Id` header — **only** when using a DoiT
   employee token. Set it to the target customer ID. Regular-user tokens must not
   send it (the customer is derived from the token).

```bash
# Regular user — no customer context header:
curl -X GET \
  "${DOIT_HOST}/analytics/v1/budgets" \
  -H "Authorization: Bearer ${DOIT_API_TOKEN}" \
  -H "Accept: application/json"

# DoiT employee — scope to a customer with the X-Tenant-Id header:
curl -X GET \
  "${DOIT_HOST}/analytics/v1/budgets" \
  -H "Authorization: Bearer ${DOIT_API_TOKEN}" \
  -H "X-Tenant-Id: ${DOIT_CUSTOMER_CONTEXT}" \
  -H "Accept: application/json"
```

| Account Type | `X-Tenant-Id` header | Use Case |
|-------------|----------------------|----------|
| DoiT Employee | **REQUIRED** | Access any customer's resources |
| Regular User | **MUST NOT set** | Access only own customer |

> Historical note: this customer context was formerly passed as a
> `customerContext` query parameter. The API migrated to the `X-Tenant-Id`
> header; the query parameter is no longer used.
