---
name: prepare-release
description: Prepare a new release by updating all versions, dependencies, tools, CI actions, pre-commit hooks, changelog, and documentation.
---

# Prepare Release

This skill guides you through preparing a new release of the terraform-provider-doit.

## Prerequisites

// turbo-all

1. Read the relevant skills in `.agents/skills/` for context on provider conventions.
2. Confirm the target version number with the user (e.g., `v1.3.0`).
3. Create a release branch from `main`:
   ```bash
   git checkout main && git pull origin main
   git checkout -b release/v<VERSION>
   ```

---

## Step 1: Update Go Version

Check for the latest stable Go release:

```bash
# Check current version in go.mod
head -5 go.mod
```

1. Search the web for the latest Go stable release version.
2. If a new version is available, update:
   - `go.mod` — the `go` directive (line 3).
   - `tools/linters/go.mod` — the `go` directive of the custom linters module, a **separate Go module** that is easy to miss. Find every module with `find . -name go.mod -not -path './.git/*'` and set the same version in each.
   - `README.md` — the Go requirement (line mentioning `Go >= X.XX`).
   - `flake.nix` — **only for major Go releases** (e.g., 1.26 → 1.27), NOT for patch releases (e.g., 1.26.0 → 1.26.1). Patch releases are picked up automatically by nix via the existing `go_1_XX` package. For major releases, update the `go` package reference (e.g., `go_1_26` → `go_1_27`) and find a new nixpkgs commit that includes the new Go package on [NixOS/nixpkgs](https://github.com/NixOS/nixpkgs).
3. After changing Go version, run `go mod tidy` in every module:
   ```bash
   go mod tidy
   (cd tools/linters && go mod tidy)
   ```

---

## Step 2: Update Go Dependencies

Update all direct and indirect Go dependencies, in the root module **and** the custom linters module:

```bash
go get -u ./...
go mod tidy
(cd tools/linters && go get -u ./... && go mod tidy)
```

Verify the build compiles successfully, and run the analyzer tests (CI runs them in `golangci-lint.yml`; the module has no acceptance tests, `env -u` only guards against a shell that exports `TF_ACC`):

```bash
go build ./...
(cd tools/linters && go build ./... && env -u TF_ACC -u TF_ACC_SWEEP go test ./...)
```

### Review Release Notes for Breaking Changes

For each **direct** dependency in `go.mod` (the first `require` block), check the release notes for breaking changes:

| Dependency                                        | Check for                                                                                                                        |
| ------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `hashicorp/terraform-plugin-framework`            | [Changelog](https://github.com/hashicorp/terraform-plugin-framework/blob/main/CHANGELOG.md) — breaking API changes, deprecations |
| `hashicorp/terraform-plugin-testing`              | [Changelog](https://github.com/hashicorp/terraform-plugin-testing/blob/main/CHANGELOG.md) — new test helper patterns             |
| `hashicorp/terraform-plugin-go`                   | [Changelog](https://github.com/hashicorp/terraform-plugin-go/blob/main/CHANGELOG.md) — protocol changes                          |
| `hashicorp/terraform-plugin-framework-validators` | [Changelog](https://github.com/hashicorp/terraform-plugin-framework-validators/blob/main/CHANGELOG.md) — new validators          |
| `oapi-codegen/runtime`                            | [Releases](https://github.com/oapi-codegen/runtime/releases) — request/response handling changes                                 |
| `cenkalti/backoff/v5`                             | [Releases](https://github.com/cenkalti/backoff/releases) — retry behaviour changes                                               |

Report any relevant findings to the user before proceeding.

---

## Step 3: Update Go Tools

The `tool` directive in `go.mod` lists the Go tools used by this project. Update them:

```bash
# Update each tool to latest
go get github.com/doitintl/terraform-plugin-codegen-framework/cmd/tfplugingen-framework@latest
go get github.com/doitintl/terraform-plugin-codegen-openapi/cmd/tfplugingen-openapi@latest
go get github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@latest
go get github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@latest
go mod tidy
```

Verify code generation still works:

```bash
make generate
make generate-v2
make docs
```

### Bump the api-ruleset pin

`GNUmakefile` pins the [`doiteng/api-ruleset`](https://github.com/doiteng/api-ruleset) release that `make lint-spec` and the `evaluate-api` skill use (`RULESET_VERSION`). The repo has no Renovate or Dependabot, and a private GitHub release cannot be tracked without a token, so the bump happens here. It needs `gh` access to that repository.

1. Find the latest release and bump `RULESET_VERSION` in `GNUmakefile`:
   ```bash
   gh release list -R doiteng/api-ruleset --limit 3
   ```
2. Read the release notes of every release between the old and the new version for renamed or removed rule ids (a rename is a breaking change under api-ruleset's SemVer policy, but the project is still on 0.x). Report what you find to the user:
   ```bash
   gh release view v<VERSION> -R doiteng/api-ruleset --json body --jq .body
   ```
3. Check that the skills still cite rules that exist, and fix every reference it flags (usually in `evaluate-api`):
   ```bash
   make check-ruleset-refs
   ```
4. Smoke-test the new ruleset and the vacuum version it pins on the committed v2 spec (the first run compiles vacuum):
   ```bash
   make lint-spec SPEC=OpenAPI/openapi_spec_v2.yml
   ```

### Update the test runner (`gotestsum`)

The acceptance-test suite runs through [`gotestsum`](https://github.com/gotestyourself/gotestsum), which is **pinned by version in two places that must stay in sync**:

- `GNUmakefile` — the `GOTESTSUM := go run gotest.tools/gotestsum@vX.Y.Z` line.
- `.github/workflows/tests.yml` — the `go install gotest.tools/gotestsum@vX.Y.Z` step.

Check the [latest release](https://github.com/gotestyourself/gotestsum/releases) and, if newer, update the pin in **both** files to the same version. The JUnit output it produces (`test-results.xml`) is consumed by the `mikepenz/action-junit-report` action in `tests.yml` (updated in Step 4).

---

## Step 4: Update GitHub Action Versions

Check for newer versions of all GitHub Actions used in `.github/workflows/`:

| Action                          | Current                   | Check                                                                 |
| ------------------------------- | ------------------------- | --------------------------------------------------------------------- |
| `actions/checkout`              | Check current pinned hash | [Releases](https://github.com/actions/checkout/releases)              |
| `actions/setup-go`              | Check current pinned hash | [Releases](https://github.com/actions/setup-go/releases)              |
| `hashicorp/setup-terraform`     | Check current pinned hash | [Releases](https://github.com/hashicorp/setup-terraform/releases)     |
| `goreleaser/goreleaser-action`  | Check current pinned hash | [Releases](https://github.com/goreleaser/goreleaser-action/releases)  |
| `crazy-max/ghaction-import-gpg` | Check current pinned hash | [Releases](https://github.com/crazy-max/ghaction-import-gpg/releases) |
| `golangci/golangci-lint-action` | Check current pinned hash | [Releases](https://github.com/golangci/golangci-lint-action/releases) |
| `mikepenz/action-junit-report`  | Check current pinned hash | [Releases](https://github.com/mikepenz/action-junit-report/releases)  |
| `dorny/paths-filter`            | Check current pinned hash | [Releases](https://github.com/dorny/paths-filter/releases)            |

### Update procedure for each action:

1. Find the latest release tag (e.g., `v6.1.0`).
2. Get the full commit SHA for that tag:
   ```bash
   git ls-remote https://github.com/<owner>/<repo>.git refs/tags/<tag>
   ```
   If the result is a tag object (not a commit), dereference it:
   ```bash
   git ls-remote https://github.com/<owner>/<repo>.git refs/tags/<tag>^{}
   ```
3. Update the SHA and version comment in **all workflow files** that use the action:
   - `.github/workflows/release.yml`
   - `.github/workflows/tests.yml`
   - `.github/workflows/onboarding-acceptance.yml`
   - `.github/workflows/golangci-lint.yml`

**Format:** `uses: owner/action@<full-sha> # <version-tag>`

**Do not re-sync `release.yml` from HashiCorp's scaffolding or revert its permissions.** It intentionally diverges from upstream: `permissions: {}` at the workflow level with `contents: write` granted only on the `goreleaser` job (Aikido flags workflow-level write permissions). Keep this layout when editing the file, and put any new permission on the job that needs it.

---

## Step 5: Update Pre-commit Hooks

Check for newer versions of pre-commit hook repos in `.pre-commit-config.yaml`:

| Hook repo                     | Check                                                                               |
| ----------------------------- | ----------------------------------------------------------------------------------- |
| `pre-commit/pre-commit-hooks` | [Releases](https://github.com/pre-commit/pre-commit-hooks/releases) — update `rev:` |

The golangci-lint hook is a `local` hook that runs the custom binary (`make lint-build`), so it has no `rev:`. Check the [latest golangci-lint release](https://github.com/golangci/golangci-lint/releases) separately. If it is newer, update:

- `.custom-gcl.yml` — the `version:` the custom binary (`custom-gcl`) is built from
- `.github/workflows/golangci-lint.yml` — the `version:` field in the golangci-lint-action step
- `flake.nix` — the comment referencing the version, and the nixpkgs pin if a newer nixpkgs carries the new version (then `nix --extra-experimental-features 'nix-command flakes' flake lock` to update `flake.lock`)

`golangci-lint custom` needs a local golangci-lint of at least that version. Run `make lint` and `make lint-tools` afterwards.

---

## Step 6: Verify `.goreleaser.yml`

Compare the local `.goreleaser.yml` against the upstream HashiCorp scaffolding framework:

**Reference:** https://github.com/hashicorp/terraform-provider-scaffolding-framework/blob/main/.goreleaser.yml

Fetch the latest reference and diff:

```bash
curl -sL https://raw.githubusercontent.com/hashicorp/terraform-provider-scaffolding-framework/main/.goreleaser.yml > /tmp/goreleaser-upstream.yml
diff .goreleaser.yml /tmp/goreleaser-upstream.yml
```

If there are meaningful differences (not just whitespace), update `.goreleaser.yml` to match upstream. Report any discrepancies to the user — some divergences may be intentional (e.g., custom `ldflags`).

The same applies to `.github/workflows/release.yml` if you compare it against the scaffolding's version: its job-level `permissions` block is an intentional divergence (see Step 4) and must not be overwritten.

---

## Step 7: Verify Documentation is Up to Date

### README.md

Check and update:

- [ ] Go version requirement matches `go.mod`
- [ ] Nix flake tool versions match `flake.nix` (Go, Terraform, golangci-lint versions)
- [ ] The `# Requirements` section matches current tool versions
- [ ] The environment variables tables match `.envrc.example`
- [ ] The **Available Resources** tables list every resource and data source the provider registers. Compare them with `docs/`:
  ```bash
  ls docs/resources | sed 's/\.md$//;s/^/doit_/' | sort > /tmp/res.txt
  awk '/^### Resources/,/^### Data Sources/' README.md | grep -oE '`doit_[a-z0-9_]+`' | tr -d '`' | sort -u | comm -3 /tmp/res.txt -
  ls docs/data-sources | sed 's/\.md$//;s/^/doit_/' | sort > /tmp/ds.txt
  awk '/^### Data Sources/,/^## Documentation/' README.md | grep -oE '`doit_[a-z0-9_]+`' | tr -d '`' | sort -u | comm -3 /tmp/ds.txt -
  ```
  Both commands must print nothing. New onboarding (v2) objects go in the **Onboarding** group.
- [ ] The **Documentation** list links every guide in `docs/guides/` that users need

### .envrc.example

Check and update:

- [ ] All required env vars from `README.md` are present
- [ ] All optional env vars from `README.md` are present
- [ ] Any new env vars added since the last release are included
- [ ] Compare against the actual `.envrc.local` (but do NOT commit `.envrc.local`)

### Cross-check environment variables

- [ ] The environment variables in `.envrc.example` match what `README.md` documents

---

## Step 8: Update CHANGELOG.md

Gather all changes since the last release tag:

```bash
# Find the last release tag and gather PRs
LATEST_TAG=$(git describe --tags --abbrev=0)
echo "Last release: $LATEST_TAG"
git log "${LATEST_TAG}..HEAD" --oneline --no-merges
```

Also check the GitHub PR list for merged PRs since the last release. Use the GitHub MCP `search_issues` tool:

```
repo:doitintl/terraform-provider-doit is:pr is:merged merged:>YYYY-MM-DD
```

Write a new changelog entry at the top of `CHANGELOG.md` following the existing format:

```markdown
## v<VERSION> (<YYYY-MM-DD>)

### BREAKING CHANGES

(only if applicable)

### FEATURES

- **resource/doit_xxx**: Description ([#PR](url))

### ENHANCEMENTS

- Description ([#PR](url))

### BUG FIXES

- Description ([#PR](url))

### DOCUMENTATION

- Description

### INTERNAL

- Upgraded Go to X.XX
- Upgraded dependencies: list key upgrades
- Upgraded CI workflow actions (list versions)
```

**Categories to use** (omit empty ones):

- `BREAKING CHANGES` — only for user-facing breaking changes
- `FEATURES` — new resources or data sources
- `ENHANCEMENTS` — additions to existing resources
- `BUG FIXES` — bug fixes
- `DOCUMENTATION` — documentation-only changes
- `INTERNAL` — CI, deps, refactoring (not user-facing)

---

## Step 9: Final Verification

Run the full verification suite:

```bash
# Build
go build ./...

# Lint (custom golangci-lint binary with the project's linters, then the linters' own code)
make lint
make lint-tools

# Generate and check for drift
make generate
make generate-v2
make docs
git diff --exit-code -- docs/ internal/provider/datasource_* internal/provider/resource_* internal/provider/models OpenAPI/openapi_spec_processed.yml OpenAPI/openapi_spec_v2_processed.yml OpenAPI/2_tfplugingen-framework

# Run the unit suite (see the `testing` skill). `make test` clears TF_ACC, so it
# runs only unit tests even when TF_ACC=1 is set in your shell (e.g. from
# .envrc.local) — do NOT use raw `go test ./...`, which would run the full
# acceptance suite against the live tenant.
make test
```

If acceptance tests are desired (this makes real API calls against the live
tenant — see the `testing` skill for interpreting flaky reruns and output):

```bash
make testacc
```

---

## Step 10: Commit and Create PR

```bash
git add -A
git status
```

Review the changeset with the user before committing. Suggested commit message:

```
chore: prepare release v<VERSION>

- Upgrade Go to <version>
- Update all dependencies
- Upgrade CI actions and pre-commit hooks
- Update CHANGELOG.md
```

Create a PR. After merge, tag the release:

```bash
git tag v<VERSION>
git push origin v<VERSION>
```

The `release.yml` workflow will automatically create the GitHub release and publish to the Terraform Registry.
