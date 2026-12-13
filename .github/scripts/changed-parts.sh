#!/usr/bin/env bash
# Which parts of the repo changed between two commits, as GitHub step outputs:
#   backend=… admin=… landing=… deploy_tools=…   (true|false)
# Usage: changed-parts.sh <base> <head>   (run inside the repo)
# Unknown base (empty, all zeros, or not in this clone, e.g. a branch's first
# push or a force-push) or a change to the workflows: everything is checked.
set -euo pipefail

base="${1:-}"
head="${2:?usage: changed-parts.sh <base> <head>}"

all() { printf 'backend=true\nadmin=true\nlanding=true\ndeploy_tools=true\n'; exit 0; }

[[ -z "$base" || "$base" =~ ^0+$ ]] && all
git cat-file -e "${base}^{commit}" 2>/dev/null || all

files="$(git diff --name-only "$base" "$head")"
grep -q '^\.github/workflows/' <<<"$files" && all

has() { grep -qE "$1" <<<"$files" && echo true || echo false; }
printf 'backend=%s\nadmin=%s\nlanding=%s\ndeploy_tools=%s\n' \
  "$(has '^backend/')" "$(has '^admin/')" "$(has '^landing/')" "$(has '^(deploy|\.github)/')"
