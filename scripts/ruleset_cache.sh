#!/usr/bin/env bash
# Sourced by lint_spec.sh and check_ruleset_refs.sh. Not meant to be run.
#
# ensure_ruleset <version>
#   Makes sure the doiteng/api-ruleset release v<version> is in
#   .cache/api-ruleset/v<version>/ (ruleset*.yaml, rules/, functions/,
#   standards/ from the release tarball, plus versions.yaml) and sets
#   RULESET_DIR to it. Needs `gh` with read access to doiteng/api-ruleset,
#   which is private: this is why nothing that uses it runs in CI.
#
#   versions.yaml (the vacuum version the ruleset was tested with) is not in the
#   tarball, so it is fetched from the repository at the release tag.

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RULESET_REPO="doiteng/api-ruleset"

ensure_ruleset() {
    local version="$1"
    if [ -z "$version" ]; then
        echo "Error: RULESET_VERSION is empty" >&2
        return 1
    fi
    if ! command -v gh >/dev/null 2>&1; then
        echo "Error: gh is required (read access to $RULESET_REPO)" >&2
        return 1
    fi

    RULESET_DIR="$REPO_ROOT/.cache/api-ruleset/v$version"
    ruleset_cached && return 0

    # Initialize under a lock, and recheck under it: two first runs at once
    # (make -j lint-spec check-ruleset-refs) must not both download, because the
    # second one would replace the directory the first is already reading. mkdir
    # is the portable lock (macOS has no flock). The work runs in a subshell so
    # that its traps do not replace the caller's.
    mkdir -p "$REPO_ROOT/.cache/api-ruleset"
    (
        lock="$REPO_ROOT/.cache/api-ruleset/.lock-v$version"
        waited=0
        until mkdir "$lock" 2>/dev/null; do
            if [ "$waited" -ge 600 ]; then
                echo "Error: waited 10 minutes for $lock; remove it if no other run is active" >&2
                exit 1
            fi
            sleep 1
            waited=$((waited + 1))
        done
        tmp=""
        trap 'rmdir "$lock"; [ -z "$tmp" ] || rm -rf "$tmp"' EXIT

        ruleset_cached && exit 0

        # Fill a temporary directory and move it into place, so an interrupted
        # download never leaves a half-filled cache that looks complete.
        tmp="$(mktemp -d "$REPO_ROOT/.cache/api-ruleset/.tmp.XXXXXX")"
        echo "Downloading $RULESET_REPO v$version ..." >&2
        gh release download "v$version" -R "$RULESET_REPO" -p ruleset.tar.gz -D "$tmp"
        tar xz -C "$tmp" -f "$tmp/ruleset.tar.gz"
        rm -f "$tmp/ruleset.tar.gz"
        gh api "repos/$RULESET_REPO/contents/versions.yaml?ref=v$version" \
            -H "Accept: application/vnd.github.raw" >"$tmp/versions.yaml"

        rm -rf "$RULESET_DIR"
        mv "$tmp" "$RULESET_DIR"
        tmp=""
    )
}

ruleset_cached() {
    [ -f "$RULESET_DIR/ruleset.yaml" ] && [ -f "$RULESET_DIR/versions.yaml" ]
}
