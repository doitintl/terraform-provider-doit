---
name: evaluate-api
description: Evaluate a DoiT API endpoint or API spec PR for Terraform provider compatibility. Run the code generation pipeline as a test, check path parameters, reserved attribute names, schema composition, CRUD support, response behavior, field normalization, and identify spec issues. Do NOT fix issues in the OpenAPI spec and do NOT work around them — flag them upstream.
---

# Evaluate API Endpoint

Use this skill when evaluating a new DoiT API endpoint for Terraform resource or data source compatibility. This applies when an endpoint is being planned, is in draft (including a `doiteng/api-specs` pull request), or was recently added.

## Scope: new contracts vs. legacy endpoints

The checks below describe what a **new or changed API contract** must provide. They are not a description of every endpoint the provider already supports. Many endpoints predate the provider, and some shipped resources carry provider-side workarounds for them: `asset` (no DELETE), `customer` (import-only, create mapped to PATCH; see Step 5), `user` (read mapped to PATCH), `sharing` and `active_theme` (PUT singletons), `datahub_dataset` (`{name}` key), unpaginated lists. **Do not cite those as precedent** for a new contract, and do not hold a new contract to their shape.

For a legacy endpoint whose contract will not change (frozen v1 content), the API owner has to confirm that it is frozen. The verdict may then be **Suitable with documented workaround**. Name the workaround and where it lives (hand-written code, never the forbidden list below). For everything else the forbidden workarounds apply without exception.

### Sources of truth

