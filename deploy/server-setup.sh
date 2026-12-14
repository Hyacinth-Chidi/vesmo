#!/usr/bin/env bash
# One-time (and safe to re-run) server setup for Vesmo. Run as root from a clone:
#   git clone https://github.com/Hyacinth-Chidi/vesmo /tmp/vesmo
#   bash /tmp/vesmo/deploy/server-setup.sh --dry-run   # shows what it would do
#   bash /tmp/vesmo/deploy/server-setup.sh
# It creates no users, never touches an existing .env, never overwrites an
# installed nginx site (certbot edits those), and leaves other projects alone.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="${VESMO_ROOT:-/var/www/vesmo}"
NGINX_DIR="${NGINX_DIR:-/etc/nginx}"
SSH_DIR="${SSH_DIR:-/root/.ssh}"
DRY=false
[[ "${1:-}" == --dry-run ]] && DRY=true

say() { printf '%s\n' "$*"; }
die() { printf 'server-setup: %s\n' "$*" >&2; exit 1; }
# do_ "<what>" cmd args… — runs it, or in a dry run only says what it would do.
do_() { local what=$1; shift; if $DRY; then say "would: $what"; else "$@"; fi; }

# ---------------------------------------------------------------- 1. checks
if ! $DRY; then
  [[ "${EUID_OVERRIDE:-$EUID}" -eq 0 ]] || die "run as root (e.g. sudo bash $0)"
  for c in docker nginx openssl flock ssh-keygen systemctl install; do
    command -v "$c" >/dev/null || die "missing $c"
  done
  docker compose version >/dev/null 2>&1 || die "the Docker Compose plugin is missing (apt install docker-compose-plugin)"
else
  say "would: check root, docker compose, nginx, openssl, flock, ssh-keygen"
fi

# Vesmo's port (HTTP_ADDR in compose.yml) must be free, or held by Vesmo itself.
# Otherwise nginx would send Vesmo's traffic to that other program.
PORT="$(sed -n 's/^ *HTTP_ADDR: 127\.0\.0\.1:\([0-9][0-9]*\) *$/\1/p' "$HERE/compose.yml")"
[[ -n "$PORT" ]] || die "compose.yml sets no HTTP_ADDR: 127.0.0.1:<port>"
if ! $DRY; then
  command -v ss >/dev/null || die "missing ss"
  holder="$(ss -Htlnp "sport = :$PORT" 2>/dev/null || true)"
  if [[ -n "$holder" && -z "$(docker ps -q --filter 'name=^vesmo-api$' 2>/dev/null)" ]]; then
    die "port $PORT is already used by another program:
