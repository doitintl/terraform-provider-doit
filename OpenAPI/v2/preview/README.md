# Integration connection preview

[Resource documentation and examples](integration_connection.md) · [Contract](https://github.com/doiteng/api-specs/pull/259)

All seven operations are internal alpha. Neither bundle in `external-api-v2-2.11.1` contains them. A normal build omits the resource, and the public spec pin and registry documentation stay unchanged.

## Run locally

Use the Go version in `go.mod`, Terraform 1.11 or later, `rsync`, `patch` and the API repository's `vacuum` bundler. The pilot used Terraform 1.14.6 and vacuum 0.43.2. Point the script at a clean local API checkout of [c569e8e](https://github.com/doiteng/api-specs/commit/c569e8e052cbade8b54ee14dec1f52fa6fa86d4f).

```sh
scripts/preview-integrations.sh /path/to/api-specs
```

The script creates an ignored copy under `.cache/`, bundles the checkout, applies [the registration changes](registration.patch) there and runs `make generate-v2 V2_SPEC=full.yaml`. It runs the focused tests and checks the generated page against this directory. Only the disposable copy contains generated alpha models. Keep that copy and the full bundle out of commits.

The acceptance test builds one binary, installs it through a local mirror and runs Terraform against a loopback server. It adds Datadog and a previously unavailable synthetic provider alongside Cartesia, reruns `init -lockfile=readonly` and compares the binary and lockfile hashes. It also checks the decompressed plan, JSON plan, state, diagnostics and trace logs for disposable credentials. No DoiT or vendor accounts are needed.

For the full provider checks, run these commands in the printed preview directory.

```sh
GOFLAGS=-tags=integrationpreview make test
GOFLAGS=-tags=integrationpreview make lint
GOFLAGS=-tags=integrationpreview make validate-examples
GOFLAGS=-tags=integrationpreview make validate-docs
```

## Plan freshness

The private write plan contains the requirements version and names of optional settings to clear. Terraform re-plans during apply. It compares known planned attributes, and the framework's v1.19 create request has no private data. The computed `requirements_version` therefore mirrors the public revision for the create header and prevents a saved plan from silently accepting a different revision. Updates also check the private version. Reads and no-op plans leave the value alone.

## Before release

Wait for the API routes in a public v2 release and verify live requirements, tenant scoping, credential checks, rotation failure, import and offboarding against both backends. Apply the registration changes to the provider, remove the `integrationpreview` build constraints, move the examples and template to their usual directories and regenerate with `make sync-spec-v2 VERSION=<release>`, `make generate-v2` and `make docs`. Retire the preview script and staging files. The flat pilot does not establish support for every legacy provider.
