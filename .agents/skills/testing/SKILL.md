---
name: testing
description: Acceptance test conventions for the Terraform provider. Covers running tests, drift verification, list attribute coverage, test performance, and custom type testing.
---

# Testing Conventions

## Running Acceptance Tests

**Always use the Makefile targets** — they handle environment variable loading from `.envrc.local`:

```bash
# Run all acceptance tests
make testacc

# Run a specific acceptance test
make testacc-run TEST=TestAccLabel

# Run only acceptance tests affected by your branch/working-tree changes
make testacc-affected                    # compares merge-base(origin/main, HEAD) + uncommitted work
make testacc-affected BASE=main           # custom base ref

# Dry-run the selector without executing tests
go run ./tools/select-acc-tests -base origin/main -format text -summary-file /dev/stderr

# Regex anchors work; single-quote the pattern so your shell keeps the "$"
make testacc-run TEST='TestAccLabel$|TestAccBudget$'
```

Do NOT use `go test` directly.

### Selective Acceptance Testing (CI & Local)

[`tools/select-acc-tests/`](../../../tools/select-acc-tests/) maps `git diff -U0` hunks to enclosing top-level Go declarations (including individual methods on `ClientInterface` / `ClientWithResponsesInterface` in `models_gen.go` and individual constructor lines in `provider_registry.go`) and traces reverse dependencies transitively to registered entities and `TestAcc*` tests:

