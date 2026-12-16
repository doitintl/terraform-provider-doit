#!/usr/bin/env bash
# Fail when a doit-... rule id cited in .agents/skills/ is not a rule of the
# pinned doiteng/api-ruleset release (RULESET_VERSION in GNUmakefile).
#
# Usage:
#   ./scripts/check_ruleset_refs.sh
#   make check-ruleset-refs
#
# A token that ends in `-` or `-*` (`doit-terraform-`, `doit-terraform-*`) is a
# prefix and passes when at least one rule starts with it. Any other token must
# be a rule id. Local only: api-ruleset is private and CI tokens cannot read it.

set -euo pipefail

# shellcheck source=scripts/ruleset_cache.sh
source "$(dirname "${BASH_SOURCE[0]}")/ruleset_cache.sh"

RULESET_VERSION="${RULESET_VERSION:-}"
ensure_ruleset "$RULESET_VERSION"

RULES="$(grep -hoE '^  doit-[a-z0-9-]+:' "$RULESET_DIR"/rules/*.yaml | tr -d ' :' | sort -u)"
if [ -z "$RULES" ]; then
    echo "Error: no doit-* rules found in $RULESET_DIR/rules" >&2
    exit 1
fi

status=0
# file:line:token, for every doit-... token not glued to a longer word
# (terraform-provider-doit-x, doit_x).
while IFS=: read -r file line token; do
    [ -z "$token" ] && continue
    case "$token" in
    *-\* | *-)
        prefix="${token%\*}"
        if ! printf '%s\n' "$RULES" | grep -q "^$prefix"; then
            echo "$file:$line: no rule starts with $token" >&2
            status=1
        fi
        ;;
    *)
        if ! printf '%s\n' "$RULES" | grep -qx "$token"; then
            echo "$file:$line: $token is not a rule of api-ruleset v$RULESET_VERSION" >&2
            status=1
        fi
        ;;
    esac
done < <(grep -rnoE '(^|[^A-Za-z0-9_-])doit-[a-z0-9]+(-[a-z0-9]+)*(-\*|-)?' "$REPO_ROOT/.agents/skills" --include='*.md' |
    sed -E 's/^([^:]+):([0-9]+):[^d]*(doit-.*)$/\1:\2:\3/' | sed "s|^$REPO_ROOT/||")

if [ "$status" -eq 0 ]; then
    echo "All doit-* rule ids in .agents/skills exist in api-ruleset v$RULESET_VERSION."
else
    echo "Update the skills for the renamed or removed rules (see the api-ruleset release notes)." >&2
fi
exit "$status"
