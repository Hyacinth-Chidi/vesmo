# Deploying Vesmo

> Moving to Dokploy: see [`dokploy.md`](dokploy.md). This page is the setup
> with the server's own nginx, used until the move is done.

Every push gets checked by GitHub Actions
([`.github/workflows/ci-cd.yml`](../.github/workflows/ci-cd.yml)), but only
the parts it changed. Every merge into `main` then deploys those parts to the
VPS on its own.

Design: [`docs/superpowers/specs/2026-12-11-ci-cd-design.md`](../docs/superpowers/specs/2026-12-11-ci-cd-design.md).

## What runs where

```
api.vesmo.techfamz.com    → nginx → container vesmo-api (127.0.0.1:8420) → Neon
admin.vesmo.techfamz.com  → nginx → /var/www/vesmo/admin/current   (+ /admin/v1 → vesmo-api)
vesmo.techfamz.com        → nginx → /var/www/vesmo/landing/current (+ a few public /v1 reads)

/var/www/vesmo/
├── admin/releases/<commit>/ and current → releases/<commit>   (last 5 kept)
├── landing/releases/<commit>/ and current → releases/<commit>
├── backend/compose.yml    the container's settings
├── backend/.env           DATABASE_URL, JWT_SECRET, SETTINGS_ENCRYPTION_KEY (root, 600)
├── backend/.tag           which image is running (VESMO_TAG=<commit>)
└── vesmo-deploy           the only command GitHub's key can run
```

The backend image is `vesmo-api:<commit>`, and the server keeps the last 5.
The 5SIM, Korapay, email and Google keys are not in `.env`: you set them in
the admin panel, and they're stored encrypted in the database.

## One-time setup

1. **Run the setup script** on the server, as root:

   ```sh
   git clone https://github.com/Hyacinth-Chidi/vesmo /tmp/vesmo
   bash /tmp/vesmo/deploy/server-setup.sh --dry-run   # shows what it will do
   bash /tmp/vesmo/deploy/server-setup.sh
   ```

   - It creates `/var/www/vesmo` and installs `vesmo-deploy` and
     `compose.yml`.
   - It writes `.env` with two fresh secrets (only if `.env` doesn't exist
     yet).
   - It adds the three nginx sites, then reloads nginx after `nginx -t`
     passes.
   - It adds GitHub's deploy key to root's `authorized_keys`, locked to
     `vesmo-deploy`.
   - It checks that certbot's renewal timer is on.
   - It prints the three GitHub secrets.

   The private key is shown once, then deleted from the server.
2. **DNS:** add A records for `vesmo`, `admin.vesmo` and `api.vesmo` on
   techfamz.com, pointing to the server.
3. **Certificates**, once the names answer:

   ```sh
   certbot --nginx -d vesmo.techfamz.com -d admin.vesmo.techfamz.com -d api.vesmo.techfamz.com
   certbot renew --dry-run    # proves automatic renewal works
   ```

   certbot's timer renews the certificates twice a day as needed and
   reloads nginx itself.
4. **`.env`:**
   - Open `/var/www/vesmo/backend/.env` and set `DATABASE_URL` to your Neon
     *direct* (not pooled) connection string. It should be PostgreSQL 17,
     in a region near the server, with `sslmode=require`.
   - Copy `SETTINGS_ENCRYPTION_KEY` into your password manager. If it's
     lost, the provider keys stored in the database can't be read.
   - Changing `JWT_SECRET` later signs everyone out of the app.
5. **GitHub:** go to the repo's Settings → Environments → New environment
   `production`.
   - Under "Deployment branches", choose "Selected branches" and add `main`.
   - Add the secrets `VPS_HOST`, `VPS_KNOWN_HOSTS` and `VPS_SSH_KEY`, as
     printed by the setup script.
6. **First deploy:** Actions → CI/CD → "Run workflow" on `main`, with part
   `all`. Or just merge to `main`.

## Day to day

- **Deploying:** merge into `main`. The parts you changed are checked, then
  deployed, backend first.
  - If the new backend doesn't answer `/healthz` within about 30 seconds,
    the previous version is put back and the run fails.
  - Database migrations run before the new backend starts.
- **The "Deploy" button:** Actions → CI/CD → "Run workflow" on `main`.
  - Pick a part, and optionally a commit, to rebuild and deploy it. That
    takes a few minutes.
  - If the commit is still kept on the server, the server just switches to
    it.
