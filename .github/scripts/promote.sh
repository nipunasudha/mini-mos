#!/usr/bin/env bash
# Point each service's values file at a new image tag, one commit per service, and push
# to main. Argo CD sees the commit and rolls the new image out.
# Usage: .github/scripts/promote.sh <git sha> <service>...
# Run by the promote job in services.yml, after git's user is set to the bot.
set -euo pipefail

sha=$1
shift

for svc in "$@"; do
  file=deploy/services/$svc/values.yaml
  yq -i ".image.tag = \"$sha\"" "$file" # fails loudly if the service has no values file
  if git diff --quiet -- "$file"; then
    echo "$svc already at $sha"
    continue
  fi
  git add "$file"
  git commit -m "chore(deploy): $svc → ${sha:0:7}"
done

# Nothing committed (e.g. a re-run): nothing to push.
[ "$(git rev-list --count origin/main..HEAD)" -gt 0 ] || exit 0

# pull --rebase first, so a push that landed since checkout is not a conflict;
# if another promote still wins the race, try once more.
push() { git pull --rebase origin main && git push origin HEAD:main; }
push || push
