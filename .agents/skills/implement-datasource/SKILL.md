---
name: implement-datasource
description: How to add or modify a Terraform data source in this provider. Covers scaffolding, unknown input handling, list data sources with pagination, and API response validation.
---

# Implement Data Source

Step-by-step guide for adding a new data source or modifying an existing one. Before starting, also read the [implementation-conventions](../implementation-conventions/SKILL.md) skill for shared patterns. When adding or changing validation, also read [implement-validator](../implement-validator/SKILL.md).

## Step 1: Add to datasources.yml

Add the data source to `OpenAPI/v2/datasources.yml` for v2 endpoints or `OpenAPI/1_tfplugingen-openapi/datasources.yml` for v1 endpoints:

```yaml
data_sources:
  my_resource:
    read:
      path: /service/v1/my-resources/{id}
      method: GET
```

The read operation's path parameters become the data source's required inputs, so an `{id}` item path gives the data source a required `id` that merges with the response `id`. A resource-named parameter (`{myResourceId}`) would make `my_resource_id` the input instead; that is an upstream finding (see [evaluate-api](../evaluate-api/SKILL.md), Step 3).

## Step 2: Generate Code

Run `make generate-v2` for v2 endpoints or `make generate` for v1. The respective clients are generated in `models/v2/models_gen.go` and `models/models_gen.go` under `internal/provider/`. See [v2 endpoints](../implementation-conventions/SKILL.md#v2-endpoints) for client selection and concurrency handling.

This generates the schema and model types in `internal/provider/datasource_<name>/`.

## Step 3: Scaffold the Data Source

**Always use the scaffold command** — do NOT write from scratch:

```bash
go run github.com/doitintl/terraform-plugin-codegen-framework/cmd/tfplugingen-framework scaffold data-source \
  --name <name> \
  --output-file <name>_data_source.go \
  --package provider \
  --output-dir internal/provider
```

> **NOTE:** `--output-file` must be the **basename only** (e.g., `<name>_data_source.go`), not a full path.

Required interface declarations (verify in scaffolded file):

```go
var _ datasource.DataSource = (*myDataSource)(nil)
var _ datasource.DataSourceWithConfigure = (*myDataSource)(nil)
```

## Step 4: Implement the Data Source

### Mapping Convention

When a resource and a singular data source or list item have the same Terraform
type, reuse the resource's `mapXxxToModel` through `generated_value_convert.go`.
The generated packages have distinct Go types. Converting through a Terraform
value rebuilds nested objects and collections in the destination package.
See `custom_metric.go` and the singular and plural custom metric data sources.

1. In the resource companion file, add `xxxAttrTypes(ctx)` using
   `schemaAttrTypes` on the generated resource schema. Add `xxxTerraformValue`
   with the callback signature of `convertGeneratedList`. Call `mapXxxToModel`
   on a fresh resource model so prior state cannot affect the API values.
   Pass only the embedded generated model to `generatedModelTerraformValue`.
   This keeps the resource's timeouts out of the conversion.
2. In `Read`, keep request handling, response validation, filtering and pagination
   in the data source. Append diagnostics at each step and return on errors
   before writing state.
3. Add the family to `schemaParityCases` for `TestDataSourceSchemasMatchResource` in
   `generated_value_convert_internal_test.go`. Compare the generated resource
   attributes with the singular schema and, where available, the list item type.

For a singular response, convert into the embedded model so the data source
retains its configured timeouts.

```go
tv, diags := customMetricTerraformValue(ctx, apiResp.JSON200, customMetricAttrTypes(ctx))
resp.Diagnostics.Append(diags...)
if resp.Diagnostics.HasError() {
    return
}
targetTypes := schemaAttrTypes(datasource_custom_metric.CustomMetricDataSourceSchema(ctx).Attributes)
resp.Diagnostics.Append(convertGeneratedModel(ctx, tv, targetTypes, &data.CustomMetricModel)...)
if resp.Diagnostics.HasError() {
    return
}
```

For a list, build the source attribute types once per read. The converter
preserves item order and returns a known empty list for zero items.

```go
items, diags := convertGeneratedList(ctx, res.items, datasource_custom_metrics.ItemsValue{}.Type(ctx),
    customMetricAttrTypes(ctx), customMetricTerraformValue)
resp.Diagnostics.Append(diags...)
if resp.Diagnostics.HasError() {
    return
}
data.Items = items
```

Handle intentional differences explicitly. For example, `user_notification`
seeds the singular model's `user_id` from the request path. The plural data
source keeps it on the outer model and removes it from each item's values
and a copy of the attribute types. Use `generatedModelTerraformValueWithout`
with explicit names for these projections. Never mutate the shared source types.
Record each omission in the parity test's `withoutSingular` or `withoutItems`
and cover the behavior in a read test.

Compare the effective schema when the resource customizes generated fields
(as `user` does). If only nested elements agree, compare those types and
keep the collection semantics of each endpoint. For example, label
assignments are a set on the resource and a list on the data source.

When a list item adds a field, extend a fresh resource attribute map once
before calling `convertGeneratedList`. In the callback, embed the generated
resource model in a struct with the additional `tfsdk` field. Declare the
field and its type in the parity test's `extraItems`. See `owner` in
`alerts_data_source.go`.

A fresh resource model gives dimensions their canonical spelling, but a
resource import can apply defaults that the data source must leave null.
When the two differ, keep `mapXxxToModel` as the resource entry point and
share the mapping in `mapXxxToModelFor` with an explicit `mappingTarget`.
Use `resourceMapping` for the resource and `dataSourceMapping` for the
data source. Check omitted and explicit values through `Read` with
`readDataSourceFixture`. For extra API calls, use `readTestDataSource`
with a server that verifies the requests, as in the allocation tests.

For a distinct API representation, such as a list of summaries, keep dedicated
mapping in `_data_source.go` or a companion file. Reuse matching nested
values with `convertGeneratedAttrValue` and test their Terraform types
in the parity case’s `nested` map, as for budget scopes. `TestGeneratedConversionCoverage` checks the generated destination of each conversion. Simple scalar
assignments can stay inline in `Read`.

### Singular and plural data sources without a resource

Use the singular generated model as the source for `convertGeneratedList`
when the item types agree. Adapt distinct API response types to one shared
mapper. Keep request IDs and list metadata in their own reads. For example,
`commitment` keeps the requested ID while each `commitments` item uses the
API's nullable ID.

For a summary, map the common fields once, fill detail fields only on GET,
and project the list item with `generatedModelTerraformValueWithout`.
Initialize omitted collection fields (list, set, or map) on the source model
with typed nulls before conversion. See `ps4c_gcp_billing_account.go`. For a nested match,
share the attribute builder with both generated constructors, as in
`ps4c_gcp_recommendation.go`.

Register the source and item types in `TestDataSourceSchemasMatchResource`.
Record omissions and extra fields explicitly. Keep distinct semantics local.
For example, the singular dimension normalizes the configured ID and type
aliases while the dimensions list exposes the API spelling.

### Input schemas derived from a resource

A data source can build its input schema from a resource's schema, as `doit_report_query` builds its `config` from `doit_report`. Data source attributes have no `Default`, so an omitted defaulted input stays **null** in state while the API runs with its default. This is intended for an input-only configuration: state shows what was configured. Do not "fix" it by filling in the default. Say it in the attribute's description (`excludePartialIntervalsQueryNote`, `report_exclude_partial_intervals_schema.go`) and pin it with a state check that expects `knownvalue.Null()`.

### Implementation

- Use `*models.ClientWithResponses` (v1) or `*modelsv2.ClientWithResponses` (v2 spec) for the client, taken from `dataSourceClients(req.ProviderData)` in `Configure` (see [implementation-conventions](../implementation-conventions/SKILL.md#configure))
- Use generated constructors (`NewXxxValue()`) for nested objects
- Add timeout support (see [implementation-conventions](../implementation-conventions/SKILL.md#timeout-support))

### Unknown Input Handling

When data source configuration contains an unknown value, Terraform Core versions covered by this provider's acceptance suite (`> 1.10`) defer the read until apply and mark the complete data source result unknown. This is the normal practitioner-facing planning behavior; Core does not ordinarily call `ReadDataSource` with that configuration.

The plugin protocol nevertheless permits a client to pass unknown configuration to `ReadDataSource`. Keep a defensive unknown guard before request construction and API calls so direct protocol clients or future execution paths cannot turn unknown values into zero-value request parameters or perform premature I/O.

**Scalar inputs** — check with `IsUnknown()`:

```go
if data.Id.IsUnknown() {
    data.Result = types.StringUnknown()
    resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
    return
}
```

**Composite inputs** (lists, maps, objects) — use `IsFullyKnown()`:

```go
if !req.Config.Raw.IsFullyKnown() {
    data.Id = types.StringUnknown()
    data.Results = types.ListUnknown(elemType)
    resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
    return
}
```

A list can be known while containing unknown elements (e.g., `resources = [some_resource.id]`), which `IsUnknown()` on the list itself would miss.

When `timeouts` is the only configurable attribute, use the same
`!req.Config.Raw.IsFullyKnown()` guard. An unknown `timeouts` object or
an unknown `timeouts.read` must defer the request. Keep the timeout
configuration intact and write typed unknowns for all results.

If the defensive fallback writes state, it must predict what a real read of the same configuration writes:

- Every value the read takes from the API is `Unknown`, not `Null`. `Null` means "this value does not exist" while `Unknown` means "not yet determined." That includes every computed-only attribute, not just the main list.
- Every value the read leaves as configured stays as configured, known, unknown or null. An omitted Optional+Computed filter that the API never echoes stays null, because a real read leaves it null.
- If a successful read fills an omitted Optional+Computed input from the response or a default, mark it unknown on deferral and preserve explicit values. For example, a GCP recommendation read fills in omitted `region` and `granularity`.

Decide each attribute from what this data source's own read writes, not from its schema class. `Optional+Computed` covers both cases: a filter is an input the read keeps, while `page_token` in a list data source is a result, because every read replaces it (see [Unknown guard](#unknown-guard)).

> **Linter:** `unknownguard` — flags data source `Read` methods missing a defensive unknown-configuration guard. For list data sources (`max_results`, `page_token` and `row_count`) it also requires a `!req.Config.Raw.IsFullyKnown()` guard (alone or ORed with other conditions; an ANDed or inverted check lets unknown configuration through) as a statement of the `Read` body itself, not nested in another branch, that sets `PageToken` and `RowCount` unknown unconditionally and ends with `return`. Otherwise it checks guard presence only.

### API Response Validation

Validate both status code and parsed response body:

```go
if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
    resp.Diagnostics.AddError(
        "Error Reading Resource",
        fmt.Sprintf("status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)),
    )
    return
}
```

The generated client only populates `JSON200` when the response `Content-Type` is JSON.

This check only sees 2xx, 3xx, 404, 412 and 425: the provider's retry client turns every other status into an error (see [Statuses resource code can see](../implementation-conventions/SKILL.md#statuses-resource-code-can-see)). To give a hint for another status, read it from the error in the `err` branch: `asAPIError(err)` gives the status, and `problemFromError(err)` the Problem Details `Code` (see [Statuses resource code can see](../implementation-conventions/SKILL.md#statuses-resource-code-can-see)). Older code matches the message instead, the way `resultsTooLargeMarker` (`report_async.go`) handles a 413; that still works, but do not add new markers:

```go
const invalidCursorMarker = "non-retryable error: 400"

apiResp, err := d.client.ListThingsWithResponse(ctx, params)
if err != nil {
    detail := fmt.Sprintf("Unable to read things: %v", err)
    if strings.Contains(err.Error(), invalidCursorMarker) && params.PageToken != nil {
        detail += "\nThe page_token may be invalid or expired."
    }
    resp.Diagnostics.AddError("Error Reading Things", detail)
    return
}
```

A `StatusCode() == 400` branch compiles and passes a unit test built on a plain `models.NewClientWithResponses`, but never runs in the provider. Test it through the retry client (see the testing skill, [Unit Test HTTP Mocking](../testing/SKILL.md#unit-test-http-mocking-with-httptestnewtestserver)).

### Computed-Only List Attributes

Always return an empty list `[]` instead of `null` for computed-only list attributes. Returning `null` causes errors when consumers iterate (e.g., `for_each`, `for` expressions):

```go
// CORRECT — empty list is safely iterable
emptyList, diags := types.ListValueFrom(ctx, elemType, []MyValueType{})
data.Items = emptyList

// WRONG — causes "Iteration over null value" errors
data.Items = types.ListNull(elemType)
```

## Step 5: Register the Data Source

Add to `provider_registry.go` in the `DataSources()` method.

Register the Terraform name without `doit_` in exactly one
[shared data source test suite](../testing/SKILL.md#data-source-contract-test).
Use `listDataSourceCases` for schemas with both `max_results` and `page_token`.
Use `dataSourceContractCases` for all other data sources, including unpaged
collections. Supply a minimal valid configuration and the expected HTTP method
and path. Identify any `Optional+Computed` results or echoed inputs according
to what a successful read writes.

## Step 6: Add Tests and Examples

- Run the shared contract and pagination tests. Keep endpoint-specific unit tests in `<name>_data_source_internal_test.go` for behavior beyond the shared cases, such as mapping, nested inputs and problem-specific diagnostics.
- Acceptance test file: `internal/provider/<name>_data_source_test.go`
- Example: `examples/data-sources/doit_<name>/data-source.tf`
- Follow the [test naming and file conventions](../testing/SKILL.md#testacc-naming--single-entity-file-convention) and reuse [shared helpers](../testing/SKILL.md#shared-test-helpers). Run `make test` and `make testacc-affected`.
- Document new variables in `.envrc.example`. Use `.envrc.local` for the main tenant. For [onboarding](../testing/SKILL.md#onboarding-acceptance-tests), use `.envrc.onboarding` and run the cloud-specific onboarding target.
- **Always `terraform apply` every example at least once** to verify (see [Applying an example](#applying-an-example))

### Applying an example

Examples have no `terraform` block, so on their own Terraform resolves `doit` to `hashicorp/doit`. Apply one against a locally built provider in a scratch directory:

```bash
go build -o "$PWD/terraform-provider-doit" .
scratch=$(mktemp -d)
cat > "$scratch/dev.tfrc" <<TFRC
provider_installation {
  dev_overrides {
    "doitintl/doit" = "$PWD"
  }
  direct {}
}
TFRC
cat > "$scratch/providers.tf" <<'TF'
terraform {
  required_providers {
    doit = { source = "doitintl/doit" }
  }
}
TF
cp examples/data-sources/doit_<name>/data-source.tf "$scratch/"
(cd "$scratch" && TF_CLI_CONFIG_FILE="$scratch/dev.tfrc" terraform apply)
```

With `dev_overrides` there is no `terraform init` step; Terraform warns that the override is active, which confirms it uses the local binary. `make validate-examples` (`scripts/validate_examples.sh`) sets up the same override, but only runs `terraform validate`. Data source examples only read, so applying them against the test tenant is safe; for resources, apply and then destroy.

## Step 7: Generate Docs

```bash
make docs
```

---

## List Data Sources (Plural Endpoints)

List data sources (e.g., `doit_budgets`, `doit_allocations`) return arrays of items. Their user-facing contract is the Pagination Guide (`templates/guides/pagination.md`, rendered to `docs/guides/pagination.md`). Read it first, and add a new paged data source to its table.

### Smart Pagination

`max_results` set reads a single page; omitted, every page is fetched.

| | `max_results` set (single page) | `max_results` omitted (auto) |
|---|---|---|
| Requests | one, from `page_token` if set | every page, from `page_token` if set |
| `page_token` in state | the API's next token; null after the last page | null |
| `max_results` in state | as configured | null |
| `row_count` | see [Row Count](#row-count) | see [Row Count](#row-count) |

Each computed attribute means the same in every mode. `page_token` in state is always the token of the next page, and after reading every page there is none. A configured `page_token` is where the read starts; it is not kept in state.

Delegate pagination to `paginateList` (`list_data_source_pagination.go`), passing the endpoint's `listRowCountKind`:

```go
if !data.MaxResults.IsNull() {
    params.MaxResults = new(data.MaxResults.ValueInt64())
}

res, ok := paginateList(
    data.MaxResults, data.PageToken, listRowCountTotal,
    func(pageToken *string) ([]models.Item, *string, *int64, bool) {
        params.PageToken = pageToken
        apiResp, err := d.client.ListItemsWithResponse(ctx, params)
        if err != nil {
            resp.Diagnostics.AddError("Error Reading Items", fmt.Sprintf("Unable to read items: %v", err))
            return nil, nil, nil, false
        }
        if apiResp.StatusCode() != 200 || apiResp.JSON200 == nil {
            resp.Diagnostics.AddError(
                "Error Reading Items",
                fmt.Sprintf("status: %d, body: %s", apiResp.StatusCode(), string(apiResp.Body)),
            )
            return nil, nil, nil, false
        }
        page := apiResp.JSON200
        return page.Items, page.PageToken, nullableToPointer(page.RowCount), true
    },
)
if !ok {
    return
}
data.RowCount = res.rowCount
data.PageToken = res.pageToken
data.MaxResults = res.maxResults
```

- **Query parameters.** Populate `params.MaxResults` (and any auto-mode page size override, such as `alert_slack_channels`'s `new(500)`) before calling `paginateList`. Leave `params.PageToken` to `fetch`, which receives the starting token (or `nil`) on the first call and each next token in auto mode.
- **API call style.** Call the client inline inside `fetch` (consistent across all smart-paginating data sources), and keep endpoint-specific error hints in pure helper functions (e.g. `paginationTokenProblemHint`, `cloudconnectV2ListHint`, `slackChannelsRequestError`) rather than extracting single-caller `listPage` wrappers.
- **End of the list.** `paginateList` stops only when `nextPageToken` is `nil` or `""`. A page can be empty while the token is set, for example when the API stops after scanning a fixed number of slices and a filter removed every item it scanned; `paginateList` continues past empty intermediate pages automatically.
- **Envelope types.** Read the generated response type in `models/models_gen.go` before writing the `fetch` closure. `rowCount` is `*int`, `*int64`, `nullable.Nullable[int64]` or a required `int64` depending on the endpoint, and `pageToken` can be `nullable.Nullable[string]`. Pass `nullableToPointer(...)` for nullable fields and `&page.RowCount` for a required one (`paginateList` infers both `Item` and `Count`).

### Row Count

`row_count` has one meaning per data source, chosen from what the endpoint's `rowCount` counts. The spec wording is not reliable for this: `allocations`, `labels` and `annotations` describe "the total number … in the result set" and return the page size. Measure the endpoint on the test tenant before choosing: send one request with a small `maxResults` (2) and compare its `rowCount` with a full crawl (see the evaluate-api skill, [Pagination Support](../evaluate-api/SKILL.md#step-8-pagination-support-list-endpoints)).

| Kind (`listRowCountKind`) | API `rowCount` | Single page | Auto |
|---|---|---|---|
| `listRowCountTotal` | the total across pages, the same on every page | `listRowCount(api, len(page))` | `listRowCount(first page's api, len(all))` |
| `listRowCountPage` | the items in this response | `listRowCount(api, len(page))` | `len(all)` |
| `listRowCountTotalUnlessPaged` | the total, sent only when one request saw every item | the API value, or **null** | `len(all)` |

- Pass `listRowCountTotal`, `listRowCountPage`, or `listRowCountTotalUnlessPaged` directly to `paginateList`; it implements all three modes in both single-page and auto-pagination mode. Single-page-only data sources (such as `cloud_incidents`) call `listRowCount` (`list_data_source_pagination.go`) directly.
- Use `listRowCountTotalUnlessPaged` only when the spec says the count is unknown when paged. A page size reported as a total is worse than no total.
- Record the kind in the shared test table (see the testing skill, [List Data Sources](../testing/SKILL.md#list-data-sources)) and in the Pagination Guide's table.

### Unknown guard

```go
// The results are not yet known. page_token is one of them in every mode:
// a read replaces it with the next page's token, or null. The inputs stay
// as configured.
if !req.Config.Raw.IsFullyKnown() {
    data.Items = types.ListUnknown(datasource_things.ItemsValue{}.Type(ctx))
    data.RowCount = types.Int64Unknown()
    data.PageToken = types.StringUnknown()
    resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
    return
}
```

Set every other computed-only attribute unknown too (`risk_aggregations`, `total_count`, …). Leave `max_results`, filters and every other input as configured, and don't turn a null one into unknown. Use `IsFullyKnown()`, not a list of `IsUnknown()` checks, which misses any input it doesn't name, `timeouts` included.

### Descriptions

The generated `max_results`, `page_token` and `row_count` descriptions come from the API envelope and are written for API clients ("Use the page tokens to iterate through the entire collection", "MAY return `null`"). Replace them in `Schema()`:

```go
s := datasource_things.ThingsDataSourceSchema(ctx)
resp.Diagnostics.Append(setListPaginationDescriptions(ctx, &s, listRowCountTotal, "")...)
```

The helper type-asserts the three attributes with checked assertions (`forcetypeassert` is enabled) and sets the text for the row-count kind. The `max_results` text ends with what its validators enforce ("Value must be between 1 and 500."), since the generated text it replaces was often the only place the range was documented. A limit the spec only states in prose, without `minimum`/`maximum`, has no validator; state it in the data source's description (`extended_metrics`). Its last argument is appended to the `page_token` description, for what only this endpoint's tokens do: a token that only works with the filters it was returned for, or one that expires (see `composer_recipes_data_source.go`). Don't drop such details from the generated text; move them into the note. Other endpoint details, such as a maximum page size, belong in the data source's description. A data source that never auto-paginates uses `setSinglePageListPaginationDescriptions`. Back each statement with a test.

### Examples that chain `page_token`

A null `page_token` together with `max_results` reads the **first** page. So once the first page is also the last one, a second data source fed from its token starts over at the beginning. Create a chained read only while there is a token, and read its outputs with `one()`:

```hcl
data "doit_things" "page2" {
  count       = data.doit_things.page1.page_token != null ? 1 : 0
  max_results = 5
  page_token  = data.doit_things.page1.page_token
}

output "page2_token" {
  value = one(data.doit_things.page2[*].page_token)
}
```

### Mapping API Types to Generated Values

When [resource mapping reuse](#mapping-convention) does not apply, use
`NewXxxValue()` constructors with `map[string]attr.Value{}`.

```go
budgetVal, diags := datasource_budgets.NewBudgetsValue(
    datasource_budgets.BudgetsValue{}.AttributeTypes(ctx),
    map[string]attr.Value{
        "id":          types.StringPointerValue(budget.Id),
        "budget_name": types.StringPointerValue(budget.BudgetName),
        "amount":      float64DecimalPointer(budget.Amount),
    },
)
```

### Type Handling Tips

1. **Pointer vs Non-Pointer**: Check `models_gen.go` — pointer (`*string`) → `types.StringPointerValue()`, non-pointer → `types.StringValue()`
2. **Nullable fields**: `nullable.Nullable[T]` → wrap with `nullableToPointer()` before passing to `types.XxxPointerValue()`. Example: `types.StringPointerValue(nullableToPointer(resp.Field))`
3. **Enum Types**: Convert to string first — `types.StringValue(string(s.Mode))`
4. **Floats**: Map API floats with `float64Decimal`, `float64DecimalPointer` and `float64DecimalList` (`float64_decimal.go`), never `types.Float64Value`, `types.Float64PointerValue` or `types.ListValueFrom(ctx, types.Float64Type, ...)`; see [go-conventions](../go-conventions/SKILL.md#floats-from-the-api)
5. **Nested Lists**: Create helper functions to map nested structures

### Common Mistake

Generated schema field names match the API's JSON tags in snake_case, NOT arbitrary Terraform conventions. Verify names against `datasource_<name>/<name>_data_source_gen.go` and `models/models_gen.go`.