- The DoiT API Design Standards, as vendored in `doiteng/api-ruleset` under `standards/`. §13 "Designing for Terraform Providers" is the chapter that matters, and §7.5 covers identifiers. Cite the section in findings so the API team can look it up.
- The ruleset in `doiteng/api-ruleset`, a [vacuum](https://github.com/daveshanley/vacuum) ruleset pinned by `RULESET_VERSION` in the `GNUmakefile`. Run it first with `make lint-spec` (see Step 1), on the 3.1 source spec. Do not repeat a lint finding as your own; reference its rule id. The rules that decide whether the provider can use a contract:
  - `doit-path-item-param-id` (the item path parameter is `{id}`, parents are never `{id}`), `doit-path-param-id-name` (`{id}` or `{<x>Id}`) and the other `doit-id-*` rules (identifier types and shape);
  - the `doit-terraform-*` rules: `doit-terraform-no-reserved-names`, `doit-terraform-no-reserved-names-nested`, `doit-terraform-no-schema-union`, `doit-terraform-typed-properties`, `doit-terraform-allof-placement`, `doit-terraform-allof-no-sibling-properties`, `doit-terraform-no-freeform-objects`, `doit-terraform-array-items`, `doit-terraform-get-404`, `doit-terraform-delete-204-404`, `doit-terraform-etag-header`, `doit-terraform-if-match-required`, `doit-terraform-write-returns-resource`, `doit-terraform-server-fields-readonly`, `doit-terraform-request-no-readonly`, `doit-terraform-round-trip-fields`, `doit-terraform-read-enum-writable`.

  They check the mechanical items below, but not what only a probe shows (normalization, defaults, pagination behaviour). The release also ships the standards text, in `.cache/api-ruleset/v<version>/standards/` after the first `make lint-spec`, so cite the standards of the pinned version.
- The generator itself (`github.com/doitintl/terraform-plugin-codegen-openapi`, pinned in `go.mod`). When the standards and the generator disagree, the generator decides what works. Report the disagreement, too.

## Critical Rules

This skill **evaluates**. It does not fix, adapt, or compensate. The deliverable is a verdict plus a findings list — never a patched pipeline.

> **NEVER modify the OpenAPI spec (`OpenAPI/openapi_spec_full.yml`, `OpenAPI/openapi_spec_v2.yml`)** — each is a carbon copy of the upstream version and all manual changes WILL be overwritten on the next sync. If there are issues with the spec, flag them as findings.

> **The schema must come from the code generator.** If the generator produces an incorrect, incomplete, or invalid schema, that is a finding — not something to fix locally.

> **An incompatible spec is a BLOCKED verdict, not a puzzle to solve.** Report the incompatibility and stop. A blocked evaluation delivered honestly is a success; a working implementation built on a local deviation from the API contract is a failure.

### Forbidden workarounds

Every item below looks clever and is wrong. If you catch yourself reaching for one, that is the signal to stop and write the finding instead.

| Do not | Why it is wrong |
|--------|-----------------|
| Rename an attribute anywhere in the pipeline | The Terraform attribute permanently diverges from the API contract. The next upstream sync either silently reverts it or double-applies it. |
| Edit `OpenAPI/openapi_spec_full.yml` or `OpenAPI/openapi_spec_v2.yml` | Carbon copies of upstream; overwritten on sync. |
| Edit `OpenAPI/extra_paths.yml`, `OpenAPI/v2/extra_paths.yml` or `tools/extract-inline-schemas` to reshape the schema | Same divergence, hidden one layer deeper where the next reader will not find it. |
| Add an alias or override in the resource or data source configuration under `OpenAPI/1_tfplugingen-openapi/` or `OpenAPI/v2/` to dodge a name | Hides an upstream contract bug behind provider-local config. |
| Hand-edit or post-process a `*_gen.go` file | Regenerated on every `make generate` / `make generate-v2`. |
| Drop or exclude the offending field | Silent data loss — users cannot see a field the API returns. |
| Wrap the object in an artificial nesting level to move a field off the schema root | Invents an API shape that does not exist, purely to defeat a validation rule. |
| Downgrade to "data source only" to sidestep a schema-level problem | Reserved and invalid attribute names apply identically to data sources. This solves nothing. |

The correct output for any of these situations is: **the API contract must change upstream before this endpoint can be implemented.**

## Step 1: Run the Code Generation Pipeline (Test Only)

Use a disposable worktree for the evaluation. Run the commands below from its root and keep the worktree until you have inspected the generated files in the later steps.

```bash
repo=$(git rev-parse --show-toplevel)
scratch=$(mktemp -d)
git worktree add --detach "$scratch/eval" HEAD && cd "$scratch/eval"
```

**Pick the pipeline.** There are two, side by side until the omni cutover:

| The contract lives in | Pipeline | Spec | Config |
|-----------------------|----------|------|--------|
| A v1 service (omni's 3.0.1 spec today, `analytics/v1` and the like) | v1: `make generate` | `OpenAPI/openapi_spec_full.yml` | `OpenAPI/1_tfplugingen-openapi/`, `OpenAPI/extra_paths.yml` |
| A v2 service of the `external-api-v2` aggregate (`auth/v2`, `cloudops/v2`, `tokenomics/v2`, ...), OpenAPI 3.1 | v2: `make generate-v2` | `OpenAPI/openapi_spec_v2.yml` | `OpenAPI/v2/` |

An api-specs PR for a v1 service still goes through the v1 pipeline, as described next. A v2 service is covered under **Evaluating a v2 service** below.

**Get the spec (v1).** Normally the pipeline consumes the OpenAPI 3.0.1 spec in `doiteng/omni`:

```bash
make sync-spec PR=<omni-pr>   # or REF=<branch>; replaces OpenAPI/openapi_spec_full.yml
make apply-pr PR=<omni-pr>    # alternative: three-way merge only the PR's spec changes into the synced spec
```

A contract that exists only as a `doiteng/api-specs` PR has not reached omni yet. Every spec PR publishes its own spec as a pre-release asset, and you can run the pipeline on it directly: copy it to `OpenAPI/openapi_spec_full.yml`. Services whose spec is OpenAPI 3.1 need no conversion to 3.0.1.

```bash
gh release download <service>-<version>-pr.<n> -R doiteng/api-specs -p '<service>-v<major>.yaml'
```

A single-service asset contains only that service's paths, and the pipeline fails for every mapped path the spec lacks (`failed to extract 'alert.create': path '/analytics/v1/alerts' not found in OpenAPI spec`). So reduce `resources.yml`, `datasources.yml` and `OpenAPI/extra_paths.yml` to the endpoint under test first. Make these edits only in the disposable worktree.

**Data-source-only evaluation.** The generator rejects a config with no entries (`at least one object is required in either 'resources' or 'data_sources'`, `github.com/doitintl/terraform-plugin-codegen-openapi/internal/config/parse.go`), and `make generate` runs the resources and the data-sources configuration separately. If the reduced `resources.yml` has no entries, `make generate` stops at that step and never reaches the data source. Run the stages by hand and skip the resources ones:

```bash
go run ./tools/extract-inline-schemas -input OpenAPI/openapi_spec_full.yml -output OpenAPI/openapi_spec_processed.yml \
  -datasources OpenAPI/1_tfplugingen-openapi/datasources.yml -resources OpenAPI/1_tfplugingen-openapi/resources.yml \
  -extra-paths OpenAPI/extra_paths.yml
go run github.com/doitintl/terraform-plugin-codegen-openapi/cmd/tfplugingen-openapi generate \
  -config OpenAPI/1_tfplugingen-openapi/datasources.yml --output OpenAPI/2_tfplugingen-framework/output_datasources.json OpenAPI/openapi_spec_processed.yml
go run github.com/doitintl/terraform-plugin-codegen-framework/cmd/tfplugingen-framework generate \
  data-sources --input OpenAPI/2_tfplugingen-framework/output_datasources.json --output internal/provider
(cd internal/provider/models && go generate .)
```

The last command is `make generate`'s model stage (`oapi-codegen`, `nullable-type: true`). It reads the processed spec, not a generator config, so it is the same for resources and data sources, and it is where an unsupported schema or the missing `nullable.Nullable[T]` shows up in the Go types. Do not skip it. Leave `output_resources.json` alone; it is the previous run's output. A resource-only evaluation runs the first, second and last command unchanged and swaps `datasources.yml`, `output_datasources.json` and `generate data-sources` for the resources ones.

What was checked on a 3.1 spec (`mock-1.0.4`): `type: [X, "null"]`, nullable arrays and objects, `oneOf: [$ref, {type: "null"}]`, `$ref` with siblings and array `examples` give the same Terraform schema and the same `nullable.Nullable[T]` Go types as `nullable: true`. Known limits:

- **Fixed in [#427](https://github.com/doitintl/terraform-provider-doit/pull/427):** `extract-inline-schemas` used to prune a schema referenced only through a component header or component request body, which failed generation for most 3.1 specs (the DoiT shared `RequestID` header triggers it). [#429](https://github.com/doitintl/terraform-provider-doit/pull/429) fixed the mirror case: a parameter used only by unmapped operations kept a `$ref` to a pruned schema, and `oapi-codegen` failed with `map key "X" not found`. On a checkout older than #427 or #429, update first. The pruner now follows `$ref`s through every other components section too (`examples`, `links`, `callbacks`, ...), so none of them is a pipeline incompatibility.
- **Not yet exercised:** `const`, `prefixItems`, `if`/`then`/`else`, numeric `exclusiveMinimum` and a standalone `type: "null"`. For these, what the generator does is known only from its source.
- **Mixed specs:** a 3.1 spec must not also use `nullable: true`. In 3.1 mode `oapi-codegen` ignores it, so the field silently loses `nullable.Nullable[T]`, which the hand-written code relies on.

**Evaluating a v2 service.** `OpenAPI/openapi_spec_v2.yml` is the *public* combined spec (`external-api-v2.yaml`), which only contains operations that are not `x-internal`. While a v2 operation is still internal it is missing from that file, and in `external-api-v2-1.0.1` that was every operation. Evaluate against the `-full` variant instead, kept outside the repo, and never commit its output:

```bash
gh release download external-api-v2-<ver> -R doiteng/api-specs -p external-api-v2-full.yaml -D /tmp/v2-eval   # or a PR's pre-release asset
# add the endpoint under test to OpenAPI/v2/datasources.yml or resources.yml, then:
make generate-v2 V2_SPEC=/tmp/v2-eval/external-api-v2-full.yaml
```

`generate-v2` runs the schema generator only for a config that has entries, so a data-source-only or resource-only evaluation needs no manual stages. It still runs the model stage (`oapi-codegen`), which reads the processed spec `OpenAPI/openapi_spec_v2_processed.yml`. `OpenAPI/v2/*.yml` and `OpenAPI/v2/extra_paths.yml` list only what the provider uses; the `-full` file also carries `x-internal` operations and fields the provider can never ship, so judge only the endpoint under test. `make sync-spec-v2 VERSION=<ver>` replaces the committed public file; use it to refresh the repo's copy, not to evaluate.

When both a 3.1 PR and its 3.0.1 omni projection exist, report a difference between them only if it changes one of two things:
- **What the generator reads:** types, `required`, `nullable`, enums, `format` (including `password` and `set`), `default`, composition, parameter names and locations, declared status codes.
- **Documented behaviour:** ETag wording, validation rules, ordering, normalization.

Extension keys (`x-terraform-*`, `x-doit-*`) and examples are not read by any stage, so a difference there is not drift. `readOnly` and `writeOnly` are not read by the Terraform schema mapper, but `oapi-codegen` uses them: a required property with either flag is generated as a pointer with `omitempty` (`*string`, where the plain required property is `string`), which the hand-written code depends on (`ServiceAccount.customerId`, `internal/provider/service_account.go`). A difference in them between a 3.1 spec and its projection is drift when it changes a generated Go type, so compare the model stage's output (the last command above) before dismissing it.

For such a PR:

1. Run the ruleset against the source spec (the rules need no bundling). Lint the api-specs release or PR asset (`<svc>-v<n>.yaml`; the `-full` variant when the endpoint is still `x-internal`):

   ```bash
   make lint-spec SPEC=<spec>                          # doit-terraform-*, doit-path-*, doit-id-* findings
   make lint-spec SPEC=<spec> ALL=1                    # every finding
   make lint-spec SPEC=<spec> RULESET=ruleset-v1.yaml  # a legacy v1 spec (no Terraform rules)
   ```

   The target downloads the pinned ruleset release into `.cache/` (it needs `gh` access to the private `doiteng/api-ruleset`) and runs vacuum through `go run`, so the first run compiles vacuum, about a minute. It prints the ruleset and vacuum versions it used. Name the ruleset version in the evaluation.

2. Evaluate the rest by reading the spec against the steps below.
3. Run the pipeline on the PR's spec asset, as above. It does not need to wait for the 3.0.1 projection to reach omni.

If the spec for the endpoint is present, run the full code generation pipeline **as a test** — not an actual implementation:

```bash
# 1. Add the endpoint to datasources.yml or resources.yml
# 2. Run the matching pipeline (use make generate-v2 for v2)
make generate
# 3. Inspect the generated output, and the generator log: mapping failures
#    are warnings, not a failed build (see Step 4)
ls internal/provider/datasource_<name>/  # or resource_<name>/
cat internal/provider/datasource_<name>/*_gen.go
```

**What to look for in the generated output:**

- Are all expected fields present?
- Are field types correct (string vs int64 vs bool)?
- Are pointer/non-pointer types correct?
- Are required/optional/computed classifications correct?
- Does the generated schema compile?

**Cleanup after the entire evaluation.** Review the diff and save your findings outside the worktree. Both v2 framework JSON inputs are tracked. Discard only the disposable worktree after confirming it contains just the evaluation changes.

```bash
git status --short
git diff --stat
cd "$repo" && git worktree remove --force "$scratch/eval" && rmdir "$scratch"
```

## Step 2: Reserved and Invalid Attribute Names

Run this immediately after generation, before spending effort on the rest of the evaluation — it is the fastest hard fail, and no amount of downstream work rescues an endpoint that trips it.

Terraform reserves a set of names at the **root** of every resource and data source schema, because a practitioner would otherwise need special configuration syntax to set them. The framework rejects them at schema-validation time.

Source of truth: `github.com/hashicorp/terraform-plugin-framework/internal/fwschema/attribute_name_validation.go`.

| Scope | Reserved names |
|-------|----------------|
| Resource **and** data source root | `connection`, `count`, `depends_on`, `for_each`, `lifecycle`, `provider`, `provisioner` |
| Provider schema root | `alias`, `version` |
| Any attribute, any depth | Must match `^[a-z_][a-z0-9_]*$` — lowercase alphanumerics and underscores, no leading digit, no hyphens, no uppercase |

**Root level only.** `IsReservedResourceAttributeName` returns early for any path with more than one step, so a `provider` field nested inside an object or list element is completely fine. Only names promoted to the schema root collide. This distinction decides whether an endpoint is blocked, so resolve it against the **generated schema**, not the raw OpenAPI properties — a list endpoint puts item fields at `items[*].provider` (depth 2, fine), while a singular endpoint puts the same field at the root (blocked).

**How it fails.** Not at compile time. `schema.Schema.ValidateImplementation` fires when Terraform calls `GetProviderSchema`, so the generated code builds cleanly and then every test touching that resource or data source fails with:

```
Reserved Root Attribute/Block Name
"provider" is a reserved root attribute/block name.
```

**Check it explicitly.** Root attributes are emitted at exactly three tabs of indentation in the generated schema. Use `[[:blank:]]`, not `\t`: GNU grep does not treat `\t` as a tab in `-E` patterns and silently matches nothing.

```bash
grep -ohE '^[[:blank:]]{3}"[a-z0-9_]+": schema\.' internal/provider/{datasource,resource}_<name>/*_gen.go \
  | sed 's/.*"\(.*\)": schema\./\1/'
```

Compare that list against the reserved names above. Then confirm every attribute name in the file — at any depth — matches the identifier regex:

```bash
grep -ohE '"[A-Za-z0-9_-]+": schema\.' internal/provider/{datasource,resource}_<name>/*_gen.go \
  | sed 's/"\(.*\)": schema\./\1/' | grep -vE '^[a-z_][a-z0-9_]*$'
```

**Verdict:**

| Finding | Verdict |
|---------|---------|
| Reserved name at the schema root | **BLOCKED** — upstream must rename the API field |
| Reserved name only at depth ≥ 2 | Not a problem; note it and move on |
| Name fails the identifier regex at any depth | **BLOCKED** — upstream must rename the API field |

**Worked example — `ServiceQuota` (`GET /core/v1/service-quotas`).** The schema's required `provider` field (`aws` | `gcp`) lands at the root of a singular data source and collides with Terraform's `provider` meta-argument. There is no provider-side fix: `provider` cannot be renamed locally, cannot be dropped (it is required and identifies the cloud), and cannot be buried under a synthetic nesting level. The finding is that the API must rename the field — `cloud_provider` or `cloud` — before the endpoint is implementable. That is the entire deliverable for this endpoint.

## Step 3: Path and Query Parameters

The generator turns every `path` and `query` parameter of the **read** operation into an attribute. It merges each one with the request or response field of the **same OpenAPI name** (`ResourceAttributes.Merge` compares the original names). Names are converted to snake_case only afterwards, when the schema is emitted (`ToSpec`). So `{user_id}` next to a body `userId` gives two attributes that both emit as `user_id`, a duplicate; check the generated schema for it. Required-ness differs between the two mappers:

- **Resources:** a read path parameter is Required only if the create path has it too (a parent ID); otherwise it is Optional+Computed. Query parameters are Optional+Computed.
- **Data sources:** every path or query parameter marked `required: true` is Required, and the others are Optional+Computed. So an item data source takes a required `id`.

A path and a query parameter with the same original name fail generation in both.

| Finding | Verdict |
|---------|---------|
| Item path parameter is not `{id}` (`/notifications/{notificationId}`) while the response has `id` | **BLOCKER** — the resource gets a stray Optional+Computed `notification_id` that the response never fills, and the data source takes `notification_id` as input instead of `id`. Upstream renames it to `{id}` (standards §7.5, `doit-path-item-param-id`; `doit-path-param-id-name` covers the `{id}` / `<x>Id` naming). |
| A parent is named `{id}` (`/users/{id}/notifications/{notificationId}`) | **BLOCKER** — the parent and the child collapse into one `id` attribute: Required from the path, overwritten with the child ID on read, and the apply fails. Parents are `{<parent>Id}`; only the item is `{id}`. |
| Item key is a pair, e.g. `/subscriptions/{type}/{id}`: the item is `{id}`, with a sibling `{type}` or natural-key parameter next to it | Not a generator problem. Both become attributes (Required on a data source), and `{type}` merges with a response `type` of the same name. Ask whether `id` is unique without `type`. If it is not, the resource cannot be fetched by `id` alone (standards §13.3), import needs a composite `type/id` ID in hand-written `ImportState`, and the standards' path grammar (§5.1) expects a resource segment between two parameters. |
| Query parameter on the read operation (`fields`, `view`, `region`, `dryRun`, …) | Not a finding by itself. Whether a value sits in the query or the body is a wire detail; the read parameter becomes an ordinary attribute (Optional+Computed, Required on a data source if `required: true`). The question is what it does: a filter or input that the read result depends on (`region`) is a fine data-source input; a response-shaping parameter (`fields`, `view`) is dead weight, because the attribute never reflects what the user set. For dead weight, add `ignores: [<name>]` under that entry's `schema:` key in `OpenAPI/1_tfplugingen-openapi/resources.yml` or `datasources.yml`. Do not ask the API team to remove it. |
| `dryRun` on a read-like POST data source | Generates a `dry_run` Optional+Computed attribute. Add `ignores: [dryRun]`. On create, update and delete operations `dryRun` never shows up, because only the read operation's parameters are mapped (headers such as `Idempotency-Key` are never mapped either), and the provider does not send `dryRun`. |
| A singleton sub-resource of an item (`/reports/{id}/config`) | Fine — `{id}` is still the item. |

## Step 4: Schema Composition and Types

The generator maps only a narrow set of composition. One property it cannot map fails the whole request or response body that contains it (`github.com/doitintl/terraform-plugin-codegen-openapi/internal/mapper/oas/attribute.go`). What happens next depends on which body that is (`github.com/doitintl/terraform-plugin-codegen-openapi/internal/mapper/resource_mapper.go`, `github.com/doitintl/terraform-plugin-codegen-openapi/internal/mapper/datasource_mapper.go`):

- **The resource's create request body, or the data source's read response:** the resource or data source is **skipped**, with a warning.
- **The resource's update request, create response or read response:** that body is dropped, with a warning. The resource is still generated, just without every attribute that body contributed.

So an emitted resource does not prove the contract mapped. Compare the generated attributes with the spec, and read the generator log, not just the build result.

Some rows below are generator failures. Others are standards policy (DoiT API Design Standards §13.10) that the generator would tolerate. Keep the two apart in findings, and name which one applies.

| Pattern | Generator | Verdict |
|---------|-----------|---------|
| `oneOf`/`anyOf` with more than two branches, or two non-null branches other than string-plus-primitive. This includes validation-only `anyOf` whose branches only add `required` or `minItems`. | Fails. With N ≠ 2: `found N oneOf subschema(s), schema composition is currently not supported`. With two branches: the multi-type error, or `no 'type' array …` for branches without a type. | **BLOCKER.** Ask for a `kind` enum with flat fields, with cross-field rules stated in the description and enforced with 422. |
| `oneOf`/`anyOf` of `string` plus `integer`/`number`/`boolean`, or `type: [string, integer]` and similar | Maps to a **string** attribute (`getMultiTypeSchema`, `retrieveType`). | Finding. The standards call it a type union ("No"). The provider must also convert the API's number or boolean to and from a string, and the read has to return a form that compares equal (`1` vs `"1"` vs `1.0`). |
| Other `type` lists with two non-null types | Fails: the multi-type error. | **BLOCKER.** |
| `discriminator` | Ignored; the keyword is never read. The `oneOf` it accompanies is what fails (first row). | Report the `oneOf`. The standards rule out discriminated `oneOf`. A `discriminator` on an otherwise flat schema is only a note. |
| A property that is still untyped after `allOf` flattening, e.g. `allOf: [Money, {properties: {currency: {const: USD}}}]` | Fails with `no 'type' array or supported allOf, oneOf, anyOf constraint`. On a conflict, preprocessing (`flattenAllOf`) keeps the later member's definition of the property whole, so `{const: USD}` replaces `{type: string}`. | **BLOCKER.** Ask for a dedicated typed schema, e.g. `WholeDollarUsdMoney`. |
| A single-member `allOf` wrapping a `$ref`, with siblings such as `example`, `description` or `nullable` (the shape the 3.0.1 projection emits for `$ref` siblings) | Fine. The generator resolves the single member and overlays the siblings. | Not a finding. |
| A multi-member `allOf` inline in array `items`, in `additionalProperties` or in a `oneOf`/`anyOf` branch, e.g. the nullable `oneOf: [{allOf: [Money, {…}]}, {type: "null"}]` | The preprocessing merges an `allOf` of two or more members only in a named schema or as a property's value, so this stays as written and the generator fails (`found 2 allOf subschema(s), schema composition is currently not supported`), even when every member is typed. Verified by running the pipeline. | **BLOCKER.** Ask for the `allOf` to move into a named component schema. |
| An `allOf` member without its own `type` (`{required: [amount]}`, `{description: …}`) | Fine. Flattening gives the merged schema the members' common type, or `object`. | Not a finding on its own. |
| Two `allOf` members defining the same property | Keeps the later definition whole (no deep merge) and logs a warning. | Note. This is fine when the later definition is complete. Check that it repeats the type and every constraint that should survive. |
| `properties` next to an `allOf` of two or more members | Dropped. `applyMergedAllOf` replaces the schema with the merged members and keeps only `description` and `example`. | **BLOCKER** for those attributes. Ask for them to move into a member. |
| A schema, or the target of a `$ref`, with no `type` and no `properties`, such as `{enum: [a, b]}`, or with only `items` or `additionalProperties`, e.g. `{additionalProperties: true}`, `{additionalProperties: {type: string}}`, `{items: {type: string}}` | Fails with `no 'type' array …`. Without `type`, only `properties` implies `object`, and nothing implies `array` (`retrieveType`). | **BLOCKER.** Ask for `type: object` or `type: array`. Once typed, the next rows apply. |
| `if`/`then`/`else`, `not`, `contains`, `dependentRequired` | Never read by the generator. (`if`/`then`/`else`, `contains` and `dependentRequired` do not exist in OpenAPI 3.0; `not` does.) | Finding. Ask for the rule in prose, enforced with 422. |
| `type: object` without `properties`, with or without `additionalProperties: true` | Becomes a `jsontypes.Normalized` attribute (`IsFreeformObject`): practitioners write raw JSON, which is syntax-checked and compared semantically, but nothing about its contents is typed or validated. | Finding. Ask whether the shape is really open. |
| `type: object` with `additionalProperties: <schema>` | Becomes a map attribute (`IsMap`). | Fine. |
| Named `properties` next to an `additionalProperties` schema | Still a map: `IsMap` wins, and the map is built from the `additionalProperties` schema alone, so the named properties do not become attributes. They can only appear as map entries, and only if their values fit the map's value type. | Note. Ask whether the named keys need their own types; if so, nest the open part under its own property. |
| `additionalProperties: true` next to named `properties` (`type: object` optional here, since `properties` implies it) | The named properties become nested attributes. Extra keys are not represented, so the provider can neither set nor keep them. | Note. Ask whether the extra keys matter to users. |
| A field that only admits `null` (a placeholder for a future shape) | Fails: `invalid schema type 'null'` (no null case in `BuildResourceAttribute`/`BuildDataSourceAttribute`), with the consequences above. Through the 3.0.1 projection it instead becomes a nullable empty object, an attribute the API always rejects. | **BLOCKER.** Ask for it to be left out until it has a shape; adding an optional field later is not breaking for the provider, while retyping a shipped one breaks configs and state. |
| Constraints on array items (`items: {minimum: …}`) | Dropped. | Note. Only the server enforces them. |
| `number` without `format: double`/`float` | Maps to a big-float Number with no validators. | Note. |
| Secret string without `format: password` | `format: password` is what marks the attribute sensitive. The Terraform schema mapper does not read `writeOnly` or `x-terraform-*` (`oapi-codegen` uses `writeOnly` for the Go type only). | Finding. |

## Step 5: CRUD Operation Support

For a **resource** built on a new contract, the API must support all CRUD operations:

| Operation | Required HTTP Method | Check |
|-----------|---------------------|-------|
| Create | `POST` on the collection | Has a request body schema (without one the resource is skipped). Returns **201** with the full resource, including `id`. |
| Read | `GET /{id}` | Returns the full resource. Unknown or deleted IDs return **404**. |
| Update | `PATCH /{id}` (merge patch) or `PUT /{id}` | Returns **200** with the full resource. The provider takes computed values from the write response; 204-then-read needs hand-written code. |
| Delete | `DELETE /{id}` | 204 (or 200) on success. 204 or 404 for an already-deleted resource; the provider treats 404 as success. |

Every status the API returns must be declared in the spec with its body. The generated client fills `JSON201` / `JSON200` only for declared responses, and the provider checks for the exact status (`!= 201`).

Every configurable field must be settable on create and changeable on update with its full desired value. A field that changes only through an `/actions/<verb>` endpoint (e.g. `visibility` via `share`/`unshare`) cannot be a normal attribute, because the generator produces no action calls: **BLOCKER** for that field.

The same applies to a field that changes only through a delta endpoint, such as `POST /{id}/recipients` with `add`/`remove`. The provider would have to read, diff and send the delta in hand-written code, and "desired state = X" is no longer one call. A delta endpoint next to a `PATCH`/`PUT` that also sets the full list is fine.

**Per-part update rules.** Record how an update endpoint treats the parts of its body. Which parts need which permission (a recipient-only editor may be forbidden from sending report attachments), and which fields a partial patch must not carry even unchanged. Probe it: send a patch with only one part, then one that repeats an unchanged part, as a caller who has just the narrower permission. The provider sends only the changed parts (see implement-resource, Step 4), so the rules decide how the update request is built.

Fields accepted on create but not on update must be documented as immutable. Replacement on change is hand-written per resource (neither generator adds it), so ask whether the field should be updatable, and tell the provider team if it is not.

A new contract missing update or delete is a finding. Ask whether that is intended before settling on **Suitable as data source only**.

**No create at all.** The generator refuses a resource config without `create` before it reads the spec (`resource '<name>' must have a create object`). So the missing create cannot be tested through `make generate`, and mapping a stand-in operation just to get past that check is the workaround from the Scope section, not an evaluation. Test the read as a data source instead, and ask the API owner whether objects are meant to exist before Terraform manages them:

- **Yes, by design** (onboarding creates them, one per tenant, and so on). The verdict is **Suitable as import-only resource**, the `doit_customer` shape:
  - `create` is mapped to the update operation in `resources.yml` as the generator stand-in;
  - `Create` returns an error with an import hint;
  - users run `terraform import`;
  - destroy only removes the resource from state, unless a delete exists.

  It needs read and update.
- **No.** The missing create is a finding. Without update, the verdict is **Suitable as data source only**.

For a **data source**, only Read (GET) is needed. A list data source wants `{items, pageToken, rowCount}` with `pageToken`/`maxResults`. An unpaginated `{items}` is acceptable when the collection is small and bounded; ask.

## Step 6: Response Completeness and Round-Trip

**Critical:** Terraform compares the value read back after an apply with the configuration. The API response must include ALL fields that were sent in the request, unchanged. Check for:

- [ ] Does the response include the resource `id`?
- [ ] Does the response echo back all user-provided fields, under the same name and with the same type? (`doit-terraform-round-trip-fields`)
- [ ] Are there any **write-only fields** (accepted in request but not returned)? These cause perpetual drift, unless the field is a secret, which is the documented exception.
- [ ] Are there any **computed fields** (returned but not sent)? These need `Computed: true` in the schema.
- [ ] Can the read return an enum value or a representation that create and update reject (a console-only widget type, an `extended` metric)? The request enum becomes a validator, so such a resource can be neither imported and managed nor left alone (`doit-terraform-read-enum-writable`).
- [ ] When a field is omitted, does the read return a server-chosen value? Then it cannot be cleared by omission (Category B in Step 10).
- [ ] Does every Terraform default in the generated schema equal what the read returns when the field is omitted? A spec `default` becomes a Terraform default only on a string, boolean, integer or number, and only from the source that first defines the attribute, in practice the create request. Update-request defaults are ignored (`IgnoreDefaults`), and a later source never adds one, because `Merge` copies only description and computability. Check the defaults the generated schema actually has, not every `default` in the spec.
- [ ] Can a field silently change or disappear later (a referenced Slack channel deleted, a budget's `endTime` once it elapses)? The behaviour must be documented.
- [ ] Can users find the IDs this resource references (channel IDs, allocation IDs) through a public get or list endpoint, so a data source can look them up?

## Step 7: Field Normalization

Check if the API normalizes user-provided values. Decide per case whether it is an upstream finding or something the provider absorbs:

- **Lossy, or changes the meaning** (rounding `100.99` to `100.00`, truncating, dropping entries, sorting or de-duplicating an undocumented list): upstream finding. Ask the API to reject with 422 instead (standards §13.4). Otherwise the apply fails with an inconsistent-result error after the change has already been stored.
- **Formatting only, value kept** (`"100"` read back as `"100.00"`, a timestamp converted to UTC, a documented lowercased email): the provider absorbs it with semantic equality. It must still be documented in the spec.

Common patterns:

| Normalization | Example | Impact |
|---------------|---------|--------|
| Sentinel stripping | `[Service N/A]` → `Service` | Need `mergeSentinelValues` in Read |
| Type aliasing | `allocation_rule` → `attribution` | Need `normalizeDimensionsType` (for the type **and** its paired id). Whether an endpoint accepts the new alias varies per endpoint and changes over time (alerts and `GET /dimension` rejected it until Nov 2026, #384/#443): probe each endpoint before deciding where a deprecation warning goes, and never leave a "API rejects X" workaround without an acceptance test that notices when it stops being true |
| Timestamp to UTC | `2024-01-15T00:00:00-05:00` → `2024-01-15T05:00:00Z` | Need timestamp preservation |
| Fractional seconds | `…00.123456Z` sent, `…00Z` or `…00.123Z` returned | Record whether the API keeps, truncates or rounds them. Truncating is lossy (upstream finding); keeping them means the provider must format with `RFC3339Nano` |
| Boolean defaults | `include_null: true` → API returns `false` | Need state-first read pattern |
| Empty list to null | `scopes: []` → API returns `null` | Need empty-list fallback |
| Array order or duplicates | IDs sorted, grouped by type, or de-duplicated | The generator emits a list unless the array declares `format: set` (`uniqueItems` only adds a validator), and no spec does today. Preferred: ask for order as sent, with duplicates rejected (422). If the API sorts or de-duplicates, a documented sort key is not enough on its own: either the array becomes a set (see **Sets** below), or users must write the server's order, and every config in another order diffs. Record which. |

**Sets.** The generator turns an array into a Terraform set only when the spec declares `format: set` on it. This is a custom format the fork documents (`github.com/doitintl/terraform-plugin-codegen-openapi/DESIGN.md`) and that OpenAPI, the DoiT standards and other generators do not know. `uniqueItems: true` only adds a validator to a list. The first spec to use it is the customer subscriptions API (`subscriptions[]`, implemented as `doit_customer_subscription`). Verified by switching the alert `recipients` and `recipientsSlackChannels` arrays:

- `make generate` turns `ListAttribute` / `ListNestedAttribute` into `SetAttribute` / `SetNestedAttribute`. It carries `maxItems` over as `setvalidator.SizeAtMost`, and the model fields become `types.Set`. The generated API client (`models_gen.go`) does not change; it still uses slices.
- The provider then fails to build. Every hand-written helper for that field assumes a list: the overlay, the conversions and the list-only plan modifiers such as `useNullForUnknownListWhenConfigNull`. All of them need set equivalents. Data sources that share the schema become sets too.
- On a shipped resource, list → set changes the attribute's type in user state. Plan a schema version bump and state upgrade, and treat it as a user-visible change.
- A set of objects identifies each element by its whole value. Terraform cannot match elements that have Computed attributes (server-filled values such as a source name, a next-run time, or per-caller permissions) to the prior state, and plans every element as replaced. Verified with real plans on `doit_customer_subscription`. The provider handles this generically with `planSetNestedAttributesFromState` in `ModifyPlan` (see the implement-resource skill, **Set Nested Attributes**), so it is not a blocker. Record in the eval which element attributes are Computed or Optional+Computed and which can be cleared, and whether elements have a natural key (one entry per `type`, for example); the Read mapping needs one to keep normalized values.

So `format: set` is an implementation decision for the provider team, not a free answer to "the API sorts". Prefer order kept as sent, and agree a set in the spec PR.

**Test method:** Send a POST/PUT with known values, then GET the resource and compare.

## Step 8: Pagination Support (List Endpoints)

- [ ] Does the endpoint support pagination (`pageToken`, `maxResults`)?
- [ ] Is the list under `items`? New contracts use `{items, pageToken, rowCount}`; legacy endpoints use resource-named arrays.
- [ ] What does `rowCount` count: the total across pages, the items of this page, or a total sent only when one request saw every item? When is it omitted? Measure it rather than trusting the description (some specs say "total" and return the page size). The answer is the data source's [row-count kind](../implement-datasource/SKILL.md#row-count).
- [ ] Does an empty `pageToken` in the response indicate the last page?
- [ ] Can a page be empty, or shorter than `maxResults`, while `pageToken` is set (filters, scan budgets)? The provider only stops when the token is absent.
- [ ] What is the default page size, and what is the maximum `maxResults`?
- [ ] Is the order stable and documented (for example by `createTime`, then `id`), so `items[0]` means the same thing between runs? Don't assume it is sorted because one crawl looked sorted.

**Crawl check.** Run one full crawl against the CI tenant with a script that records, for every page, the number of items, `rowCount` and whether `pageToken` is set, plus every item id. Also send one request with `maxResults=2`. From that:

- `rowCount` of the `maxResults=2` request against the crawl total tells the kind;
- ids should be unique across pages; report any duplicates. (One Slack channel crawl listed the shared channel twice, and dimension ids are only unique per type.)
- empty pages with a token, and the order the crawl returned.

For a cached endpoint, run the crawl cold, after the cache TTL (see the testing skill, [Measuring a cached endpoint](../testing/SKILL.md#measuring-a-cached-endpoint)). Python's default `urllib` user agent gets a 403 from `api.doit.com`; set a `User-Agent` header in probe scripts.

## Step 9: Errors, Concurrency and Idempotency

- [ ] Does a GET of an unknown or deleted ID return a real **404**? Not 200 with an error body, and not 403 for "not yours". The provider removes the resource from state on a read 404; anything else leaves a deleted resource in state.
- [ ] Is delete idempotent (204 or 404 for an already-deleted resource)?
- [ ] Are error messages useful for debugging? v2 resources show the decoded Problem Details (title, detail, code, `details[]`, request ID) through `apiErrorDetail`; v1 resources show the raw body of every non-retried error.
- [ ] `ETag` / `If-Match`: the provider sends the `etag` from state on update and delete. On a 412, a delete refetches the current ETag and retries once; other callers report the 412. Required and optional `If-Match` both work for the provider. Making it required later is a breaking change for other clients, so new contracts should decide now.
- [ ] `Idempotency-Key`: the provider mints a key per request. Keys are not kept in state, so re-running `terraform apply` uses new ones.
  - **Transport retries reuse the key.** `DCIRetryClient.Do` resends the same request, body and headers, on 429, 502/503/504 and `409 idempotency_request_in_progress`.
  - **Resource-level retries of a refusal get a new key.** `retryOnProblemCodes` retries listed codes with `"retryable": true` and mints a key per attempt, because the shared idempotency store keeps a refused (non-5xx) response for 24 hours. A contract whose retryable refusal should be retried with the same key needs its store to skip such responses.
  - **A request the provider changes gets a new key.** For example, the delete retried after a 412 with a refreshed `If-Match` (`delete_etag.go` for v2, `user_notification_resource.go` and `service_account_resource.go` for v1).
  - **Async report submits replay theirs.** After a timed-out submit, the provider resends with the same key to recover a run the server may already have created (`report_async.go`).

  So the API must return the original response for a replayed key and its original body (§10), and accept a fresh key on a changed request. `dryRun` is not used by the provider.
- [ ] Retries (`DCIRetryClient.Do`):
  - 429 and 503 are retried, honouring `Retry-After` when it parses, otherwise with exponential backoff.
  - 502/504 are retried with exponential backoff only; their `Retry-After` is not read, so the API cannot count on it.
  - A 429/502/503/504 whose Problem Details body says `"retryable": false` is not retried. A body without the field is retried, so a contract that wants a refusal to be final must say `false`.
  - `409 idempotency_request_in_progress` on a request with an `Idempotency-Key` is retried with the same request; every other 409 is final.
  - `500` is never retried, whatever its body says.
  - 404, 412 and 425 are passed to the caller for resource-specific handling: drop state, refetch the ETag, or poll an async result.
  - Any other status ≥ 400 is a permanent error carrying the raw body.
- [ ] Long-running create, update or delete: is there an operation resource or a state field to wait on? Is the resource readable right after create?

## Step 10: Schema Field Classification

Map each API field to the attribute it becomes, and for settable fields, to its clearing behaviour. The generator makes every non-required create or update field **Optional+Computed**. The evaluation does not turn any of them into plain Optional. It decides which clearing category from [implement-resource](../implement-resource/SKILL.md) applies, because that is what the API's behaviour determines:

| Category | Criteria | Provider mapping | Example |
|----------|----------|------------------|---------|
| **Required** | Must be provided by user, no default | Required | `name` |
| **Settable, clearable** | User can set it; omitting it or sending `null`/`[]` clears it, and the API then stores and returns nothing | Optional+Computed, Category A (clearing plan modifier) | `description`, `labels` |
| **Settable, API default** | User can set it; when omitted, the API picks or keeps a value and returns it | Optional+Computed, Category B (`acknowledgeNotClearable`) | `formula` |
| **Settable, not clearable in place** | User can set it; the update has no way to clear it (merge patch, no null representation), and removal must take effect | Optional+Computed, Category C (replace on clear) | |
| **Computed-only** | API generates, user cannot set | Computed (`UseStateForUnknown` when stable) | `id`, `create_time` |

## Step 11: OpenAPI Spec Accuracy

Compare the OpenAPI spec with actual API behavior. Discrepancies are findings — do not fix them locally:

```bash
# Test actual API behavior.
# Add -H "X-Tenant-Id: ${DOIT_CUSTOMER_CONTEXT}" ONLY when using a DoiT
# employee token (scopes the request to a customer). Omit it for regular-user
# tokens — the customer is derived from the token.
curl -s -X POST "${DOIT_HOST}/<endpoint>" \
  -H "Authorization: Bearer ${DOIT_API_TOKEN}" \
  -H "X-Tenant-Id: ${DOIT_CUSTOMER_CONTEXT}" \
  -H "Content-Type: application/json" \
  -d '{"name": "test"}' | jq .
```

Common discrepancies to flag:
- Fields marked as required in spec but optional in practice (or vice versa)
- Response types differing from spec (e.g., `*[]T` vs `[]T`)
- Missing fields in the spec that the API actually returns
- Enums with undocumented values

## Reporting Findings

Create a summary with:

1. **Suitability verdict** — one of:
   - **BLOCKED** — any **BLOCKER** above, for example:
     - a reserved or invalid attribute name at the schema root;
     - an item path parameter other than `{id}`, or a parent named `{id}`;
     - composition the generator cannot map, which skips the resource or drops a body (Step 4);
     - a state-bearing field settable only through an action or a delta endpoint;
     - another incompatibility that cannot be resolved provider-side.

     Name the required upstream change. Do not propose a provider-side workaround.
   - **Suitable as resource** — full CRUD support confirmed.
   - **Suitable with documented workaround** — legacy endpoints only, with the API owner's confirmation that the contract is frozen (see Scope).
   - **Suitable as import-only resource** — read and update but no create, because the API owner confirms that objects exist before Terraform by design (Step 5).
   - **Suitable as data source only** — no usable write path (a genuine API limitation, never a way around a schema-level problem).
   - **Not suitable** — the endpoint does not model a Terraform-manageable object.
2. **Blocking issues** — everything marked **BLOCKER**, each with what breaks in the provider and the upstream change that fixes it. On an api-specs PR, post each one as its own review comment starting with **Blocker.**, citing the standards section.
3. **Spec issues** — discrepancies between the OpenAPI spec and actual API behavior (these must be fixed upstream).
4. **Code generator issues** — problems with the generated schema or types.
5. **Normalization concerns** — field normalization that will need handling.
6. **Field classification table** — map each field to Required/Optional/Computed.
7. **Questions for the API team** — behaviour the spec leaves open that decides the attribute model or the verdict:
   - defaults echoed on read;
   - normalization;
   - array order and duplicates;
   - per-part permissions and fields a partial update must not carry;
   - whether timestamps keep fractional seconds;
   - what happens to references that disappear;
   - whether `id` is unique on its own;
   - for a contract without create, whether objects are meant to exist before Terraform.

   Ask instead of assuming.
8. **Recommendations** — API changes needed before implementation, stated as the change the API team must make.