- **`mode=none`:** docs, examples, `tools/`, `*_internal_test.go`, comment-only edits, unused helpers/models, or onboarding-only declarations (`billing_v2_*`, `onboarding_*`, onboarding-only types in `models/v2/models_gen.go`). Main acceptance tests are skipped (`make testacc-affected` exits `0` without loading `.envrc.local`).
- **`mode=subset`:** emits an anchored `-run` regex covering only affected entity prefixes (`^(TestAccFoo|TestAccBarDataSource)(_|$)`). When a resource entity (`TestAcc<Entity>`) is affected, the selector also selects its companion singular data source (`TestAcc<Entity>DataSource`, when registered), because those tests typically provision the resource in HCL. Unrelated test files that embed another resource only as an HCL fixture (for example, `doit_allocation` referenced across many test configs) are intentionally not linked so routine PRs do not fan out across unrelated suites; `push` to `main` and the daily full run act as the backstop.
- **`mode=full` (`^TestAcc`):** core plumbing files (`provider.go`, `provider_data.go`, `client.go`, `timeouts.go`, `api_error.go`, `api_problem.go`, `request_timeout_validator.go`, `provider_test.go`, `main.go`, `go.mod`, `go.sum`, `GNUmakefile`, `.github/workflows/tests.yml`), core `models` client symbols, unmapped/ambiguous diffs, or when >50% of the main suite is affected.
- **CI triggers (`.github/workflows/tests.yml`):** the `changes` job runs the selector for every event: on `pull_request` against the base (publishing the dependency trace rationale to `$GITHUB_STEP_SUMMARY`), on `push` to `main` and the daily `schedule` with `-full`, on `workflow_dispatch` with `-filter` and the optional `test_filter` regex (default `^TestAcc`). It splits the selection into serial tests and the rest (see [Parallel Execution](#parallel-execution)); `serial_regex`, `serial_count`, `parallel_count` and `parallel_skip` are in its output, and `go run ./tools/select-acc-tests -full -format text` lists the serial tests.

The targets run tests through [`gotestsum`](https://github.com/gotestyourself/gotestsum),
which **automatically reruns failed tests** (up to 2 extra attempts) to absorb
upstream API flakiness. See [Capturing Full Output](#capturing-full-output) for how
to tell a flaky rerun apart from a real failure.

### Capturing Full Output

`gotestsum` prints a clean, de-interleaved failure summary at the end of the run
(plain `go test -v` output from parallel tests is interleaved and hard to read).
Still capture the full output so you don't have to re-run — use `set -o pipefail`
so the pipe to `tee` doesn't swallow the test exit code:

```bash
set -o pipefail
make testacc-run TEST=TestAccReport 2>&1 | tee /tmp/test-output.txt
echo "exit: $?"   # WITHOUT pipefail this prints tee's status (0), not the test result
```

**The exit code is the source of truth** for overall pass/fail:

- **exit 0** = every test ultimately passed. Some may have needed a rerun (flaky),
  but none is a real failure.
- **non-zero** = at least one test failed on its _final_ attempt.

To tell a genuine failure from a test that merely flaked, read the rerun report —
the targets write one line per reran test to `/tmp/testacc-reruns.txt`:

```bash
cat /tmp/testacc-reruns.txt   # absent or empty if nothing was rerun
# doit.TestAccX: 3 runs, 3 failures   <- failures == runs → never passed → REAL failure
# doit.TestAccY: 3 runs, 1 failures   <- failures  < runs → recovered   → flaky (report, not blocking)
```

Flaky (recovered) tests are not blocking, but are worth reporting (see
[Known API Issues](#known-api-issues)).

Do **not** infer real-vs-flaky from `(re-run N)` markers in the log: a test can fail
`(re-run 1)` and still pass on `(re-run 2)`. The `=== Failed` block lists every
failed _attempt_, including attempts of tests that later recovered — use it to read
failure _output_, not to decide pass/fail:

```bash
sed -n '/^=== Failed/,$p' /tmp/test-output.txt   # failure output (may include recovered flakies)
```

**Do NOT trust `test-results.xml` for pass/fail.** gotestsum writes one `<testcase>`
per _attempt_, so a recovered flaky still carries a `<failure>` node even on a green
run — a naive parse reports false failures. That file exists only to feed the CI
JUnit check (which sets `check_retries: true` to compensate). Locally, rely on the
exit code and `/tmp/testacc-reruns.txt`.

### Required Environment Variables

See `.envrc.example` for the full list. Key variables:

| Variable           | Description                             |
| ------------------ | --------------------------------------- |
| `TF_ACC`           | Set to `1` to enable acceptance tests   |
| `DOIT_API_TOKEN`   | Your DoiT API token                     |
| `DOIT_HOST`        | API host (e.g., `https://api.doit.com`) |
| `TEST_USER`        | Email for test budget collaborators     |
| `TEST_ATTRIBUTION` | Attribution ID for test budget scope    |

### Onboarding Acceptance Tests

Tests of the onboarding resources and data sources (`doit_billing_*`, `doit_cloudconnect_*` of the v2 API) run apart from the main suite, because they use the credentials of another DoiT tenant (a direct customer; customers of a reseller get 403 on every billing route, and the Azure test tenant's role assignments carry this customer's binding) and can run long. Not every v2 API is onboarding: only the products named below run here. The convention, for a new cloud or test:

- **Name:** `TestAccOnboarding<Cloud><Product><Name>`, with `<Cloud>` one of `Aws`, `Gcp`, `Azure` and `<Product>` `Billing` or `Cloudconnect`, for example `TestAccOnboardingAzureCloudconnectManagementGroup_Basic`. `make testacc-onboarding CLOUD=aws|gcp|azure|all` (default `all`) and the workflow select tests by the prefix and the cloud.
- **File names:** onboarding resources and data sources use `<product>_v2_<cloud>_...` (`billing_v2_aws_account.go`; the generator names the generated package after the resource) and must not hold helpers referenced by other clouds. Code shared across clouds of an onboarding product lives in `<product>_v2.go` (`billing_v2.go`, `cloudconnect_v2.go`) or `cloudconnect_v2_requirements.go`, and shared onboarding test code starts with `onboarding_`. General provider helpers used by onboarding (`generated_value_convert.go`, `acc_knownvalue_test.go`, `acc_list_pagination_test.go`, `planmodifier_requires_replace_unless_case_only.go`) keep general provider filenames. `v2` alone does not mean onboarding. When introducing a new onboarding product beyond `Billing` and `Cloudconnect`, register its product name in `onboardingTestRe` and `onboardingSnakeRe` in `tools/select-acc-tests/graph.go` (as well as `onboardingTestPattern` in `tools/linters/testaccnaming/analyzer.go`); otherwise its tests will be counted in the main suite and its clouds will not be selected.
- **PreCheck:** `testAccOnboardingPreCheck(t, "<Cloud>", "TEST_..._VAR", ...)` (`onboarding_acc_test.go`), not `testAccPreCheckFunc`. It skips unless `TEST_ONBOARDING` is set (the make target and the workflow set it), fails if the test name does not follow the prefix, and skips on a missing variable locally but fails in CI (`CI=true`). The make target clears every `TEST_AWS_*`, `TEST_AZURE_*` and `TEST_GCP_*` variable that `.envrc.local` or the shell defines before it reads `.envrc.onboarding`, so a variable missing there skips the test and never runs it against the main suite's fixture.
- **Variables:** read from `.envrc.onboarding` locally (see `.envrc.example`) and from the `billing-onboarding` GitHub environment in CI. The environment holds `ONBOARDING_API_TOKEN` (secret) and `ONBOARDING_HOST` (variable), which the workflow passes to the tests as `DOIT_API_TOKEN` and `DOIT_HOST`, so they need no second provider configuration. The GCP job uses `ONBOARDING_GCP_API_TOKEN` instead of `ONBOARDING_API_TOKEN`: its fixture lives in another tenant (see the top of the workflow). They are not named `DOIT_API_TOKEN`/`DOIT_HOST` because a secret that the environment lacks resolves to the repository's of that name, the main tenant's, and the tests would run against the wrong tenant. A cloud's variables are also added to the `Run Onboarding Acceptance Tests` step in `.github/workflows/onboarding-acceptance.yml`. A variable whose name the repository also defines (`TEST_AZURE_*` belong to the main suite's data source tests) is stored in the environment as `ONBOARDING_<name>` (`ONBOARDING_AZURE_TENANT_ID`) and mapped in that step: an environment that lacks a variable resolves to the repository's of the same name, which would be the wrong fixture.
- **Reruns:** limited to one (`--rerun-fails=1`) because a rerun of a long test is expensive.
- **When it runs in CI:** on `pull_request` or `push` to `main`, `.github/workflows/onboarding-acceptance.yml` runs `tools/select-acc-tests` and triggers only the cloud(s) in `onboarding_clouds` (tracing through resources/data sources, shared helpers, `provider_registry.go`, and `models/v2/models_gen.go`); it also runs weekly for all clouds and on demand (`gh workflow run onboarding-acceptance.yml -f cloud=aws`, possible once the workflow is on `main`). Core plumbing (`provider.go`, `client.go`, `timeouts.go`, `api_error.go`, `api_problem.go`, `go.mod`) deliberately does not trigger onboarding runs on PRs; the weekly run covers it. The runs are not a required check, because a skipped cloud matrix job would leave a required check pending. A PR from a fork gets no secrets: the `changes` job fails at once with an explanation (before the test job can take its concurrency group, where it would wait behind a running job and cancel an older waiting one), and a maintainer runs the tests from a branch in this repository after reading the code.

---

## Unit Tests (run these too — CI does)

`make testacc` automatically runs acceptance tests using `-run '^TestAcc'`,
skipping the package's unit tests (`*_internal_test.go`).
`make testacc-run TEST=...` forwards your specific test regex (`-run '$(value TEST)'`, so `$` anchors are preserved).
The unit suite (`make test`) runs in a hermetic cleanroom environment where all
credentials and `TF_ACC` are explicitly cleared. CI runs both `make test` (credential-free)
and the selected acceptance tests in separate jobs. **Before pushing, always run the unit suite:**

```bash
make test          # full credential-free unit suite (clears TF_ACC and DOIT_* envs)
```

Targeted unit tests (which need no API env) may use `go test` directly — the
"use Makefile targets" rule exists for acceptance tests that load `.envrc.local`.
If your shell exports `TF_ACC` together with live credentials, unset it so no
acceptance test runs against the tenant:

```bash
env -u TF_ACC go test ./internal/provider/ -run 'TestReportTimestampValidator|TestToExternalConfig'
```

### Gotcha: adding a field to a generated nested object breaks `NewXxxValue` callers

When you add an attribute to a generated nested object (e.g. a new field under
`config`) and run `make generate`, the generated `NewXxxValue` / `NewConfigValue`
constructors start **requiring an entry for the new attribute** — they return a
`"a missing attribute value was detected"` diagnostic otherwise. Every hand-written
call site must add the new key, including **internal test helpers** that build these
values (e.g. `report_validator_internal_test.go`'s `buildReportConfigWithForecastSettings`
/ `buildForecastConfigValue`). These only fail under `make test`, not under a
filtered acceptance run — which is exactly why the unit suite must be run.

After `make generate`, grep for every constructor call and add the new key:

```bash
grep -rn "NewConfigValue(" internal/provider/   # update each (incl. *_test.go)
```

### Unit Test HTTP Mocking with `httptest.NewTestServer`

When writing unit tests that mock DoiT API responses (e.g. `*_internal_test.go`):

1. **Always use `httptest.NewTestServer(t, handler)`** instead of `httptest.NewServer(handler)` to use the in-memory fake network and avoid OS TCP port allocations. Server cleanup is handled automatically, so **never add `defer server.Close()`** — see the rules below for why it is actively harmful inside a bubble.
2. **Always pass `models.WithHTTPClient(server.Client())`** when instantiating the generated client (`models.NewClientWithResponses`). Because `NewTestServer` does not bind a local TCP port, failing to pass `server.Client()` will cause connection errors.
3. **`NewTestServer` starts lazily, so call `server.Client()` in its own statement before reading `server.URL`.** Startup — and the assignment of `server.URL` — happens on the first `server.Client()` call; read the field before that and you get `""`, silently. The inline form `models.NewClientWithResponses(server.URL, models.WithHTTPClient(server.Client()))` happens to work under `gc` today, but it is **not guaranteed**: Go orders calls relative to each other, not relative to an ordinary field read in the same argument list (the spec's own example is `[]int{a, f()}`, which "may be [1, 2] or [2, 2]"). Existing inline call sites are safe enough in practice because they assert on real responses and would fail loudly — but hoist it in new code, and *never* rely on it for an assertion that something did **not** happen, where broken plumbing and a genuine pass look identical.
4. **Only a client built from `server.Client()` can reach the server.** `NewClient` constructs its own `&http.Client` on the default transport, so a request it made would leave for the real network — a counter on the test server can never observe it, and "no request was made" is then unfalsifiable no matter how real `server.URL` is. Assert no-I/O through `newClientWithHTTPClient` with `server.Client()` injected; assert `NewClient`'s own wiring by inspecting the client it returns.
5. **Timeout, retry, and polling tests must use `testing/synctest`** — see below. A test that waits in real wall-clock time does not belong in the unit suite.
6. **Test non-2xx handling through the retry client.** A plain `models.NewClientWithResponses(..., models.WithHTTPClient(server.Client()))` returns a 400 as a response. The provider's client, built by `newClientWithHTTPClient(server.URL, ..., server.Client())` (`client.go`), returns it as an error, an `*apiError` (`non-retryable error: 400, body: ...`); only 2xx, 3xx, 404, 412 and 425 come back as responses. A hint behind `StatusCode() == 400` passes a test on the plain client and never fires in the provider. Build the client with `newClientWithHTTPClient` for any test of an error status, alone or next to the plain client. For the v2 client use `newAPIClientsWithHTTPClient` (same arguments) and its `v2` field. To test `Configure`, pass `ProviderData: &apiClients{v1: client}`.

### Virtual Time with `testing/synctest`

Tests that would otherwise sleep in real wall-clock time belong in a synctest
bubble, where the `time` package uses a fake clock that advances instantly once
every goroutine in the bubble is durably blocked. The whole unit suite runs under
a 120s budget, so a test asserting on minutes of elapsed time is only practical
this way.

```go
func TestSomethingSlow(t *testing.T) {
    // No t.Parallel(): a bubble owns its own clock and requires every goroutine
    // in it to be durably blocked before time advances.
    synctest.Test(t, func(t *testing.T) {
        srv := httptest.NewTestServer(t, handler)   // in-memory net = durably blocking
        client := newTestClient(t, srv)             // ...and no defer srv.Close()

        // t.Context(), never context.Background(): its Done channel belongs to
        // the bubble. Bound it even when the expected path never reaches the
        // deadline — it is what turns a runaway retry into a fast failure.
        ctx, cancel := context.WithTimeout(t.Context(), DefaultReadTimeout)
        defer cancel()

        start := time.Now()
        // ... code that waits on timers or a context deadline ...
        if elapsed := time.Since(start); elapsed != 15*time.Second {
            t.Errorf("elapsed = %v, want 15s", elapsed)  // virtual, costs ~0 real time
        }
    })
}
```

Rules that matter:

**The API**

- **`synctest.Test(t, func(t *testing.T){...})`** is the API. `synctest.Run` was
  the pre-1.25 experimental form and **no longer exists** — it will not compile.
- **`synctest.Wait()`** blocks until every *other* goroutine in the bubble is
  durably blocked. Call it before asserting on state a handler goroutine writes
  (request counters, recorded delays) when the assertion is not already ordered
  by a response you observed — `atomic` makes such a read safe, not ordered.
- **`synctest.Sleep(d)`** is exactly `time.Sleep(d)` + `synctest.Wait()`. Prefer
  it over a bare `time.Sleep` when the test and the system under test would
  otherwise wake at the same virtual instant and the test wants the SUT to
  settle first.
- **Never call `t.Parallel()` inside a bubble.** The ban is on the bubble's `t`;
  the outer `t` is an ordinary `*testing.T`, so wrapping is technically legal.
  Don't — a bubbled test finishes in ~0ms, so parallelism buys nothing, and the
  two-`t` shadowing is a trap. The repo's `paralleltest` linter only flags
  `resource.Test()`, so omitting `t.Parallel()` here is lint-clean.
- **Table tests:** `t.Run` on the outside, `synctest.Test` on the inside.
  `synctest.Test` must not be called from within a bubble or from a `t.Cleanup`.

**Keeping the clock running**

- **`httptest.NewTestServer` is what makes this work.** Its in-memory network is
  durably blocking; a real TCP listener is not, and time would never advance.
- **Build the server inside the bubble, with the bubble's `t`.** A server
  constructed outside it has its accept loops and connection channels created
  outside the bubble, so a blocked read is *not* durably blocking and the clock
  never advances. Instant handlers still pass, so this fails as a hang to the
  120s package timeout rather than as a test failure.
- **Nothing created outside the bubble may cross into it** — no contexts,
  channels, timers, tickers, or `WaitGroup`s. A `select` on a non-bubbled Done
  channel is not durably blocking. Use **`t.Context()`**, never
  `context.Background()`.
- **Never hold a `sync.Mutex` across a durable block.** Mutex contention is not
  durable, so the bubble never idles, the clock never advances, and a holder
  parked on a timer never wakes. synctest cannot detect this deadlock — it
  surfaces as a package timeout. Take the wait outside the lock.
- **Close every response body.** An open body keeps its connection out of the
  idle pool, so the server's cleanup cannot reap it and the transport's read
  loop never exits — which `synctest.Test` reports as a leaked goroutine.
- **Never add `defer server.Close()`.** `defer`s run *before* `t.Cleanup`s, so an
  explicit `Close` jumps ahead of the body-close cleanups, blocks waiting on
  connections still in flight, and arms a 5s hang diagnostic that virtual time
  makes free — a spurious "blocked in Close after 5 seconds" on a test that took
  0ms. The auto-registered cleanup already orders correctly: body closes →
  connection idles → `Close` reaps it.

**Writing assertions that hold**

- **Assert elapsed time with exact equality**, including `elapsed == 0` to prove
  no wait happened. There is no timer granularity to absorb, so loose bounds
  only weaken the test. `elapsed == 0` is the most direct available proof that a
  status was not retried.
- **Use the production constants.** Virtual time is free, so a test can drive the
  real `DefaultRequestTimeout` / `DefaultReadTimeout` / backoff intervals instead
  of millisecond stand-ins. Where a realistic value would invert the very
  relationship under test, keep the synthetic one and say so in a comment.
- **Bound every context, even when the expected path never reaches the
  deadline.** `DCIRetryClient` runs with `MaxElapsedTime(0)`, so the context is
  the only thing that stops a retry loop; without a deadline a regression spins
  virtual time at full CPU until the package timeout. With one, it fails fast and
  legibly. The deadline is a tripwire, not part of the assertion.
- **Do not let two timers come due at the same virtual instant.** Both cases of a
  `select` are then ready and the choice varies between runs — elapsed stays
  exact but attempt counts flip. In practice: don't let a backoff interval divide
  the deadline. Verify with `-count=20`.
- **The bubble clock starts at exactly midnight UTC 2000-01-01**, with zero
  nanoseconds, and advances only to the next scheduled timer deadline — so a
  test whose own durations are all whole seconds never leaves a whole-second
  instant. That is what makes HTTP-date arithmetic (`Retry-After` as a date)
  exact where a real clock would be flaky, since `http.TimeFormat` truncates to
  seconds. It is a property of the durations the test chooses, not of the
  bubble: sleep 1500ms and the clock sits at `00:00:01.5`, where the same
  arithmetic loses the remainder.
- Real network I/O is not durably blocking. Keep the server, client, and system
  under test entirely inside the bubble.

Reference examples: `internal/provider/report_async_internal_test.go` drives a full
submit/poll/cancel cycle across minutes of virtual time in milliseconds, and
`internal/provider/timeout_internal_test.go` asserts the retry client's behavior at the
shipped timeout and backoff constants.

---

## Drift Verification

All acceptance tests for resources should verify that re-applying the same configuration produces no changes:

```go
// Step 1: Create the resource
{
    Config: testAccResourceConfig(n),
    ConfigPlanChecks: resource.ConfigPlanChecks{
        PreApply: []plancheck.PlanCheck{
            plancheck.ExpectNonEmptyPlan(),
        },
    },
},
// Step 2: Verify no drift
{
    Config: testAccResourceConfig(n),  // Same config!
    ConfigPlanChecks: resource.ConfigPlanChecks{
        PreApply: []plancheck.PlanCheck{
            plancheck.ExpectEmptyPlan(),
        },
    },
},
```

### Required Test Coverage

| Test Type             | Drift Step    | Reason                                |
| --------------------- | ------------- | ------------------------------------- |
| Main tests            | ✅ Required   | Update step catches drift from create |
| Feature tests         | ✅ Required   | Feature-specific attributes           |
| Import tests          | ❌ Not needed | Tests import, not drift               |
| Import tests          | ✅ Generated config step | See [Generated Import Configuration](#generated-import-configuration) |
| Validation/Disappears | ❌ Not needed | Tests error handling                  |

### Known API Issues

When an API bug causes legitimate drift, skip the drift step with a TODO:

```go
// TODO(TICKET-ID): Enable drift verification once API returns field X.
```

---

## Resource Lifecycle Contract Test

Add every registered resource to `resourceLifecycleCases` in
`internal/provider/resource_lifecycle_contract_internal_test.go`, keyed by its
Terraform type without `doit_`. `TestResourceLifecycleCoverage` compares the
table against `Resources()` and rejects missing or stale cases, duplicate
registrations and undocumented exceptions.

`TestResourceLifecycleContract` configures fresh resources through the real
retry client on an in-memory server. It checks the request sequence and starts
Read with populated prior state. A 404 must remove the entire resource. A 500
must report an error and preserve prior state. Delete must accept 200, 204 and
404 and report errors for 403 and 500.

- For a simple resource, supply `path` for GET and DELETE with `id = "test-id"`.
  Supply `state` for other identifiers or non-empty sets needed to trigger a
  request. `newTypedTestState` fills omitted attributes with typed nulls.
- Use `etagLifecycleCase` for a stored ETag. For a mandatory lookup, supply
  `prefetch` JSON so the mutation receives the tested status. Specify
  `deleteMethod` or `deletePath` when the mutation uses another route. Use
  `deleteBody` when the payload distinguishes a reset or removal from an update.
- Explain special API behavior in `exception`. Use `emptyList` for list-based
  absence, `stateOnlyWarning` for local removal with no API request or
  `reject204` for a reset endpoint that requires 200.
- Keep resource-specific assertions such as stale ETag retries, payload
  variations and permission errors in the resource's own unit tests. Avoid duplicating
  the shared status cases.

Run the guard and contract locally with
`env -u TF_ACC go test ./internal/provider -run '^TestResourceLifecycle'`.

## Data Source Contract Test

Every registered data source belongs to exactly one shared suite. Use its
Terraform type name without `doit_` as the key.

- For a schema with both `max_results` and `page_token`, add a
  [pagination case](#shared-pagination-tests) to `listDataSourceCases`.
- For every other schema, including unpaged collections, add a case to
  `dataSourceContractCases` in `internal/provider/data_source_contract_internal_test.go`.
  Use `idDataSourceCase("/analytics/v1/alerts/test-id")` for a GET with
  `id = "test-id"`. Otherwise supply the request `path`, the `method` if
  different from GET and the minimal known Terraform `config` as JSON.
  Omitted fields decode as typed nulls. Omit `config` for an empty configuration.

`TestDataSourceContractCoverage` compares both tables with `DataSources()`.
It requires a nonempty name after the `doit_` prefix and rejects missing,
stale and overlapping cases and duplicate registrations. Both suites use
the registered constructor for every read.
`TestListDataSourcePaginationCoverage` verifies the schema-based split.

`TestDataSourceContract` calls the registered constructor for each read and
configures the real retry client against an in-memory test server. With known
inputs, both 404 and 500 must reach the expected method and path exactly once,
produce one error identifying the failure and leave state null. The server and
read run inside `synctest.Test` so an unexpected retry fails on the request
count and elapsed virtual time. For asynchronous reports the tested request
is the initial submission.

The test makes each lookup or filter input unknown independently. It also
walks every populated descendant in the fixture, including list elements
and nested fields such as `config.metrics[0].value` and
`config.dimensions[0].id`. Each case leaves the
parent containers and sibling values intact. String lists get an additional
case with one known and one unknown element even when omitted in the fixture.
Every source with a lookup or filter input repeats one case with a known
`timeouts.read` to check that deferral preserves it.
When only `timeouts` is configurable, the suite exercises an unknown object
and an unknown `timeouts.read` automatically. For every read that guards the
whole configuration and has other inputs, set `checkTimeouts: true` to cover
both cases with known lookup inputs.

A deferred read must make no requests, return no errors and set every
computed-only attribute unknown. Inputs stay as configured. For
`Optional+Computed` attributes, list fields the API always replaces in
`results` and fields the read fills in only when omitted in `echoes`.
Include explicit values for defaulted inputs such as recommendation
`region` and `granularity`. While each required input is unknown, the suite
omits configured fields in `echoes` together and one at a time. Only the
omitted fields should become unknown. Configured siblings must stay intact.
Give each `results` field a known value in the fixture so the test can catch
a read that incorrectly preserves it. The timeout cases also check the
behavior when these fields are omitted.
Keep specialized tests for nested unknowns, mapping, invalid responses,
specific diagnostic wording and Terraform Core planning behavior.

Run both suites locally with
`env -u TF_ACC go test ./internal/provider -run '^(TestDataSourceContract|TestListDataSource)'`.

## List Data Sources

### Shared pagination tests

`list_data_source_pagination_internal_test.go` tests every paged list data source from one table, `listDataSourceCases`. A new data source with `max_results` and `page_token` gets an entry there (`TestListDataSourcePaginationCoverage` fails without one). The entry holds the list path, the JSON key and the attribute of the items, a minimal item, the required inputs and the [row-count kind](../implement-datasource/SKILL.md#row-count). The rows:

- **Unknown inputs** use the shared contract to vary each input independently, including filters, `max_results`, `page_token` and `timeouts.read`. A separate matrix combines unknown `timeouts` with omitted, known and unknown `max_results` and omitted or known `page_token`. Deferred reads make no requests. Every computed-only attribute and `page_token` must be unknown and all other inputs must stay as configured.
- **Auto mode**: pages of 2, 1 and 1 items with `rowCount` omitted, null, and present. The present value differs from the number of items served (10 against 4), so a test can tell an API total from a fetched count. It also grows by one on every later response, so a data source that takes the count from a later page fails. Rows that expect no next page require `page_token` to be null, not `""`, because a chained read guarded by `page_token != null` would treat `""` as a token. One row starts from a configured `page_token`, and one row serves empty, empty, then non-empty pages.
- **Single page**: the next token and the row count; the last page returns no token; and a page without `rowCount`.

Set `filters` in a pagination case to repeat the unknown-input checks with
known filters, as in `alerts`. This checks that deferral preserves the
configured values while retaining the cases where filters are omitted.
Keep endpoint-specific mapping and filter behavior in the data source’s own `_internal_test.go`.

### Acceptance tests

The live tenant hides branches: an endpoint whose `rowCount` is optional may send it on every request, so the fallback never runs live.

- A helper that sizes the fixture (to skip a pagination test on a small tenant) requests the threshold it needs as `maxResults` and reports whether the count came from the API. One item with a `len(items)` fallback can never reach a threshold of 2. Test the helper against a fake server, with and without `rowCount`.
- An assertion on `row_count` depends on the kind. With an API total, every read reports the same total. Without one, each read reports its own item count, so a `max_results = 1` read and a read from its `page_token` differ. Put the check in a function and cover both branches with a table test. `extended_metrics_row_count_probe_internal_test.go` and `TestExtendedMetricsDataSourceRowCountFallbackDiffersBetweenReads` show the pattern.
- A chained read in a test config is safe only when the test skips on a tenant whose first page is also its last; see [Examples that chain `page_token`](../implement-datasource/SKILL.md#examples-that-chain-page_token).

### Measuring a cached endpoint

Some list endpoints cache upstream results for a few minutes, so a crawl right after another probe measures the cache. One Slack channel crawl took 5 s with a warm cache and 19 s after the 5-minute TTL had passed. Before you remove a rate-limit or duration `t.Skip`, or decide to keep it, probe cold: wait out the TTL, then measure. If the skip stays, put the measured numbers in its reason.

---

## Overlay Pattern Tests

Every plan-first resource must have these test categories:

| Test                                    | What It Verifies                                                                                                                                                                    |
| --------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Create + drift check**                | Create, then re-apply with `ExpectEmptyPlan()`                                                                                                                                      |
| **Update + drift check**                | Create, modify, then re-apply with `ExpectEmptyPlan()`                                                                                                                              |
| **Import + drift check**                | Create, import, then re-apply with `ExpectEmptyPlan()`                                                                                                                              |
| **Import + generated config**           | Create, then an import block with `-generate-config-out` (`ImportBlockWithID` + `GenerateConfig`); the generated configuration must validate and plan as a no-op import |
| **Omitted Optional+Computed**           | Omit each field, verify no drift after API assigns defaults                                                                                                                         |
| **null↔[] consistency (non-clearable)** | Omit list fields, assert `ListSizeExact(0)` on Create AND drift-check                                                                                                               |
| **null↔[] consistency (clearable)**     | Omit clearable list fields, assert `knownvalue.ListExact([]knownvalue.Check{})` on Create AND drift-check                                                                           |
| **Clearing lifecycle**                  | Set a clearable attribute → drift check → clear it → drift check (see [Clearing Optional+Computed Attributes](../implement-resource/SKILL.md#clearing-optionalcomputed-attributes)) |
| **Clearing with a sibling change**      | Clear the attribute (and, for a leaf in an optional nested object, remove the whole object) in the same step that changes another attribute of the parent; assert it is cleared after one apply and the next plan is empty. A leaf modifier is skipped while its parent plans unknown (see [Clearing Optional+Computed Attributes](../implement-resource/SKILL.md#testing-requirements)) |
| **API normalization**                   | Use values the API will normalize, verify user value preserved                                                                                                                      |
| **Value with boolean flags**            | Omit booleans, verify they resolve to `false` not `Unknown`                                                                                                                         |
| **ModifyPlan / plan modifier plan shape** | Plan checks (`ExpectUnknownValue` / `ExpectKnownValue`) for any `ModifyPlan` logic or custom plan modifier that reads or decides on omitted or computed values (see below)                                           |

### Pin the real plan shape for ModifyPlan logic

For `ModifyPlan` logic that reads omitted or computed attributes, do not guess what the plan holds. Add a small acceptance test that asserts the real plan with `ConfigPlanChecks.PreApply` (`plancheck.ExpectUnknownValue` / `plancheck.ExpectKnownValue`), then build the unit-test plans from that shape. A unit test whose plan is pre-filled with the stored value passes against a guard that never fires in practice.

Templates from the attribution-report guard (`internal/provider/report_attribution_validation_test.go`):

- `TestAccReport_OmittedDataSourceIsUnknownOnUpdate`: an omitted Optional+Computed attribute plans Unknown when another attribute changes.
- `TestAccReport_IgnoredDataSourceKeepsStoredPlanValue`: with `lifecycle.ignore_changes`, the plan keeps the stored value while config says another.
- `TestAccReport_PlanShapeOfOmittedOptionalComputed` (`report_plan_shape_test.go`): one resource, all four shapes (unchanged, unknown, schema `Default`, clearing modifier). `PreApply` plan checks cannot run with `PlanOnly`, so those steps apply.
- Make a probe that asserts "the value is kept" able to fail: first check the tenant default differs from the value you store, and add a control resource created without the attribute. `TestAccReport_OmittedDataSourceKeepsStoredValueOnUpdate` first passed vacuously because the tenant default was the stored value.
- Unit side: `TestReportResource_ModifyPlan_AttributionReportReadOnly` (`attribution_validator_internal_test.go`).
- To find out why an attribute plans unknown, write a throwaway plan check that logs `rc.Change.Before`, `rc.Change.After` and `rc.Change.AfterUnknown` for the resource. Run it in `PreApply` and in `PostApplyPostRefresh`. The difference between `Before` and `After` is what made the framework mark the computed attributes unknown.

### Unit tests for plan helpers

- **Never compare a result with the input variable.** Build the expected value fresh (a second literal, or a second call to the builder). A helper may modify its input, and then `got == input` passes whatever the helper did. A broken fallback in `planSetNestedAttributesFromState` went unnoticed through two review rounds this way.
- **Decision table.** As for validators (see [implement-validator](../implement-validator/SKILL.md)), a helper that reads config, plan and state needs a table test over null, unknown and known config values against each attribute class: Required, Optional, Optional+Computed without and with a clearing modifier, Computed-only, and an attribute with a schema `Default`. A table like this catches two bugs a happy-path test missed: element pairing that treated unknown and omitted values as wildcards, and a false "Duplicate Set Elements" error for unknown values.
- **Generic set code needs permutations.** Run every element order, elements that overlap in omitted or unknown values, and new and removed elements. First-fit matching passed 2 of the 4 orders of a two-element case.
- **Plan modifiers: fill the whole request.** `planmodifier.*Request` carries the attribute's `ConfigValue`/`PlanValue`/`StateValue` and also the full `Config`, `Plan` and `State` that the modifier reads siblings from. Set both, consistently: a modifier that calls `req.Plan.GetAttribute` never looks at `PlanValue`, and an empty `tfsdk.Plan` makes it read nothing or fail. Cover create (state null) and update, and a row where the sibling path is missing, to see that the modifier returns an error instead of a silent null.
- **Seed the response plan in `ModifyPlan` tests.** The framework hands `ModifyPlan` a response whose `Plan` is the request plan, so build it the same way: `&resource.ModifyPlanResponse{Plan: req.Plan}` (or `tfsdk.Plan{Schema: s, Raw: planRaw.Copy()}`). An empty `&resource.ModifyPlanResponse{}` works only while `ModifyPlan` never touches `resp.Plan`. In #483 it panicked as soon as `doit_budget`'s `ModifyPlan` started writing to it. The `modifyplanresp` linter flags a response built without `Plan` in test files.
- **Give each row inputs shaped like the framework's.** The config, plan and state of a row must be what Terraform would hand the helper for that row: a configured value is planned as that value, and an omitted Optional+Computed or Computed value is unknown only when nothing supplies a known one. It keeps the prior value when nothing else in the plan changes, takes a schema `Default`, or takes the value an earlier plan modifier proposed (see [Pin the real plan shape](#pin-the-real-plan-shape-for-modifyplan-logic)). Give a row each shape that can occur, not just unknown, including a value the configuration sets to an unknown reference: that is a change, not an omitted attribute. On create, an omitted Optional+Computed attribute is null in the configuration. In the plan it is unknown, unless a schema `Default` or a plan modifier supplies a value, which can be null. A modifier can also keep it unknown while one of its dependencies is unknown. One fixed plan for every row (for example always unknown) leaves the rows where the plan is known untested, and a "left alone" row cannot fail. Use populated values, and make the prior state differ from the plan: with all-null objects, a helper that copies the state into the plan or clears a field produces the same value and goes unnoticed.
- **Assert the exact output, not a class of it.** Compare with a freshly built expected value. `IsUnknown()` or `!IsNull()` passes when a helper overwrites a known value with another of the same class, and `len(paths) == 1 && paths[0] == p` reduced to a boolean passes a wrong or extra path on a row that expects none. A negative row asserts the empty result (no replace paths, no diagnostics); a positive row asserts exactly the expected result. For a planned set or object, compare the complete plan (the fresh defaults plus the row's expected overrides), not only the attributes the row is about: otherwise a wrong sibling attribute or an extra element passes.
- **Prove the table can fail.** Before pushing a new table, mutate the code under test (weaken its condition, make it overwrite a known value, add an extra output) and check that at least one row fails, then revert. Make sure the mutant compiles: a mutation that leaves a variable unused fails the build, and a script that counts failing rows reads that as zero. Run the unmutated baseline in the same session: a row whose expectation is wrong shows up there.

---

## Generated Import Configuration

Every resource's happy-path import test ends with an import-block step that
generates configuration. `terraform plan -generate-config-out` copies every
Optional and Optional+Computed attribute from state into HCL, so a validator
that rejects a value Read itself writes (an empty list, a default the API fills
in) breaks generated configuration, and nothing else notices. #440 hit this:
state held `attachments = []` for a commitment entry and the validator rejected
the generated config.

```go
{
    ResourceName:    "doit_x.this",
    ImportState:     true,
    ImportStateKind: resource.ImportBlockWithID,
    GenerateConfig:  true,
},
```

- Put it after the `ImportStateVerify` step. Copy that step's `ImportStateId` /
  `ImportStateIdFunc` when the ID is not the plain `id`.
- The step fails if the generated configuration does not validate or does not
  plan as a no-op import. No `ImportStateVerify` is needed.
- Give number attributes fractional values that are not exact in binary (`0.1`,
  `12.34`; not whole numbers or halves). The framework compares numbers at full
  precision, and a Read that keeps the binary float64 (`types.Float64Value`)
  makes the import plan an update that only these values show (#528). See
  `TestAccAlert_FractionalValues` (`alert_resource_test.go`),
  `TestAccBudget_FractionalValues` (`budget_fractional_values_test.go`), and
  `TestAccReport_FractionalValues` (`report_edge_cases_test.go`).
- Use the test whose config sets the most Optional attributes (a group, not a
  minimal single), and run the step on a minimal configuration too. Omitted lists
  read back as `[]` and end up in the generated configuration, which a validator
  may reject (#482); a full configuration never exercises that.
- For a resource whose test imports a pre-existing object that the test config
  already declares (`doit_customer`, `doit_asset`), append the step after the
  existing import and drift checks, with the import ID and no
  `ImportStatePersist`. After step 1 terraform-plugin-testing imports into
  `<type>.generated` (`github.com/hashicorp/terraform-plugin-testing/helper/resource/testing_new_import_state.go`), so it does not clash with
  the declaration.
- A failure means fix the validator or schema to accept what Read writes, and
  add a unit case for it; do not weaken the step.

---

## List Attribute Coverage

All list attributes must have explicit test coverage for both:

1. **Empty list** (`attribute = []`) — user explicitly sets empty
2. **Omitted** — user doesn't specify the attribute

```go
func TestAccResource_WithEmptyLists(t *testing.T) {
    resource.ParallelTest(t, resource.TestCase{
        Steps: []resource.TestStep{
            {
                Config: testAccResourceWithEmptyLists(),
                ConfigStateChecks: []statecheck.StateCheck{
                    statecheck.ExpectKnownValue(
                        "doit_resource.test",
                        tfjsonpath.New("my_list"),
                        knownvalue.ListExact([]knownvalue.Check{})),
                },
            },
        },
    })
}
```

> [!CAUTION]
> **Never assert emptiness with `TestCheckResourceAttr(addr, "attr.#", "0")`** (or `.%` for maps and objects).
> terraform-plugin-testing treats a missing count key as zero, so the check also passes when the attribute is
> null — and when a parent object is null, so it can pass without the attribute existing at all. Use
> `knownvalue.ListExact([]knownvalue.Check{})`, `SetExact`, `MapExact` or `ObjectExact` as above; they fail on
> null. To assert that an attribute is null, say so with `knownvalue.Null()`. The `zerocount` linter enforces
> this; suppress with `//nolint:zerocount // <reason>` only where "absent or empty" is really the intent.

---

## Set Nested Attribute Coverage

Set elements are planned by `planSetNestedAttributesFromState` (see
[Set Nested Attributes](../implement-resource/SKILL.md#set-nested-attributes)).
The drift step after create is what exposes a missing or broken set planner, so
every set-nested attribute needs these acceptance steps, each followed by an
`ExpectEmptyPlan()` drift check:

| Step | Why |
| --- | --- |
| Create with every element Optional+Computed attribute **omitted** | Omitted O+C attributes are wildcards when matching prior elements |
| Change **one** attribute of **one** of **two or more** elements | Only that element may change; assert the others keep their computed values. A single-element set cannot show this |
| Change an attribute **outside** the set | The set must stay unchanged, not show replaced elements |
| Add an element, then remove one | Set membership updates in place |
| Values the API normalizes inside an element | Read must keep the planned spelling, or the overlay cannot pair the element |
| Import + drift check | Read builds the set with no prior state |

Assert set contents with `knownvalue.SetExact` / `knownvalue.SetPartial` of
`knownvalue.ObjectPartial` checks: elements have no index for `tfjsonpath`.

For unit tests of the planner itself, build `tftypes` values for config, plan and
state as in `modifyplan_set_nested_internal_test.go`. The planned value must be what
the framework produces: Computed attributes the config leaves null are unknown.
Cover every element order and elements that overlap in omitted or unknown values
(see [Unit tests for plan helpers](#unit-tests-for-plan-helpers)).

---

## Testing Custom Generated Types

Generated custom types (e.g., `RulesValue`) have an internal `state` field. **Never construct them with struct literals** — use `NewXxxValueMust()`:

```go
// WRONG — state field zeroed, IsNull() returns true even with populated fields
ruleVal := resource_allocation.RulesValue{
    Action: basetypes.NewStringValue("create"),
}

// CORRECT — state properly initialized
attrTypes := resource_allocation.RulesValue{}.AttributeTypes(ctx)
ruleVal := resource_allocation.NewRulesValueMust(attrTypes, map[string]attr.Value{
    "action": basetypes.NewStringValue("create"),
    "name":   basetypes.NewStringNull(),
    // ...
})
```

### Constructing API Response Objects with Nullable Fields

When constructing `models.*` structs in unit tests, use `valueToNullable` for fields that are `nullable.Nullable[T]` in `models_gen.go`:

```go
// OLD — pointer field
apiResp := &models.Allocation{
    Rule: &models.AllocationRule{Formula: "A"},
}

// NEW — nullable field
apiResp := &models.Allocation{
    Rule: valueToNullable(models.AllocationRule{Formula: "A"}),
}
```

Check `models_gen.go` for the actual field types — both `*T` and `nullable.Nullable[T]` coexist.

### Test Helper Pattern

Create helpers for constructing properly initialized values:

```go
type ruleSpec struct {
    action     string
    name       string
    nameIsNull bool
}

func createRulesValue(ctx context.Context, spec ruleSpec) resource_allocation.RulesValue {
    attrTypes := resource_allocation.RulesValue{}.AttributeTypes(ctx)
    return resource_allocation.NewRulesValueMust(attrTypes, map[string]attr.Value{
        "action": basetypes.NewStringValue(spec.action),
        "name":   nameVal,
        // ...
    })
}
```

### Shared test helpers

Look here before adding a helper. Move helpers shared across families out of the first entity’s test file so the acceptance selector can trace dependencies accurately.

| File | Reuse for |
|------|-----------|
| `testhelpers_internal_test.go` | Unit fixtures, JSON and diagnostic assertions, recording servers, typed state, schema helpers, `readTestDataSource` and `readDataSourceFixture` |
| `onboarding_internal_test.go`, `onboarding_data_source_internal_test.go`, `onboarding_requirements_internal_test.go` | Shared v2 onboarding servers, state inspection, diagnostic checks and requirements fixtures |
| `acc_fixtures_test.go`, `acc_helpers_test.go` | Main acceptance fixtures, drift checks, data source steps and generated imports |
| `acc_knownvalue_test.go`, `acc_list_pagination_test.go` | List assertions and pagination row counts |
| `acc_notification_test.go`, `acc_service_account_test.go`, `onboarding_acc_test.go` | Shared acceptance helpers for the corresponding families |

### File Naming (`_internal_test.go` vs `_test.go`)

`internal/provider/` enforces a strict filename boundary between unit tests and acceptance tests (guarded by the `testseparation` custom linter in `tools/linters/testseparation/`):

- **`*_internal_test.go` — unit tests only:** Every non-`TestAcc*` `Test*` function (including `resource.UnitTest` tests, validator tests, and unit tests of acceptance-test helpers) MUST live in a `*_internal_test.go` file. Never place `TestAcc*` functions, `init()`, or declarations referenced by acceptance tests in `*_internal_test.go`, so touching any `*_internal_test.go` file requires zero acceptance test runs. Companion filenames mirror their production file (e.g., `report_async.go` → `report_async_internal_test.go`, `customer_validator.go` → `customer_validator_internal_test.go`, `modifyplan_set_nested.go` → `modifyplan_set_nested_internal_test.go`). Unit tests of unexported `package provider_test` acceptance helpers may declare `package provider_test` inside a `*_internal_test.go` file.
- **Non-`_internal_test.go` `*_test.go` — acceptance tests and shared acceptance helpers only:** Must define only `TestAcc*` test functions (plus `TestMain` solely in `provider_test.go`) or helper-only files (`acc_fixtures_test.go`, `acc_helpers_test.go`, `acc_knownvalue_test.go`, `acc_list_pagination_test.go`, `acc_notification_test.go`, `acc_service_account_test.go`, `onboarding_acc_test.go`, `export_test.go`), and must not reference any declaration from a `*_internal_test.go` file. Never mix unit tests into acceptance test files.

### `TestAcc*` Naming & Single-Entity File Convention

Acceptance test names and files follow one unambiguous naming convention (guarded by the `testaccnaming` custom linter in `tools/linters/testaccnaming/`):

- **Non-onboarding resources (`New<Entity>Resource` → `doit_<snake>`):** Name functions `TestAcc<Entity>` or `TestAcc<Entity>_<Case>` (never `TestAcc<Entity>Resource_*`) in `<snake>_*_test.go` (never `<snake>_data_source_test.go`).
- **Non-onboarding data sources (`New<Entity>DataSource` → `doit_<snake>`):** Name functions `TestAcc<Entity>DataSource` or `TestAcc<Entity>DataSource_<Case>` in `<snake>_data_source*_test.go`.
- **Onboarding (v2):** Name functions `TestAccOnboarding<Aws|Gcp|Azure><Billing|Cloudconnect><Name>` in `<product>_v2_<cloud>_*_test.go`.
- **Single-entity file rule:** Every acceptance test file in `internal/provider/` defines `TestAcc*` tests for at most one entity prefix (never mix multiple resources, resources with data sources, singular with plural data sources, or onboarding with non-onboarding tests). Shared non-onboarding helpers live in `acc_*_test.go`; shared onboarding helpers live in `onboarding_acc_test.go`.
- **Anchored regex selection:** Every entity's full suite can be selected without prefix collisions via `^TestAcc<Entity>(_|$)` or `^TestAcc<Entity>DataSource(_|$)`.

---

## Test Performance

### Parallel Execution

**Acceptance tests use `resource.ParallelTest()`** unless they touch shared state:

```go
func TestAccResource_Basic(t *testing.T) {
    resource.ParallelTest(t, resource.TestCase{...})
}
```

A `ParallelTest` must be safe to overlap with **any** other test, including the
serial tests of another run: other PRs and pushes to `main` run their acceptance
tests at the same time on the same tenant. Unique resource names make that safe.
Never rely on Go running sequential tests before parallel ones; that holds inside
one test binary, not across CI runs.

**Serial tests.** A test that changes a singleton or a shared fixture (the
customer, the active theme, `TEST_INVITE_EMAIL`, the shared support ticket, the
connection of `TEST_AWS_ACCOUNT_ID` or the GCP service account, the quantity of
`TEST_ASSET_ID`), or that asserts on state such a test changes, uses `resource.Test`
with the reason in the nolint comment:

```go
resource.Test(t, resource.TestCase{ //nolint:paralleltest // sequential: shares TEST_INVITE_EMAIL
```

`tools/select-acc-tests` treats every main `TestAcc*` function that calls
`resource.Test` as serial (call it directly in the test: a helper that wraps it is
an error). CI runs serial tests in the `Run Serial Acceptance Tests` job, which
holds the concurrency group `acceptance-tests-serial` across all runs, and every
other selected test in `Run Acceptance Tests`, whose group is per ref and which
passes the serial tests to `-skip`. Neither job cancels a running job: an
interrupted test leaves the objects it created on the tenant.
Keep the serial set small: each serial test makes every run that selects it wait
for the others.

There is no allocation sweeper: a test must clean up what it creates, and a run
must never delete objects it did not create, because another run may be using them.

> **Linter:** `paralleltest` — flags `resource.Test()` usage; serial tests suppress it with the reason.

### Caching Expensive Helpers

Use `sync.Once` for helpers that paginate through all resources:

```go
var (
    alertCount     int
    alertCountOnce sync.Once
)

func getAlertCount(t *testing.T) int {
    t.Helper()
    alertCountOnce.Do(func() {
        alertCount = computeAlertCount(t)
    })
    return alertCount
}
```

### Checklist for New Tests

- [ ] Use `resource.ParallelTest()`
- [ ] Add drift verification step (`ExpectEmptyPlan()`)
- [ ] Every clearable attribute: also clear it in the same step as a sibling change (a nested leaf: also remove the whole parent object)
- [ ] Category B wrapper object (preserved on omission, see [Leaves below an omitted Category B wrapper](../implement-resource/SKILL.md#leaves-below-an-omitted-category-b-wrapper)): declare the resource without the wrapper, change a value below it through the API in `PreConfig`, and expect an empty plan. Then change another attribute and assert that the stored value is still there after the apply. Also remove a configured wrapper and expect an empty plan after that apply
- [ ] Add the `GenerateConfig` import-block step to the import test, on a full and on a minimal configuration
- [ ] Cover empty lists and omitted attributes
- [ ] For `ModifyPlan` logic reading omitted/computed values, pin the real plan shape with plan checks
- [ ] Build expected values fresh, never from the input the code under test received
- [ ] Plan helpers: null/unknown/known × attribute-class decision table with framework-shaped inputs per row; set code: every element order
- [ ] Assert exact outputs (empty result on negative rows), then mutate the code under test once to see a row fail
- [ ] New custom plan modifier: decision table of the modifier plus an acceptance plan-shape test, and the [modifier decisions](../implement-resource/SKILL.md#writing-a-custom-plan-modifier-decisions-to-make) answered
- [ ] Set attributes: change one element of two and assert the other keeps its computed values
- [ ] Use unique resource names
- [ ] Cache expensive helpers with `sync.Once`
- [ ] Error-status handling: test through `newClientWithHTTPClient` (v1) or `newAPIClientsWithHTTPClient` (`.v2`), not only a plain generated client
- [ ] Add each new resource to [the lifecycle contract](#resource-lifecycle-contract-test)
- [ ] Add every unpaged data source, including collections, to [the data source contract](#data-source-contract-test).
- [ ] Add generated conversions to `schemaParityCases` in `generated_value_convert_internal_test.go`.
- [ ] New paged list data source: add it to `listDataSourceCases` with its measured row-count kind
- [ ] `row_count` assertions in acceptance tests: one branch per kind, covered by a table test
- [ ] Before changing a rate-limit `t.Skip`, measure the endpoint cold
