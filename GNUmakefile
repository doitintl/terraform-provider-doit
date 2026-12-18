default: fmt lint lint-tools build

build:
	go build -v ./...

install: build
	go install -v ./...

lint: lint-build
	./custom-gcl run

# Build the custom golangci-lint binary with our module plugins.
# Rebuilds only when the plugin source, config, or go.sum changes.
LINT_SOURCES := $(shell find tools/linters -name '*.go' -not -path '*/testdata/*')
custom-gcl: .custom-gcl.yml .golangci.yml go.sum tools/linters/go.mod tools/linters/go.sum $(LINT_SOURCES)
	golangci-lint custom
	@touch $@

lint-build: custom-gcl

# Lint the linter source code itself with stock linters via custom-gcl.
lint-tools: lint-build
	cd tools/linters && $(CURDIR)/custom-gcl run

# Generate OpenAPI models and Terraform resource schemas
# Must be run in order: extract-inline-schemas -> openapi -> framework -> models
generate:
	go run ./tools/extract-inline-schemas -input OpenAPI/openapi_spec_full.yml -output OpenAPI/openapi_spec_processed.yml -datasources OpenAPI/1_tfplugingen-openapi/datasources.yml -resources OpenAPI/1_tfplugingen-openapi/resources.yml -extra-paths OpenAPI/extra_paths.yml
	cd OpenAPI/1_tfplugingen-openapi && go generate ./...
	cd OpenAPI/2_tfplugingen-framework && go generate ./...
	# Ensure generated JSON files end with a trailing newline (required by pre-commit end-of-file-fixer)
	for f in OpenAPI/2_tfplugingen-framework/output_datasources.json OpenAPI/2_tfplugingen-framework/output_resources.json; do \
		[ -n "$$(tail -c 1 "$$f")" ] && echo >> "$$f"; \
	done
	cd internal/provider/models && go generate .

# Generate the v2 (api-specs) models and Terraform schemas. Independent of `generate`.
# V2_SPEC can point at a local file (e.g. a downloaded external-api-v2-full.yaml)
# to exercise generation while the public spec has no paths; do not commit its output.
# The schema generator rejects an empty config, so it only runs for configs with entries.
V2_SPEC ?= OpenAPI/openapi_spec_v2.yml
V2_FRAMEWORK_DIR := OpenAPI/2_tfplugingen-framework
generate-v2:
	go run ./tools/extract-inline-schemas -input $(V2_SPEC) -output OpenAPI/openapi_spec_v2_processed.yml -datasources OpenAPI/v2/datasources.yml -resources OpenAPI/v2/resources.yml -extra-paths OpenAPI/v2/extra_paths.yml
	@if grep -qE '^  [A-Za-z0-9_]+:$$' OpenAPI/v2/resources.yml; then \
		set -e; \
		go run github.com/doitintl/terraform-plugin-codegen-openapi/cmd/tfplugingen-openapi generate -config OpenAPI/v2/resources.yml --output $(V2_FRAMEWORK_DIR)/output_resources_v2.json OpenAPI/openapi_spec_v2_processed.yml; \
		(cd $(V2_FRAMEWORK_DIR) && go run github.com/doitintl/terraform-plugin-codegen-framework/cmd/tfplugingen-framework generate resources --input output_resources_v2.json --output ../../internal/provider); \
		[ -n "$$(tail -c 1 $(V2_FRAMEWORK_DIR)/output_resources_v2.json)" ] && echo >> $(V2_FRAMEWORK_DIR)/output_resources_v2.json || true; \
	else echo "v2: no resources configured, skipping resource schemas"; fi
	@if grep -qE '^  [A-Za-z0-9_]+:$$' OpenAPI/v2/datasources.yml; then \
		set -e; \
		go run github.com/doitintl/terraform-plugin-codegen-openapi/cmd/tfplugingen-openapi generate -config OpenAPI/v2/datasources.yml --output $(V2_FRAMEWORK_DIR)/output_datasources_v2.json OpenAPI/openapi_spec_v2_processed.yml; \
		(cd $(V2_FRAMEWORK_DIR) && go run github.com/doitintl/terraform-plugin-codegen-framework/cmd/tfplugingen-framework generate data-sources --input output_datasources_v2.json --output ../../internal/provider); \
		[ -n "$$(tail -c 1 $(V2_FRAMEWORK_DIR)/output_datasources_v2.json)" ] && echo >> $(V2_FRAMEWORK_DIR)/output_datasources_v2.json || true; \
	else echo "v2: no data sources configured, skipping data source schemas"; fi
	cd internal/provider/models/v2 && go generate .

