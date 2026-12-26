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
check apiSiteProxiesAndHidesAdmin "has '$A' 'proxy_set_header X-Real-IP \$remote_addr;'"
check apiSiteProxiesAndHidesAdmin "has '$A' 'proxy_set_header Host \$host;'"
check apiSiteProxiesAndHidesAdmin "grep -A2 'location /admin/v1/' '$A' | grep -q 'return 404'"

# One port for Vesmo on the server, the same everywhere. 8080 is Stalwart's.
PORT=8420
check onePortEverywhere "has '$C' 'HTTP_ADDR: 127.0.0.1:$PORT'"
check onePortEverywhere "[[ \$(grep -rh 'proxy_pass' '$D/nginx' | wc -l) -eq 5 ]]"
check onePortEverywhere "[[ -z \"\$(grep -rh 'proxy_pass' '$D/nginx' | grep -vF 'proxy_pass http://127.0.0.1:$PORT;')\" ]]"
check onePortEverywhere "has '$D/vesmo-deploy' 'http://127.0.0.1:$PORT/healthz'"
check onePortEverywhere "has '$REPO/.github/workflows/ci-cd.yml' 'HTTP_ADDR=127.0.0.1:$PORT'"
check onePortEverywhere "has '$REPO/.github/workflows/ci-cd.yml' 'http://127.0.0.1:$PORT/healthz'"
check onePortEverywhere "! grep -rq '127.0.0.1:8080' '$D/nginx' '$C' '$D/vesmo-deploy' '$D/server-setup.sh'"

# The deploy downloads every artifact into one folder under unique names, so
# the layout is the same whether one part changed or all three. (Downloading
# all without merging puts a lone artifact straight into the folder, but
# several into per-artifact folders: a backend-only deploy found no image.)
W="$REPO/.github/workflows/ci-cd.yml"
check oneArtifactLayout "has '$W' 'merge-multiple: true'"
check oneArtifactLayout "has '$W' 'tar -C out -czf \${{ matrix.part }}-site.tar.gz .'"
check oneArtifactLayout "has '$W' 'path: \${{ matrix.part }}/\${{ matrix.part }}-site.tar.gz'"
check oneArtifactLayout "has '$W' '< artifacts/vesmo-api.tar.gz'"
check oneArtifactLayout "has '$W' 'f=\"artifacts/\$part-site.tar.gz\"'"
check oneArtifactLayout "! grep -qE 'artifacts/backend-image/|-site/site\\.tar\\.gz' '$W'"

check noDocsDeployLeft "[[ ! -e '$REPO/docs/deploy' ]]"
check noDocsDeployLeft "has '$REPO/admin/README.md' 'deploy/nginx/vesmo-admin.conf'"

# The website (vesmo.techfamz.com) is the shop too: every customer route goes
# through it same-origin, but webhooks and the admin API stay off this name.
L="$D/nginx/vesmo-landing.conf"
csp() { grep -m1 -oE 'Content-Security-Policy "[^"]+"' "$L" | tr ';' '\n'; }
allows() { csp | grep -E "^ *$1 " | grep -qF -- "$2"; }
check landingProxiesAllCustomerRoutes "grep -A6 'location ^~ /v1/ {' '$L' | grep -qF 'proxy_pass http://127.0.0.1:$PORT;'"
check landingProxiesAllCustomerRoutes "grep -A6 'location ^~ /v1/ {' '$L' | grep -qF 'client_max_body_size 64k;'"
check landingProxiesAllCustomerRoutes "grep -A6 'location ^~ /v1/ {' '$L' | grep -qF 'proxy_read_timeout 30s;'"
check landingProxiesAllCustomerRoutes "! grep -q 'limit_except' '$L'"
check landingCompressesPriceList "grep -A9 'location = /v1/catalog/export {' '$L' | grep -qF 'gzip_types application/json;'"
check landingHidesWebhooksAndAdmin "has '$L' 'location ^~ /v1/webhooks/ { return 404; }'"
check landingHidesWebhooksAndAdmin "has '$L' 'location ^~ /admin/ { return 404; }'"
check landingCspAllowsGoogle "allows script-src https://accounts.google.com/gsi/client"
check landingCspAllowsGoogle "allows style-src https://accounts.google.com/gsi/style"
check landingCspAllowsGoogle "allows connect-src https://accounts.google.com/gsi/"
check landingCspAllowsGoogle "allows frame-src https://accounts.google.com/gsi/"
check landingCspAllowsKorapay "allows script-src https://korablobstorage.blob.core.windows.net"
check landingCspAllowsKorapay "allows connect-src https://api.korapay.com"
check landingCspAllowsKorapay "allows frame-src https://checkout.korapay.com"
check landingCspAllowsKorapay "allows font-src https://korablobstorage.blob.core.windows.net"
check landingCspAllowsKorapay "allows img-src https://korablobstorage.blob.core.windows.net"
check landingCspAllowsKorapay "allows frame-ancestors \"'none'\""
# A location with its own add_header drops the server's headers, so each one repeats them.
check htmlLocationKeepsCsp "grep -A8 'location ~\* \\\.html\$ {' '$L' | grep -q 'Content-Security-Policy'"
check htmlLocationKeepsCsp "[[ \$(grep -oE 'Content-Security-Policy \"[^\"]+\"' '$L' | sort -u | wc -l) -eq 1 ]]"
check signedInPagesNoStore "grep -A9 'location ~ ^/(numbers|wallet|support|account)/ {' '$L' | grep -qF 'Cache-Control \"no-store\"'"
check signedInPagesNoStore "grep -A9 'location ~ ^/(numbers|wallet|support|account)/ {' '$L' | grep -q 'Content-Security-Policy'"
# The signed-in pages' location must come before the .html one: nginx uses the first regex that matches.
check signedInPagesNoStore "[[ \$(grep -n 'location ~ ^/(numbers' '$L' | cut -d: -f1) -lt \$(grep -n 'location ~\* ' '$L' | cut -d: -f1) ]]"

# The website's app and country pages carry build-time prices: rebuild them daily.
check scheduleRebuildsLandingDaily "has '$W' '- cron: \"23 4 * * *\"'"
check scheduleRebuildsLandingDaily "grep -A2 'EVENT\" == schedule' '$W' | grep -qF 'backend=false\\nadmin=false\\nlanding=true\\ndeploy_tools=false'"
check scheduleRebuildsLandingDaily "has '$W' '\"\$EVENT\" == push || \"\$EVENT\" == workflow_dispatch || \"\$EVENT\" == schedule'"

# The Dokploy containers carry the same rules as the nginx sites (their
# behaviour is checked by web-rules.mjs in the web_image job).
policy() { grep -oE 'Content-Security-Policy "[^"]+"' "$1" | sort -u; }
for part in admin landing; do
  T="$REPO/$part/nginx.conf.template"
  check containersKeepTheRules "[[ -n \"\$(policy '$T')\" && \"\$(policy '$T')\" == \"\$(policy '$D/nginx/vesmo-$part.conf')\" ]]"
  check containersKeepTheRules "has '$T' 'set \$api \${API_UPSTREAM};'"
  check containersKeepTheRules "has '$T' 'access_log off;'"
done
check oneDeployAtATime "has '$W' \"vars.DEPLOY_VIA != 'dokploy' &&\""
check oneDeployAtATime "has '$W' \"vars.DEPLOY_VIA == 'dokploy' && vars.DOKPLOY_URL != ''\""

echo "$passed passed, $failed failed"
[[ $failed -eq 0 ]]
