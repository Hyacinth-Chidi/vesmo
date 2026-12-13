#!/usr/bin/env bash
# shellcheck disable=SC2016,SC2034 # checks are single-quoted strings run by eval
# Checks on deploy/compose.yml and deploy/nginx/*.conf. Run: bash deploy/test/config_test.sh
set -uo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
D="$REPO/deploy"
passed=0 failed=0
check() { if eval "$2"; then passed=$((passed + 1)); else failed=$((failed + 1)); echo "FAIL $1: $2"; fi; }
has() { grep -qF -- "$2" "$1" 2>/dev/null; }

C="$D/compose.yml"
for want in 'network_mode: host' 'mem_limit: 256m' 'read_only: true' 'env_file: .env' 'max-size: 10m' \
  'restart: unless-stopped' 'image: vesmo-api:${VESMO_TAG:?'; do
  check composeIsLockedDown "has '$C' '$want'"
done
check composeIsLockedDown "! grep -q 'ports:' '$C'"

check sitesPointAtCurrent "has '$D/nginx/vesmo-admin.conf' 'root /var/www/vesmo/admin/current;'"
check sitesPointAtCurrent "has '$D/nginx/vesmo-landing.conf' 'root /var/www/vesmo/landing/current;'"
check sitesPointAtCurrent "! grep -rq '/srv/vesmo' '$D/nginx' '$REPO/admin/README.md'"

A="$D/nginx/vesmo-api.conf"
check apiSiteProxiesAndHidesAdmin "has '$A' 'server_name api.vesmo.techfamz.com;'"
check apiSiteProxiesAndHidesAdmin "has '$A' 'proxy_pass http://127.0.0.1:8080;'"
check apiSiteProxiesAndHidesAdmin "has '$A' 'proxy_set_header X-Real-IP \$remote_addr;'"
check apiSiteProxiesAndHidesAdmin "has '$A' 'proxy_set_header Host \$host;'"
check apiSiteProxiesAndHidesAdmin "grep -A2 'location /admin/v1/' '$A' | grep -q 'return 404'"

check noDocsDeployLeft "[[ ! -e '$REPO/docs/deploy' ]]"
check noDocsDeployLeft "has '$REPO/admin/README.md' 'deploy/nginx/vesmo-admin.conf'"

echo "$passed passed, $failed failed"
[[ $failed -eq 0 ]]
