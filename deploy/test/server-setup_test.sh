#!/usr/bin/env bash
# shellcheck disable=SC2016,SC2034 # checks are single-quoted strings run by eval
# Tests for deploy/server-setup.sh (dry runs only). Run: bash deploy/test/server-setup_test.sh
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SCRIPT="$HERE/../server-setup.sh"
export MSYS=winsymlinks:nativestrict # real symlinks under Git Bash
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

# ---------------------------------------------------------------- real runs, with fakes
fakes="$(mktemp -d)"
cat > "$fakes/docker" <<'F'
#!/usr/bin/env bash
# `docker ps …` lists $FAKE_DOCKER_PS (a running vesmo-api container's id).
[[ "${1:-}" == ps && -n "${FAKE_DOCKER_PS:-}" ]] && echo "$FAKE_DOCKER_PS"
exit 0
F
cat > "$fakes/ss" <<'F'
#!/usr/bin/env bash
# Whatever listens on the asked-for port: $FAKE_SS_OUT, or nothing.
[[ -n "${FAKE_SS_OUT:-}" ]] && echo "$FAKE_SS_OUT"
exit 0
F
cat > "$fakes/nginx" <<'F'
#!/usr/bin/env bash
[[ "${1:-}" == -t ]] && exit "${FAKE_NGINX_T_EXIT:-0}"
exit 0
F
cat > "$fakes/systemctl" <<'F'
#!/usr/bin/env bash
echo "systemctl $*" >> "$FAKE_LOG"
case "$1" in is-active) exit 0 ;; *) exit 0 ;; esac
F
cat > "$fakes/ssh-keygen" <<'F'
#!/usr/bin/env bash
while [[ $# -gt 0 ]]; do [[ "$1" == -f ]] && f="$2"; shift; done
echo "PRIVATE-KEY-MATERIAL" > "$f"; echo "ssh-ed25519 AAAAFAKE vesmo-github-deploy" > "$f.pub"
F
cat > "$fakes/flock" <<'F'
#!/usr/bin/env bash
exit 0
F
chmod +x "$fakes"/*

real_run() { # sets $code and $out
  ROOT="$(mktemp -d)" NGX="$(mktemp -d)" SSHD="$(mktemp -d)" FAKE_LOG="$(mktemp)"
  mkdir -p "$NGX/sites-available" "$NGX/sites-enabled"
  out="$(PATH="$fakes:$PATH" EUID_OVERRIDE=0 FAKE_LOG="$FAKE_LOG" VESMO_ROOT="$ROOT" NGINX_DIR="$NGX" SSH_DIR="$SSHD" bash "$SCRIPT" 2>&1)"; code=$?
}

real_run
check fullRunInstallsEverything '[[ $code -eq 0 ]]'
check fullRunInstallsEverything '[[ -x "$ROOT/vesmo-deploy" && -f "$ROOT/backend/compose.yml" ]]'
check fullRunInstallsEverything 'grep -q "^DATABASE_URL=PASTE_YOUR_NEON_DIRECT_URL_HERE" "$ROOT/backend/.env"'
check fullRunInstallsEverything '[[ -L "$NGX/sites-enabled/vesmo-api.conf" && -f "$NGX/sites-available/vesmo-landing.conf" ]]'
check fullRunInstallsEverything "grep -qF 'restrict,command=\"$ROOT/vesmo-deploy\" ssh-ed25519 AAAAFAKE vesmo-github-deploy' \"\$SSHD/authorized_keys\""
check fullRunInstallsEverything "grep -q 'PRIVATE-KEY-MATERIAL' <<<\"\$out\""
check fullRunInstallsEverything 'grep -q "systemctl reload nginx" "$FAKE_LOG"'

FAKE_NGINX_T_EXIT=1 real_run
check brokenNginxConfigDisablesOurSites '[[ $code -ne 0 ]]'
check brokenNginxConfigDisablesOurSites '[[ -z "$(find "$NGX/sites-enabled" -name "vesmo-*")" ]]'
check brokenNginxConfigDisablesOurSites '! grep -q "systemctl reload nginx" "$FAKE_LOG"'
check brokenNginxConfigDisablesOurSites "grep -qi 'nginx -t failed' <<<\"\$out\""
unset FAKE_NGINX_T_EXIT

# Another program on Vesmo's port (Stalwart's admin page had 8080): stop
# before installing anything, and say who holds the port.
FAKE_SS_OUT='LISTEN 0 4096 127.0.0.1:8420 0.0.0.0:* users:(("docker-proxy",pid=7,fd=8))' real_run
check portTakenByAnotherProgramStops '[[ $code -ne 0 ]]'
check portTakenByAnotherProgramStops "grep -q 'port 8420 is already used' <<<\"\$out\""
check portTakenByAnotherProgramStops "grep -qF 'docker-proxy' <<<\"\$out\""
check portTakenByAnotherProgramStops '[[ ! -e "$ROOT/vesmo-deploy" && -z "$(find "$NGX/sites-enabled" -mindepth 1)" ]]'

# Re-running setup while Vesmo itself is running on its port is fine.
FAKE_SS_OUT='LISTEN 0 4096 127.0.0.1:8420 0.0.0.0:* users:(("vesmo",pid=9,fd=3))' FAKE_DOCKER_PS=0123abcd real_run
check portHeldByVesmoIsFine '[[ $code -eq 0 ]]'

check dryRunMentionsThePort "grep -q 'would: check port 8420 is free' <<<\"\$(VESMO_ROOT=\"\$(mktemp -d)\" NGINX_DIR=\"\$(mktemp -d)\" SSH_DIR=\"\$(mktemp -d)\" bash \"\$SCRIPT\" --dry-run 2>&1)\""

echo "$passed passed, $failed failed"
[[ $failed -eq 0 ]]