# Generate provider documentation from templates
docs:
	go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs generate --provider-name doit --rendered-provider-name terraform-provider-doit

# Validate provider documentation is up-to-date and structurally valid
validate-docs: docs
	@if [ -n "$$(git status --porcelain -- docs/)" ]; then \
		echo "ERROR: Docs are out of date. Run 'make docs' and commit the changes."; \
		git status --short -- docs/; \
		exit 1; \
	fi
	go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs validate --provider-name doit

fmt:
	gofmt -s -w -e .

# Unit suite only. All provider credentials, host configs, and TF_ACC are
# explicitly cleared so unit tests execute in a cleanroom environment even if
# .envrc.local is loaded in the developer's shell.
test:
	TF_ACC= DOIT_API_TOKEN= DOIT_HOST= DOIT_CUSTOMER_CONTEXT= DOIT_REQUEST_TIMEOUT= \
	go test -v -cover -timeout=120s -parallel=10 -count=3 -shuffle=on ./...

# gotestsum wraps `go test` and automatically reruns individual failed tests,
# which tames acceptance-test flakiness caused by the upstream API. Pinned and
# invoked via `go run` so no separate install is needed locally.
GOTESTSUM := go run gotest.tools/gotestsum@v1.13.0

# Helper to load .envrc.local for acceptance tests.
# In secondary git worktrees, loads .envrc.local from the main repository first,
# then allows local overrides in the current worktree if .envrc.local exists.
LOAD_ACC_ENV := \
	main_git_dir="$$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null)"; \
	repo_root="$$(git rev-parse --show-toplevel 2>/dev/null)"; \
	if [ -n "$$main_git_dir" ] && [ "$$main_git_dir" != "$$repo_root/.git" ] && [ -f "$$main_git_dir/../.envrc.local" ]; then \
		. "$$main_git_dir/../.envrc.local"; \
	fi; \
	if [ -f .envrc.local ]; then \
		. ./.envrc.local; \
	fi

# Run acceptance tests (loads environment from .envrc.local)
# Local targets run serial (resource.Test) and parallel tests in one process, where Go
# runs the sequential tests first. CI splits them into two jobs. A local run does not
# take CI's serial concurrency group, so its serial tests can collide with a running
# "Run Serial Acceptance Tests" job; its parallel tests are safe at any time.
# --rerun-fails retries each failed test up to N times; --rerun-fails-max-failures
# is a circuit breaker that skips reruns entirely if the initial run has many
# failures (i.e. a systemic break rather than flakiness).
testacc:
	@$(LOAD_ACC_ENV); \
	TF_ACC=1 $(GOTESTSUM) \
		--format standard-verbose \
		--rerun-fails=2 \
		--rerun-fails-max-failures=5 \
		--rerun-fails-report=/tmp/testacc-reruns.txt \
		--packages='./...' \
		--junitfile test-results.xml \
		-- -cover -timeout 120m -run '^TestAcc'

# Run a specific acceptance test
# Usage: make testacc-run TEST=TestAccBudget
# Regex anchors work: make testacc-run TEST='TestAccA$|TestAccB$'
# ($(value TEST) keeps the pattern literal; $(TEST) would let make eat the "$".)
testacc-run:
	@$(LOAD_ACC_ENV); \
	TF_ACC=1 $(GOTESTSUM) \
		--format standard-verbose \
		--rerun-fails=2 \
		--rerun-fails-max-failures=5 \
		--rerun-fails-report=/tmp/testacc-reruns.txt \
		--packages='./internal/provider/...' \
		-- -timeout 120m -run '$(value TEST)'

