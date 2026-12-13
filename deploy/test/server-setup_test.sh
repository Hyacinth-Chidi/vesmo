#!/usr/bin/env bash
# shellcheck disable=SC2016,SC2034 # checks are single-quoted strings run by eval
# Tests for deploy/server-setup.sh (dry runs only). Run: bash deploy/test/server-setup_test.sh
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SCRIPT="$HERE/../server-setup.sh"
passed=0 failed=0
check() { if eval "$2"; then passed=$((passed + 1)); else failed=$((failed + 1)); echo "FAIL $1: $2"; fi; }

ROOT="$(mktemp -d)" NGX="$(mktemp -d)" SSHD="$(mktemp -d)"
out="$(VESMO_ROOT="$ROOT" NGINX_DIR="$NGX" SSH_DIR="$SSHD" bash "$SCRIPT" --dry-run 2>&1)"; code=$?

check dryRunSucceeds '[[ $code -eq 0 ]]'
for want in 'would: mkdir' 'would: install' 'vesmo-deploy' 'would: create' '.env' \
  'would: install nginx site vesmo-api.conf' 'would: install nginx site vesmo-admin.conf' \
  'would: install nginx site vesmo-landing.conf' 'would: nginx -t' 'would: add GitHub deploy key' \
  'would: check certbot renewal timer'; do
  check dryRunListsEveryAction "grep -qF -- '$want' <<<\"\$out\""
done

check dryRunChangesNothing '[[ -z "$(find "$ROOT" "$NGX" "$SSHD" -mindepth 1)" ]]'

check neverCreatesUsers "! grep -qE '\\b(useradd|adduser|usermod)\\b' '$SCRIPT'"

out="$(EUID_OVERRIDE=1000 VESMO_ROOT="$ROOT" NGINX_DIR="$NGX" SSH_DIR="$SSHD" bash "$SCRIPT" 2>&1)"; code=$?
check refusesWithoutRoot '[[ $code -eq 1 ]]'
check refusesWithoutRoot "grep -q 'run as root' <<<\"\$out\""
check refusesWithoutRoot '[[ -z "$(find "$ROOT" "$NGX" "$SSHD" -mindepth 1)" ]]'

echo "$passed passed, $failed failed"
[[ $failed -eq 0 ]]
