#!/usr/bin/env bash
# shellcheck disable=SC2016,SC2034 # checks are single-quoted strings run by eval
# Tests for deploy/vesmo-deploy against fake docker/curl/flock.
# Run: bash deploy/test/vesmo-deploy_test.sh
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SCRIPT="$HERE/../vesmo-deploy"
FAKES="$HERE/fakes"
export MSYS=winsymlinks:nativestrict # real symlinks under Git Bash
passed=0 failed=0 skipped=0

ok() { passed=$((passed + 1)); }
bad() { failed=$((failed + 1)); echo "FAIL $T: $*"; }
check() { if eval "$1"; then ok; else bad "$1"; fi; }

sha() { printf '%040x' "$1"; }
A="$(sha 1)" B="$(sha 2)"

# A fresh server folder, ready .env, empty fake state.
setup() {
  T="$1"
  ROOT="$(mktemp -d)"; FAKE_DIR="$(mktemp -d)"; FAKE_LOG="$FAKE_DIR/log"
  mkdir -p "$ROOT"/{admin,landing}/releases "$ROOT/backend"
  echo "name: vesmo" > "$ROOT/backend/compose.yml"
  printf 'DATABASE_URL=postgres://u:p@neon/db\nJWT_SECRET=x\nSETTINGS_ENCRYPTION_KEY=y\n' > "$ROOT/backend/.env"
  : > "$FAKE_LOG"
  export FAKE_DIR FAKE_LOG
  unset FAKE_MIGRATE_EXIT FAKE_UNHEALTHY_TAG FAKE_FOREIGN_TAG FAKE_COMPOSE_FAIL_TAG SSH_ORIGINAL_COMMAND
}

# Runs vesmo-deploy; sets $code, $out (stdout) and $err (stderr).
run() {
  local o e; o="$(mktemp)"; e="$(mktemp)"
  PATH="${RUN_PATH:-$FAKES:$PATH}" VESMO_ROOT="$ROOT" VESMO_HEALTH_DELAY=0 VESMO_HEALTH_TRIES=3 \
    bash "$SCRIPT" "$@" >"$o" 2>"$e"
  code=$?; out="$(cat "$o")"; err="$(cat "$e")"; rm -f "$o" "$e"
}

image() { printf 'vesmo-api:%s\nlayers…\n' "$1" | gzip; }
site() { # site <dir-with-files> → tar.gz on stdout
  tar -C "$1" -czf - .
}
site_dir() { local d; d="$(mktemp -d)"; echo "<h1>$1</h1>" > "$d/index.html"; echo "$d"; }
tag() { sed -n 's/^VESMO_TAG=//p' "$ROOT/backend/.tag" 2>/dev/null; }
last_compose() { tail -n 1 "$FAKE_DIR/compose_tags" 2>/dev/null; }

# ---------------------------------------------------------------- commands

setup rejectsUnknownCommands
run deploy x; check '[[ $code -eq 2 ]]'
run; check '[[ $code -eq 2 ]]'

setup rejectsInjectedCommands
for c in "backend $A; rm -rf /" "backend $A extra" "web api $A" "backend ABC" "backend ${A:1}" "backend $(sha 2748 | tr a-f A-F)"; do
  SSH_ORIGINAL_COMMAND="$c" run
  check "[[ \$code -eq 2 ]] # $c"
done
check '[[ ! -s $FAKE_LOG ]]'

setup readsSshOriginalCommand
SSH_ORIGINAL_COMMAND="has admin $A" run
check '[[ $code -eq 1 ]]'
mkdir -p "$ROOT/admin/releases/$A"
SSH_ORIGINAL_COMMAND="has admin $A" run
check '[[ $code -eq 0 ]]'

# ---------------------------------------------------------------- backend

setup backendNeedsEnv
rm "$ROOT/backend/.env"
run backend "$A" < <(image "$A"); check '[[ $code -eq 3 ]]'
echo 'DATABASE_URL=PASTE_YOUR_NEON_DIRECT_URL_HERE' > "$ROOT/backend/.env"
run backend "$A" < <(image "$A"); check '[[ $code -eq 3 ]]'
check '! grep -q "^load" "$FAKE_LOG"'

setup backendDeploys
run backend "$A" < <(image "$A")
check '[[ $code -eq 0 ]]'
check '[[ "$(tag)" == "$A" ]]'
check '[[ "$(grep -oE "^(load|run|compose)" "$FAKE_LOG" | tr "\n" " ")" == "load run compose " ]]'
check 'grep -q "^run .*vesmo-api:$A migrate" "$FAKE_LOG"'

setup backendSkipsLoadWhenKept
run backend "$A" < <(image "$A"); : > "$FAKE_LOG"
run backend "$A" < <(image "$A")
check '[[ $code -eq 0 ]]'
check '! grep -q "^load" "$FAKE_LOG"'

setup migrationFailureKeepsOldVersion
run backend "$A" < <(image "$A"); : > "$FAKE_DIR/compose_tags"
FAKE_MIGRATE_EXIT=1 run backend "$B" < <(image "$B")
check '[[ $code -eq 7 ]]'
check '[[ ! -s $FAKE_DIR/compose_tags ]]'
check '[[ "$(tag)" == "$A" ]]'

setup unhealthyRollsBack
run backend "$A" < <(image "$A")
FAKE_UNHEALTHY_TAG="$B" run backend "$B" < <(image "$B")
check '[[ $code -eq 5 ]]'
check '[[ "$(tag)" == "$A" ]]'
check '[[ "$(last_compose)" == "$A" ]]'