- **Instant rollback** on the server, as root:

  ```sh
  cat /var/www/vesmo/backend/.tag                 # the running backend version
  readlink /var/www/vesmo/admin/current           # the live admin version
  docker images vesmo-api                         # backend versions kept
  ls -t /var/www/vesmo/landing/releases           # site versions kept
  /var/www/vesmo/vesmo-deploy rollback backend <commit>
  /var/www/vesmo/vesmo-deploy rollback admin <commit>
  ```

- **Logs:** `docker logs -f vesmo-api`. Each container keeps at most
  3 × 10 MB of logs.
- **Restart:**

  ```sh
  cd /var/www/vesmo/backend && docker compose --env-file .tag restart
  ```

  After a server reboot, the container starts by itself.

## The website is the shop

`vesmo.techfamz.com` is the shop as well as the landing page. Customers sign
in, buy numbers, top up and talk to support there, so nginx sends every
customer route under `/v1/` to the backend. Payment webhooks
(`/v1/webhooks/`) and the admin API stay off this name.

- **Daily rebuild.** At 04:23 UTC every day, GitHub rebuilds and deploys only
  the website, so the app and country pages carry current prices and stock.
  The buy panel always loads live prices; the server checks the price at
  purchase, so an old price on a page is never charged.
- **The build reads the live API** (`https://api.vesmo.techfamz.com/v1/catalog/export`).
  If the API is down, the website build fails and the site that's live stays
  as it is. The next run (or the "Deploy" button, part `landing`) rebuilds it.

### First deploy of the web version (once)

The website build needs `/v1/catalog/export`, which ships in the same
release. Deploy in two pushes:

1. Push the backend commit that adds the catalog export to `main`. Wait for
   the run to go green, then check:

   ```sh
   curl -s https://api.vesmo.techfamz.com/v1/catalog/export | head -c 200
   ```

2. Push the rest. The website build now finds the export.

If both go out in one push, the backend still deploys and the website build
fails; press "Deploy" with part `landing` once the backend is live.

### Apply the new nginx site on the server (once)

`server-setup.sh` never overwrites an installed site, because certbot edits
it. Replace it by hand, as root:

```sh
rm -rf /tmp/vesmo && git clone -b main https://github.com/Hyacinth-Chidi/vesmo /tmp/vesmo
F=$(readlink -f /etc/nginx/sites-enabled/vesmo-landing.conf)
cp "$F" /root/vesmo-landing.conf.bak
cp /tmp/vesmo/deploy/nginx/vesmo-landing.conf "$F"
certbot install --nginx --cert-name vesmo.techfamz.com -d vesmo.techfamz.com --redirect
nginx -t && systemctl reload nginx
```

`certbot install` puts the existing certificate's HTTPS lines back; it
doesn't request a new certificate. If `nginx -t` fails, put the old file
back with `cp /root/vesmo-landing.conf.bak "$F" && systemctl reload nginx`.

Then check that a customer route answers through the website and webhooks
don't:

```sh
curl -s -o /dev/null -w '%{http_code}\n' https://vesmo.techfamz.com/v1/packs                 # 200
curl -s -o /dev/null -w '%{http_code}\n' -X POST https://vesmo.techfamz.com/v1/webhooks/korapay  # 404
```

### Google sign-in on the website (once)

1. Google Cloud console → APIs & Services → Credentials → Create credentials
   → OAuth client ID → **Web application**.
2. Authorized JavaScript origins: `https://vesmo.techfamz.com` and
   `http://localhost:3100` (for local development). No redirect URIs are
   needed.
3. Copy the client ID into the admin panel: Settings → App sign-in →
   **Google web client ID**. It isn't secret.
4. Settings → App sign-in → **Website address** must be
   `https://vesmo.techfamz.com`: website sign-ins only work from that
   address.

## Rules for future changes

- **Database migrations must work with the previous release too.** Add
  columns or tables; drop or rename only in a later release. A rollback runs
  the old backend against the already-migrated database.
- **Secrets never go into the repo or GitHub.** The only exception is the
  restricted deploy key.
- **The backend container uses the host network on 127.0.0.1:8420.** The
  backend trusts nginx's `X-Real-IP` only from a loopback address, which
  keeps rate limits per customer. Port 8080, the backend's default, belongs
  to Stalwart's admin page on this server.
  - To change the port, change `HTTP_ADDR` in `compose.yml`, `proxy_pass` in
    the three nginx sites and `HEALTH_URL` in `vesmo-deploy`.
    `deploy/test/config_test.sh` checks that they agree.
  - Setup stops if another program already holds the port.
  - A deploy counts as healthy only when `/healthz` answers Vesmo's
    `{"ok":true}`; another program answering on the port doesn't count.
