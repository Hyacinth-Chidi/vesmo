#!/usr/bin/env bash
# Tests for .github/scripts/changed-parts.sh. Run: bash .github/scripts/test/changed-parts_test.sh
set -euo pipefail

SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/changed-parts.sh"
passed=0 failed=0

assert_eq() { # name expected actual
  if [[ "$2" == "$3" ]]; then passed=$((passed + 1)); else
    failed=$((failed + 1)); printf 'FAIL %s\n--- expected\n%s\n--- actual\n%s\n' "$1" "$2" "$3"
  fi
}

# A throwaway repo whose first commit touches every part; prints its path.
new_repo() {
  local d; d="$(mktemp -d)"
  git -C "$d" init -q
  git -C "$d" config user.email t@t; git -C "$d" config user.name t
  mkdir -p "$d"/{backend,admin,landing,deploy,docs,brand,.github/workflows}
  for f in backend/a admin/a landing/a deploy/vesmo-deploy docs/a.md brand/b.svg .github/workflows/ci-cd.yml; do echo 1 > "$d/$f"; done
  git -C "$d" add -A; git -C "$d" commit -qm first
  echo "$d"
}

# Changes the given files in a second commit; prints "<base> <head>".
second_commit() {
  local d=$1; shift
  local base; base="$(git -C "$d" rev-parse HEAD)"
  for f in "$@"; do echo 2 >> "$d/$f"; done
  git -C "$d" add -A; git -C "$d" commit -qm second
  echo "$base $(git -C "$d" rev-parse HEAD)"
}

run() { (cd "$1" && bash "$SCRIPT" "$2" "$3"); }

flags() { printf 'backend=%s\nadmin=%s\nlanding=%s\ndeploy_tools=%s' "$@"; }

d="$(new_repo)"; read -r b h <<<"$(second_commit "$d" admin/a)"
assert_eq onlyAdminChanged "$(flags false true false false)" "$(run "$d" "$b" "$h")"

d="$(new_repo)"; read -r b h <<<"$(second_commit "$d" docs/a.md brand/b.svg)"
assert_eq docsOnlyChecksNothing "$(flags false false false false)" "$(run "$d" "$b" "$h")"

d="$(new_repo)"; read -r b h <<<"$(second_commit "$d" .github/workflows/ci-cd.yml)"
assert_eq workflowChangeChecksEverything "$(flags true true true true)" "$(run "$d" "$b" "$h")"

d="$(new_repo)"; read -r b h <<<"$(second_commit "$d" deploy/vesmo-deploy)"
assert_eq deployScriptsOnlyRunDeployTools "$(flags false false false true)" "$(run "$d" "$b" "$h")"

d="$(new_repo)"; read -r _ h <<<"$(second_commit "$d" docs/a.md)"
assert_eq unknownBaseChecksEverything "$(flags true true true true)" "$(run "$d" 0000000000000000000000000000000000000000 "$h")"
assert_eq unknownBaseChecksEverything/bogus "$(flags true true true true)" "$(run "$d" deadbeef "$h")"
assert_eq unknownBaseChecksEverything/empty "$(flags true true true true)" "$(run "$d" "" "$h")"

echo "$passed passed, $failed failed"
[[ $failed -eq 0 ]]
