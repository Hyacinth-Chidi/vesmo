# CI/CD — decisions

Design: `docs/superpowers/specs/2026-12-11-ci-cd-design.md`.
Plan: `docs/superpowers/plans/2026-12-11-ci-cd.md`.
Runbook: `deploy/README.md`.

## Chosen by the owner (2026-12-11)

- **Code hosting:** GitHub, public repo `Hyacinth-Chidi/vesmo`, with
  GitHub Actions.
- **Approach A:** the backend runs in a Docker container, like the other
  projects on the VPS. The admin and landing sites are static files served
  by nginx.
- **Database:** Neon, outside the server. CI uses a throwaway PostgreSQL 17.
- **Deploys:** automatic when `main` changes, plus a "Deploy" button.
- **Server layout:** everything under `/var/www/vesmo/`.
- **No separate deploy user:** GitHub logs in as root with its own key,
  restricted to `vesmo-deploy`. `.env` is root's, so the owner can edit it.
- **Certificates:** renew automatically.

## Calls made while building

- **Host network for the container.** The backend trusts `X-Real-IP` only
  from a loopback address. On Docker's bridge network, every customer would
  share one rate-limit bucket.
- **Line endings.** `.gitattributes` keeps scripts, YAML, nginx files and
  the Dockerfile at LF, because this Windows checkout converts to CRLF and
  CRLF shell scripts break on Linux.
- **`vesmo-deploy` exit codes.**

  | Code | Meaning |
  |---|---|
  | 0 | ok |
  | 2 | bad command |
  | 3 | `.env` not ready |
  | 4 | version not kept |
  | 5 | unhealthy; rolled back |
  | 6 | bad upload |
  | 7 | migration failed |
  | 8 | another deploy still running (lock timeout, 600 s) |

- **Tests use a 4-connection database pool**, the smallest one production
  gets (pgxpool's default on a 4-CPU machine). CI's first runs hung for
  30 minutes: buying a number looked up the price through the pool while
  holding a transaction, so concurrent buys could each hold one connection
  and wait forever for a second. My PC's bigger default pool hid it. The
  lookup now goes through the transaction. A run with a 1-connection pool
  found no other place doing this.
- **Port 8420, not 8080.** Stalwart's admin page took 127.0.0.1:8080 after
  the first look at the server. nginx then sent `api.vesmo` to Stalwart, and
  the old health check would have accepted Stalwart's redirect as a healthy
  Vesmo. Now:
  - setup stops if the port is taken by anything but Vesmo;
  - the health check requires Vesmo's own `{"ok":true}`;
  - a config test keeps compose, nginx, `vesmo-deploy` and CI on one port.

  The backend's own default stays 8080 for local development.
- **One artifact folder (2026-12-15).** The deploy job downloads every
  artifact into `artifacts/` with `merge-multiple`, under unique names
  (`vesmo-api.tar.gz`, `admin-site.tar.gz`, `landing-site.tar.gz`).
  Downloading all without merging puts a lone artifact straight into the
  folder but several into per-name folders, so the first backend-only deploy
  found no image. `deploy/test/config_test.sh` checks the layout.
- **Rollback runs no migrations.** Migrations must stay backward-compatible
  with the previous release, so the old backend runs fine on the migrated
  database.
- **Missing certbot timer.** If no renewal timer exists, setup prints a
  cron line rather than editing root's crontab.
- **GitHub actions** are pinned to their current major versions, looked up
  on 2026-12-13: checkout, setup-go, setup-node and upload-artifact v7;
  download-artifact v8; actionlint v1.7.12.
- **shellcheck** runs at warning level. The test files disable SC2016 and
  SC2034, because their checks are strings run by `eval`.
- **A failed backend deploy skips the web deploy in the same run.** A new
  site may depend on the new API.
- **The "Deploy" button rebuilds the chosen commit** (a few minutes), and the
  server switches instantly when it already has that version. For an
  immediate rollback, run `vesmo-deploy rollback` on the server.
- **Queued deploys.** GitHub keeps one deploy running and one waiting. If
  three merges land within one deploy, the middle run is dropped, and the
  newest run deploys only what *it* changed. Use the "Deploy" button with
  part `all` if a part was missed.

## Verified

- **Locally:** script tests (changed parts 7, `vesmo-deploy` 55,
  configuration 18, setup dry run 17), `shellcheck` 0.11 and `actionlint`
  1.7.12.
- **Only on GitHub** (no Docker on the owner's PC):
  - the image build;
  - its smoke test (`migrate`, `serve`, `/healthz`, read-only like
    production);
  - `nginx -t` on the three sites;
  - the lock test.

## Still to do

- Push the `ci-cd` branch and watch its first run. This needs the owner's
  go-ahead.
- **Owner's one-time setup** on the server: setup script, DNS, certbot,
  `.env`, GitHub environment and secrets. Then the first deploy.
- **Not part of this:** the VPS's root/password SSH logins, and Docker ports
  3000 and 4477 being open to the network.
