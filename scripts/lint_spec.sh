#!/usr/bin/env bash
# Lint an OpenAPI spec with the pinned doiteng/api-ruleset (a vacuum ruleset).
#
# Usage:
#   ./scripts/lint_spec.sh <spec>
#   make lint-spec SPEC=<spec> [RULESET=ruleset-v1.yaml] [ALL=1]
#
# The ruleset release is RULESET_VERSION (GNUmakefile), cached in
# .cache/api-ruleset/. vacuum runs through `go run ...@v<version>` at the version
# the ruleset pins in versions.yaml, so no global install is needed. The first run
# compiles vacuum (about a minute); later runs use the Go build cache.
#
# Only the doit-terraform-*, doit-path-* and doit-id-* findings are printed,
# because they are the ones that decide whether the provider can use a contract.
# ALL=1 prints every finding. RULESET=ruleset-v1.yaml selects the ruleset for
# legacy v1 specs, which has no Terraform rules: the filtered output is empty.
#
# Exit status: 0 when the lint ran, whatever it found (vacuum itself exits 1
# when a spec has errors); non-zero when it could not run.

set -euo pipefail

# shellcheck source=scripts/ruleset_cache.sh
source "$(dirname "${BASH_SOURCE[0]}")/ruleset_cache.sh"

SPEC="${1:-}"
RULESET_VERSION="${RULESET_VERSION:-}"
RULESET="${RULESET:-ruleset.yaml}"
ALL="${ALL:-}"

if [ -z "$SPEC" ]; then
    echo "Error: spec required (e.g. make lint-spec SPEC=datahub-v2.yaml)" >&2
    exit 1
fi
if [ ! -f "$SPEC" ]; then
    echo "Error: spec not found: $SPEC" >&2
    exit 1
fi
for tool in jq go; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        echo "Error: $tool is required" >&2
        exit 1
    fi
done

ensure_ruleset "$RULESET_VERSION"

if [ ! -f "$RULESET_DIR/$RULESET" ]; then
    echo "Error: $RULESET is not in api-ruleset v$RULESET_VERSION ($(ls "$RULESET_DIR"/ruleset*.yaml | xargs -n1 basename | tr '\n' ' '))" >&2
    exit 1
fi

VACUUM_VERSION="$(sed -n 's/^vacuum:[[:space:]]*//p' "$RULESET_DIR/versions.yaml" | head -n1)"
if [ -z "$VACUUM_VERSION" ]; then
    echo "Error: no vacuum version in $RULESET_DIR/versions.yaml" >&2
    exit 1
fi

OUT="$(mktemp "${TMPDIR:-/tmp}/lint-spec.XXXXXX")"
trap 'rm -f "$OUT"' EXIT

# Absolute paths: the ruleset's relative `extends:` resolve against the ruleset
# file, and -f takes the functions directory.
SPEC_ABS="$(cd "$(dirname "$SPEC")" && pwd)/$(basename "$SPEC")"
go run "github.com/daveshanley/vacuum@v$VACUUM_VERSION" lint \
    -r "$RULESET_DIR/$RULESET" -f "$RULESET_DIR/functions" \
    "$SPEC_ABS" --format json --output "$OUT" -q >/dev/null 2>&1 || true

if [ ! -s "$OUT" ] || ! jq -e 'type == "array"' "$OUT" >/dev/null 2>&1; then
    echo "Error: vacuum $VACUUM_VERSION produced no results for $SPEC; run it without -q to see why:" >&2
    echo "  go run github.com/daveshanley/vacuum@v$VACUUM_VERSION lint -r $RULESET_DIR/$RULESET -f $RULESET_DIR/functions $SPEC" >&2
    exit 1
fi

echo "api-ruleset v$RULESET_VERSION ($RULESET), vacuum $VACUUM_VERSION: $SPEC"

if [ -n "$ALL" ]; then
    jq -r '.[] | "\(.range.start.line)\t\(.code)\t\(.message)"' "$OUT"
    exit 0
fi

FILTER='^doit-(terraform|path|id)-'
SHOWN="$(jq -r --arg f "$FILTER" '[.[] | select(.code | test($f))] | length' "$OUT")"
TOTAL="$(jq 'length' "$OUT")"
if [ "$SHOWN" -eq 0 ]; then
    echo "No doit-terraform-, doit-path- or doit-id- findings."
else
    jq -r --arg f "$FILTER" '.[] | select(.code | test($f)) | "\(.range.start.line)\t\(.code)\t\(.message)"' "$OUT"
fi
echo "($((TOTAL - SHOWN)) other findings hidden; ALL=1 shows everything)"
