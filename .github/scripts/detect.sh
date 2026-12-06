#!/usr/bin/env bash
# Print the services to build as a JSON list for the build matrix, e.g. ["ledger-api"].
# A service is any folder under services/ with a Dockerfile, so a new one is picked up
# without editing the workflow, and a deleted one is never built.
# Usage: .github/scripts/detect.sh [base commit]
set -euo pipefail

base=${1:-}
# No usable base means build everything: a manual dispatch (no base), a new branch (its
# "before" is all zeros), or a force-push that dropped the old commit.
git cat-file -e "${base:-none}^{commit}" 2>/dev/null || base=

selected=
for dockerfile in services/*/Dockerfile; do
  dir=$(dirname "$dockerfile")
  if [ -z "$base" ] || ! git diff --quiet "$base" HEAD -- "$dir"; then
    selected="$selected $(basename "$dir")"
  fi
done

# Service names have no spaces, so splitting on them is safe. No services prints [],
# which makes the build job skip.
# shellcheck disable=SC2086
jq -nc '$ARGS.positional' --args $selected