setup composeFailureRollsBack
run backend "$A" < <(image "$A")
FAKE_COMPOSE_FAIL_TAG="$B" run backend "$B" < <(image "$B")
check '[[ $code -eq 5 ]]'
check '[[ "$(tag)" == "$A" ]]'
check '[[ "$(last_compose)" == "$A" ]]'

setup firstDeployUnhealthySaysNoPrevious
FAKE_UNHEALTHY_TAG="$A" run backend "$A" < <(image "$A")
check '[[ $code -eq 5 ]]'
check '[[ "$err" == *"no previous version"* ]]'

# Another program on the port (Stalwart's admin redirect, say) answers without
# an error, but it is not Vesmo: the deploy must not call that healthy.
setup anotherServiceOnThePortIsNotHealthy
FAKE_FOREIGN_TAG="$A" run backend "$A" < <(image "$A")
check '[[ $code -eq 5 ]]'
check '[[ "$err" == *"no previous version"* ]]'

setup anotherServiceOnThePortRollsBack
run backend "$A" < <(image "$A")
FAKE_FOREIGN_TAG="$B" run backend "$B" < <(image "$B")
check '[[ $code -eq 5 ]]'
check '[[ "$(tag)" == "$A" ]]'

setup truncatedImageChangesNothing
run backend "$A" < <(image "$A"); : > "$FAKE_DIR/compose_tags"
full="$(mktemp)"; image "$B" > "$full"
run backend "$B" < <(head -c 12 "$full")
check '[[ $code -ne 0 ]]'
check '[[ "$(tag)" == "$A" ]]'
check '[[ ! -s $FAKE_DIR/compose_tags ]]'
run backend "$B" < <(printf 'FAIL_LOAD\n' | gzip)
check '[[ $code -ne 0 && "$(tag)" == "$A" ]]'

setup backendKeepsFive
for i in 1 2 3 4 5 6 7; do run backend "$(sha "$i")" < <(image "$(sha "$i")"); done
check '[[ $(wc -l < "$FAKE_DIR/images") -eq 5 ]]'
check 'grep -qx "vesmo-api:$(sha 7)" "$FAKE_DIR/images"'
check '! grep -qx "vesmo-api:$(sha 1)" "$FAKE_DIR/images"'

# ---------------------------------------------------------------- web

setup webDeploysAtomically
run web admin "$A" < <(site "$(site_dir A)")
check '[[ $code -eq 0 ]]'
check '[[ "$(readlink "$ROOT/admin/current")" == "releases/$A" ]]'
check '[[ -f "$ROOT/admin/current/index.html" ]]'

setup webNeedsIndexHtml
run web landing "$A" < <(site "$(site_dir A)")
d="$(mktemp -d)"; echo x > "$d/other.html"
run web landing "$B" < <(site "$d")
check '[[ $code -eq 6 ]]'
check '[[ ! -e "$ROOT/landing/releases/$B" ]]'
check '[[ "$(readlink "$ROOT/landing/current")" == "releases/$A" ]]'

setup truncatedWebUploadChangesNothing
run web admin "$A" < <(site "$(site_dir A)")
full="$(mktemp)"; d="$(site_dir B)"; head -c 4000 /dev/urandom > "$d/big.bin"; site "$d" > "$full"
run web admin "$B" < <(head -c "$(( $(wc -c < "$full") / 2 ))" "$full")
check '[[ $code -ne 0 ]]'
check '[[ -z "$(ls -A "$ROOT/admin/releases" | grep incoming)" ]]'
check '[[ ! -e "$ROOT/admin/releases/$B" ]]'
check '[[ "$(readlink "$ROOT/admin/current")" == "releases/$A" ]]'

setup webKeepsFive
for i in 1 2 3 4 5 6 7; do run web admin "$(sha "$i")" < <(site "$(site_dir "$i")"); done
check '[[ $(ls "$ROOT/admin/releases" | wc -l) -eq 5 ]]'
check '[[ "$(readlink "$ROOT/admin/current")" == "releases/$(sha 7)" ]]'
check '[[ ! -e "$ROOT/admin/releases/$(sha 1)" ]]'

# ---------------------------------------------------------------- rollback / has

setup rollbackSwitches
run web admin "$A" < <(site "$(site_dir A)")
run web admin "$B" < <(site "$(site_dir B)")
run rollback admin "$A"; check '[[ $code -eq 0 ]]'
check '[[ "$(readlink "$ROOT/admin/current")" == "releases/$A" ]]'
run backend "$A" < <(image "$A"); run backend "$B" < <(image "$B")
run rollback backend "$A"; check '[[ $code -eq 0 && "$(tag)" == "$A" ]]'
run rollback backend "$(sha 9)"; check '[[ $code -eq 4 ]]'
run rollback landing "$(sha 9)"; check '[[ $code -eq 4 ]]'

setup hasReportsKept
run backend "$A" < <(image "$A")
run has backend "$A"; check '[[ $code -eq 0 ]]'
run has backend "$B"; check '[[ $code -eq 1 ]]'

# ---------------------------------------------------------------- locking

setup waitsForTheLock
if [[ -x /usr/bin/flock ]]; then
  nolock="$(mktemp -d)"; cp "$FAKES/docker" "$FAKES/curl" "$nolock/"
  ( /usr/bin/flock "$ROOT/.deploy.lock" sleep 2 ) &
  sleep 0.3
  start=$SECONDS
  RUN_PATH="$nolock:$PATH" VESMO_LOCK_WAIT=5 run web admin "$A" < <(site "$(site_dir A)")
  wait
  check '[[ $code -eq 0 && $((SECONDS - start)) -ge 1 ]]'
else
  echo "SKIP waitsForTheLock (no /usr/bin/flock here)"; skipped=$((skipped + 1))
fi

echo "$passed passed, $failed failed, $skipped skipped"
[[ $failed -eq 0 ]]
