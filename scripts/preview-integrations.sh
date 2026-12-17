#!/usr/bin/env bash
# Generate and exercise the internal alpha without overwriting release artifacts.
set -euo pipefail
spec=${1:?usage: scripts/preview-integrations.sh /path/to/api-specs}
spec=$(cd "$spec" && pwd)
cd "$(dirname "$0")/.."
mkdir -p .cache
out=$(mktemp -d "$PWD/.cache/integrations.XXXXXX")
echo "Preview directory: $out"
git ls-files -z --cached --others --exclude-standard | rsync -a --from0 --files-from=- ./ "$out/"
cd "$out"
(cd "$spec" && scripts/bundle external/v2/external-api.openapi.yaml) > full.yaml
# Stage the same registration changes that can land with a public spec.
patch -f -l -p1 < OpenAPI/v2/preview/registration.patch
gofmt -w internal/provider/provider_registry.go internal/provider/resource_lifecycle_contract_internal_test.go
cp -R OpenAPI/v2/preview/examples/. examples/
cp -R OpenAPI/v2/preview/templates/. templates/
make generate-v2 V2_SPEC=full.yaml

# The ordinary acceptance target sources live credentials and runs a sweeper.
# Clear the environment used by that hook. All traffic stays on loopback.
export GOFLAGS="${GOFLAGS:-} -tags=integrationpreview"
make testacc-run TEST='^(TestAccIntegrationConnection|TestIntegrationConnection|TestResourceLifecycle)' LOAD_ACC_ENV='unset TEST_USER DOIT_HOST DOIT_API_TOKEN DOIT_CUSTOMER_CONTEXT'
make docs
diff -u OpenAPI/v2/preview/integration_connection.md docs/resources/integration_connection.md
echo "Preview ready in $out"