# Run only acceptance tests affected by changes relative to BASE (default: origin/main),
# including uncommitted working-tree changes.
# Usage: make testacc-affected [BASE=origin/main]
BASE ?= origin/main
testacc-affected:
	@set -e; \
	result=$$(go run ./tools/select-acc-tests -base "$(BASE)" -format github-output -summary-file /dev/stderr); \
	mode=$$(printf '%s\n' "$$result" | sed -n 's/^mode=//p'); \
	regex=$$(printf '%s\n' "$$result" | sed -n 's/^regex=//p'); \
	if [ "$$mode" = "none" ]; then \
		echo "No main acceptance tests affected; skipping."; \
		exit 0; \
	fi; \
	$(LOAD_ACC_ENV); \
	TF_ACC=1 $(GOTESTSUM) \
		--format standard-verbose \
		--rerun-fails=2 \
		--rerun-fails-max-failures=5 \
		--rerun-fails-report=/tmp/testacc-reruns.txt \
		--packages='./internal/provider/...' \
		--junitfile test-results.xml \
		-- -timeout 120m -run "$$regex"

# Run the onboarding acceptance tests, which use the credentials of a different
# DoiT tenant than `make testacc` and can run long.
# Usage: make testacc-onboarding [CLOUD=aws|gcp|azure|all]   (default: all)
# Tests are selected by name, TestAccOnboarding<Aws|Gcp|Azure>...
# (see onboarding_acc_test.go).
#
# Outside CI the credentials come from .envrc.onboarding, never from
# .envrc.local or the shell: a DOIT_API_TOKEN inherited from either belongs to
# the main CI tenant, which answers 403 on every billing route. The same goes for
# the TEST_AWS_*, TEST_AZURE_* and TEST_GCP_* fixtures of the main suite: they
# are cleared, so that a variable missing from .envrc.onboarding skips the test
# instead of running it against the main suite's fixture. Like .envrc.local, the
# file is also read from the main checkout when run in a worktree.
# The GCP tests run in another tenant (flexsave.tech): with CLOUD=gcp, an
# ONBOARDING_GCP_API_TOKEN in .envrc.onboarding (not one from the shell) replaces
# DOIT_API_TOKEN. CLOUD=all
# runs every cloud with DOIT_API_TOKEN, so the GCP tests need CLOUD=gcp.
# In CI (CI=true) the workflow passes the credentials as environment variables.
# --rerun-fails=1 because a rerun of a long test is expensive.
CLOUD ?= all
LOAD_ONBOARDING_ENV := \
	if [ -n "$$main_git_dir" ] && [ "$$main_git_dir" != "$$repo_root/.git" ] && [ -f "$$main_git_dir/../.envrc.onboarding" ]; then \
		. "$$main_git_dir/../.envrc.onboarding"; \
	fi; \
	if [ -f .envrc.onboarding ]; then \
		. ./.envrc.onboarding; \
	fi
testacc-onboarding:
	@case "$(CLOUD)" in \
		aws) clouds='Aws' ;; \
		gcp) clouds='Gcp' ;; \
		azure) clouds='Azure' ;; \
		all) clouds='Aws|Gcp|Azure' ;; \
		*) echo "Error: CLOUD must be aws, gcp, azure or all (got '$(CLOUD)')"; exit 1 ;; \
	esac; \
	if [ -z "$$CI" ]; then \
		$(LOAD_ACC_ENV); \
		unset DOIT_API_TOKEN DOIT_HOST DOIT_CUSTOMER_CONTEXT ONBOARDING_GCP_API_TOKEN; \
		for v in $$(env | grep -oE '^TEST_(AWS|AZURE|GCP)_[A-Za-z0-9_]*'); do unset "$$v"; done; \
		$(LOAD_ONBOARDING_ENV); \
		if [ "$$clouds" = Gcp ] && [ -n "$$ONBOARDING_GCP_API_TOKEN" ]; then \
			export DOIT_API_TOKEN="$$ONBOARDING_GCP_API_TOKEN"; \
		fi; \
	fi; \
	if [ -z "$$DOIT_API_TOKEN" ] || [ -z "$$DOIT_HOST" ]; then \
		echo "Error: DOIT_API_TOKEN and DOIT_HOST of the onboarding tenant must be set; copy the .envrc.onboarding section of .envrc.example to .envrc.onboarding"; \
		exit 1; \
	fi; \
	TF_ACC=1 TEST_ONBOARDING=1 $(GOTESTSUM) \
		--format standard-verbose \
		--rerun-fails=1 \
		--rerun-fails-max-failures=5 \
		--rerun-fails-report=/tmp/testacc-onboarding-reruns.txt \
		--packages='./internal/provider/...' \
		--junitfile test-results-onboarding.xml \
		-- -count=1 -timeout 120m -run "^TestAccOnboarding($$clouds)"