$holder
Pick a free port: change HTTP_ADDR in deploy/compose.yml, the proxy_pass port in
deploy/nginx/*.conf and the HEALTH_URL port in deploy/vesmo-deploy, then re-run."
  fi
else
  say "would: check port $PORT is free"
fi

# ---------------------------------------------------------------- 2–3. folders and files
do_ "mkdir -p $ROOT/{admin,landing}/releases $ROOT/backend" \
  mkdir -p "$ROOT/admin/releases" "$ROOT/landing/releases" "$ROOT/backend"
do_ "install $ROOT/vesmo-deploy (root, 0755)" \
  install -m 0755 "$HERE/vesmo-deploy" "$ROOT/vesmo-deploy"
do_ "install $ROOT/backend/compose.yml" \
  install -m 0644 "$HERE/compose.yml" "$ROOT/backend/compose.yml"

# ---------------------------------------------------------------- 4. .env (never overwritten)
ENV_FILE="$ROOT/backend/.env"
write_env() {
  (umask 077 && printf 'DATABASE_URL=%s\nJWT_SECRET=%s\nSETTINGS_ENCRYPTION_KEY=%s\n' \
    PASTE_YOUR_NEON_DIRECT_URL_HERE "$(openssl rand -base64 48 | tr -d '\n')" "$(openssl rand -base64 32)" > "$ENV_FILE")
  chmod 600 "$ENV_FILE"
}
if [[ -f "$ENV_FILE" ]]; then
  say "keeping existing $ENV_FILE"
else
  do_ "create $ENV_FILE (mode 600) with fresh JWT_SECRET and SETTINGS_ENCRYPTION_KEY" write_env
fi

# ---------------------------------------------------------------- 5. nginx sites
install_site() {
  local f=$1 avail="$NGINX_DIR/sites-available/$1"
  [[ -e "$avail" ]] || install -m 0644 "$HERE/nginx/$f" "$avail"
  ln -sfn "$avail" "$NGINX_DIR/sites-enabled/$f"
}
for f in vesmo-api.conf vesmo-admin.conf vesmo-landing.conf; do
  if [[ -e "$NGINX_DIR/sites-available/$f" ]]; then
    say "keeping installed nginx site $f (certbot may have edited it)"
    $DRY || ln -sfn "$NGINX_DIR/sites-available/$f" "$NGINX_DIR/sites-enabled/$f"
  else
    do_ "install nginx site $f" install_site "$f"
  fi
done
# A broken config must never stay enabled: the next reload anywhere (certbot
# renewing another site, say) would fail for every project on this server.
reload_nginx() {
  if ! nginx -t; then
    rm -f "$NGINX_DIR"/sites-enabled/vesmo-api.conf "$NGINX_DIR"/sites-enabled/vesmo-admin.conf "$NGINX_DIR"/sites-enabled/vesmo-landing.conf
    die "nginx -t failed; Vesmo's sites were switched off again and nginx was not reloaded"
  fi
  systemctl reload nginx
}
do_ "nginx -t && systemctl reload nginx" reload_nginx

# ---------------------------------------------------------------- 6. GitHub's deploy key
AK="$SSH_DIR/authorized_keys"
add_key() {
  local tmp; tmp="$(mktemp -d)"
  ssh-keygen -q -t ed25519 -N '' -C vesmo-github-deploy -f "$tmp/key"
  mkdir -p "$SSH_DIR" && chmod 700 "$SSH_DIR"
  printf 'restrict,command="%s" %s\n' "$ROOT/vesmo-deploy" "$(cat "$tmp/key.pub")" >> "$AK"
  chmod 600 "$AK"
  say ""
  say "==================== paste into GitHub secret VPS_SSH_KEY ===================="
  cat "$tmp/key"
  say "==================== (shown once; it is now deleted from this server) ========"
  rm -rf "$tmp"
}
if grep -q 'vesmo-github-deploy' "$AK" 2>/dev/null; then
  say "GitHub deploy key already installed (to replace it, delete the vesmo-github-deploy line in $AK and re-run)"
else
  do_ "add GitHub deploy key to $AK, restricted to $ROOT/vesmo-deploy" add_key
fi

# ---------------------------------------------------------------- 7. certificate renewal
check_renewal() {
  if systemctl is-active --quiet certbot.timer || systemctl is-active --quiet snap.certbot.renew.timer; then
    say "certbot renewal timer is active"
  elif systemctl list-unit-files certbot.timer >/dev/null 2>&1 && systemctl list-unit-files certbot.timer | grep -q certbot.timer; then
    systemctl enable --now certbot.timer && say "certbot renewal timer enabled"
  else
    say "WARNING: no certbot renewal timer found. Add this line to root's crontab (crontab -e):"
    say "  17 3,15 * * * certbot renew --quiet"
  fi
}
do_ "check certbot renewal timer (enable it if needed)" check_renewal

# ---------------------------------------------------------------- 8–9. what to do next
host_ip="$(hostname -I 2>/dev/null | awk '{print $1}' || true)"
host_key="$(cut -d' ' -f1,2 /etc/ssh/ssh_host_ed25519_key.pub 2>/dev/null || true)"
ip_text="${host_ip:-THIS_SERVER_IP}"
key_text="${host_key:-<first two fields of /etc/ssh/ssh_host_ed25519_key.pub>}"
cat <<EOF

GitHub → Settings → Environments → production (deployment branches: main only) → secrets:
  VPS_HOST         $ip_text
  VPS_KNOWN_HOSTS  $ip_text $key_text
  VPS_SSH_KEY      the private key printed above (only on the first run)

Next steps:
  1. DNS: A records for vesmo, admin.vesmo and api.vesmo (.techfamz.com) → $ip_text
  2. Certificates, once DNS answers:
       certbot --nginx -d vesmo.techfamz.com -d admin.vesmo.techfamz.com -d api.vesmo.techfamz.com
       certbot renew --dry-run
  3. Edit $ENV_FILE: set DATABASE_URL to your Neon *direct* connection string.
     Copy SETTINGS_ENCRYPTION_KEY into your password manager; losing it makes the
     stored provider keys unreadable.
  4. Merge to main (or press "Deploy" in GitHub Actions) for the first deploy.
EOF