# Validate all examples against the provider schema
validate-examples:
	./scripts/validate_examples.sh

# Apply OpenAPI spec changes from a specific upstream PR: make apply-pr PR=61514
apply-pr:
	@if [ -z "$(PR)" ]; then echo "Error: PR number required (e.g. make apply-pr PR=61514)"; exit 1; fi
	./scripts/apply_pr.sh "$(PR)"

# Fetch full spec from a PR or ref: make sync-spec PR=61514 or make sync-spec REF=dev
sync-spec:
	@if [ -n "$(PR)" ]; then \
		gh api "repos/doiteng/omni/contents/services/external-api/openapi.yaml?ref=pull/$(PR)/head" \
			-H "Accept: application/vnd.github.raw" > OpenAPI/openapi_spec_full.yml && \
		echo "Synced OpenAPI/openapi_spec_full.yml from doiteng/omni PR #$(PR)"; \
	else \
		REF=$${REF:-dev}; \
		gh api "repos/doiteng/omni/contents/services/external-api/openapi.yaml?ref=$$REF" \
			-H "Accept: application/vnd.github.raw" > OpenAPI/openapi_spec_full.yml && \
		echo "Synced OpenAPI/openapi_spec_full.yml from doiteng/omni ref: $$REF"; \
	fi

# Fetch the public v2 spec from an api-specs release: make sync-spec-v2 VERSION=2.4.0.
# VERSION is required: the external-api-v2-latest release carries no assets.
# Requires read access to doiteng/api-specs.
sync-spec-v2:
	@if [ -z "$(VERSION)" ]; then \
		echo "ERROR: set VERSION, e.g. make sync-spec-v2 VERSION=2.4.0 (see: gh release list --repo doiteng/api-specs)"; \
		exit 1; \
	fi
	@TAG=external-api-v2-$(VERSION); \
	gh release download "$$TAG" --repo doiteng/api-specs -p external-api-v2.yaml -O OpenAPI/openapi_spec_v2.yml --clobber && \
	echo "Synced OpenAPI/openapi_spec_v2.yml from doiteng/api-specs release $$TAG"

# Lint an OpenAPI spec with the pinned doiteng/api-ruleset (a vacuum ruleset):
#   make lint-spec SPEC=<path> [RULESET=ruleset-v1.yaml] [ALL=1]
# Prints the doit-terraform-*, doit-path-* and doit-id-* findings; ALL=1 prints
# every finding. Downloads the release into .cache/ (needs gh access to the
# private doiteng/api-ruleset) and runs vacuum through `go run`, at the version
# the ruleset pins. Bump RULESET_VERSION in the release (prepare-release skill).
RULESET_VERSION ?= 0.15.0
RULESET ?= ruleset.yaml
lint-spec:
	@RULESET_VERSION="$(RULESET_VERSION)" RULESET="$(RULESET)" ALL="$(ALL)" ./scripts/lint_spec.sh "$(SPEC)"

# Fail when a skill cites a doit-... rule id that the pinned ruleset does not have.
# Local only: api-ruleset is private, and CI tokens cannot read it.
check-ruleset-refs:
	@RULESET_VERSION="$(RULESET_VERSION)" ./scripts/check_ruleset_refs.sh

.PHONY: fmt lint lint-build lint-tools test testacc testacc-run testacc-affected testacc-onboarding build install generate generate-v2 docs validate-docs validate-examples apply-pr sync-spec sync-spec-v2 lint-spec check-ruleset-refs
