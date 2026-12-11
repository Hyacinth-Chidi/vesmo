# CI/CD for the vesmo repo — design

Approved by the owner on 2026-12-11. The owner's choices:

- GitHub repo `Hyacinth-Chidi/vesmo`.
- **Approach A:** the backend runs in a Docker container, as slimshot and
  delta already do.
- **The database is Neon**, hosted outside the server.
- **Deploys are automatic** when `main` changes.
- **Everything on the server lives under `/var/www/vesmo/`.**
- **The GitHub repo is public.**
- **No separate deploy user.** GitHub logs in as root with its own key,
  restricted to the deploy script. `.env` is owned by root, so the owner
  can open and edit it.

The Android app (`vesmo-app`) is a separate repo and not part of this.

## Intent

The repo checks itself on every push. Each change merged into `main` then
goes live on the owner's VPS with no hand copying. The owner merges only
when they decide to, so the merge is the "go".

## The server, as it is today (from the owner's check)

**Machine:** Contabo VPS, Ubuntu 24.04, 6 CPUs, 11 GB of memory (9.7 GB
free), 68 GB of free disk.

**Logins:** root over SSH; the firewall (ufw) allows only SSH and nginx.

**Already running:**
- nginx 1.24 with certbot 2.9, serving other `*.techfamz.com` sites (delta,
  qlip, slimshot).
- Docker 29 with Compose stacks (slimshot, delta). slimshot has its own
  PostgreSQL container; Vesmo will not use it.

**Not installed:** Go and the PostgreSQL client tools.

**Free for Vesmo:** port 8080 on 127.0.0.1.

## Goals

### 1. Checks (CI) on every push and every pull request into `main`

Only the parts that changed are checked. A change to `docs/` or `brand/`
alone checks nothing.

| Part | What runs |
|---|---|
| backend | `go vet ./...`, `go build ./...`, `go test ./...` against a throwaway PostgreSQL 17 in the runner (`TEST_DATABASE_URL`). The Docker image is built too, without being kept, so a broken Dockerfile fails here, not at deploy time. |
| admin | `npm ci`, `npm run lint`, `npm run typecheck`, `npm test`, `npm run build` |
| landing | the same steps as admin (lint and typecheck where the scripts exist) |

- Go comes from `go.mod` (1.27.4). Node is 26, matching the owner's machine.
- The checks never touch Neon or the server.

### 2. Deploy (CD) automatically after a push to `main`

Each part whose checks passed in that run is deployed.

**Backend:**
1. Build the image `vesmo-api:<commit>` from `backend/Dockerfile`: a
   multi-stage build, static Go binary, distroless base, running as a
   non-root user (about 27 MB).
2. Send it to the server over SSH (`docker save` piped to `docker load`).
   There's no image registry.
3. Run `vesmo migrate` in a one-off container with the server's `.env`.
4. Switch the `vesmo-api` service to the new tag.
5. Wait for `GET /healthz` on 127.0.0.1:8080. If it doesn't answer within
   about 30 s, switch back to the previous tag and fail the deploy.

**Admin and landing:**
1. Build the static export (`out/`).
2. Stream it over SSH into `/var/www/vesmo/<part>/releases/<commit>/`.
3. Atomically repoint `/var/www/vesmo/<part>/current` to it.
4. nginx serves `current`.

**Retention:** the last 5 backend images and the last 5 web releases are
kept; older ones are removed.

**Ordering:** deploys never overlap (one queue for production). The backend
deploys before the web parts in the same run.

### 3. Manual button for redeploy and rollback

GitHub Actions gets a "Deploy" run with two inputs:

- **part:** backend, admin, landing or all;
- **version:** a commit, defaulting to `main`.

It deploys that version. A version still kept on the server is just
switched to, which is instant.

### 4. Locked-down access

GitHub logs in as root, the owner's choice: no separate user. It uses its
own SSH key, separate from the owner's login.

In root's `authorized_keys`, that key is restricted with
`restrict,command="/var/www/vesmo/vesmo-deploy"`. It can only run that one
script, which accepts only these commands:

- `backend <sha>`
- `web <admin|landing> <sha>`
- `rollback <part> <sha>`

`<sha>` must be a 40-character hex commit.

- A leaked key can't open a shell, forward ports, or touch any other
  project. SSH runs with `no-pty`, `no-port-forwarding`, and the
  restricting options in `authorized_keys`.
- The host key is pinned in GitHub (`known_hosts`), so the deploy can't be
  redirected to another machine.

### 5. Secrets stay on the server

`/var/www/vesmo/backend/.env` holds the three startup values:

- `DATABASE_URL` (the Neon direct connection string, `sslmode=require`)
- `JWT_SECRET`
- `SETTINGS_ENCRYPTION_KEY`

The file is created once by hand, owned by root with mode 600. The owner,
logged in as root, can open and edit it.

- It never goes in git or GitHub.
- GitHub's secrets are only `VPS_HOST`, `VPS_SSH_KEY` and
  `VPS_KNOWN_HOSTS`, in a "production" environment.
- Provider keys (5SIM, Korapay, SMTP, Google) stay in the database, set from
  the admin panel (owner's rule).

### 6. One-time server setup the owner runs once, as root

`deploy/server-setup.sh` is idempotent and safe to re-run. It:

- creates the folder layout (below);
- installs `backend/compose.yml` and the `vesmo-deploy` script (owned by
  root);
- generates a separate GitHub key pair;
- adds the public half to root's `authorized_keys`, restricted to
  `vesmo-deploy`;
- prints the private half once for GitHub, then deletes it from the server;
- prints the `known_hosts` line;
- installs the three nginx sites (admin, landing, and the new API site).

It never restarts other projects or edits their nginx sites. nginx is
reloaded only after `nginx -t` passes.

**nginx files and certbot:**
- The sites start as plain HTTP, so `nginx -t` passes before any
  certificate exists. certbot then adds HTTPS to them.
- The setup installs a site file only if it isn't there yet, so a re-run
  never undoes certbot's changes.

**Before `.env` exists:** a backend deploy stops with "create
/var/www/vesmo/backend/.env first" and changes nothing. The web parts can still deploy.

**The owner then:**
1. adds three DNS A records (`vesmo`, `admin.vesmo`, `api.vesmo` →
   the VPS IP);
2. runs certbot for the three names;
3. writes `/var/www/vesmo/backend/.env` (a command generates the two
   secrets);
4. adds the three secrets to GitHub.

**The runbook** (`deploy/README.md`) covers these steps, rollback, logs
(`docker logs vesmo-api`) and where everything lives.

## Folder layout on the server (owner's choice)

```
/var/www/vesmo/
├── admin/
│   ├── releases/<commit>/   last 5 builds
│   └── current → releases/<commit>   nginx root for admin.vesmo.techfamz.com
├── landing/
│   ├── releases/<commit>/
│   └── current → releases/<commit>   nginx root for vesmo.techfamz.com
├── backend/
│   ├── compose.yml          runs the vesmo-api container
│   └── .env                 3 secrets, mode 600, owned by root
└── vesmo-deploy             the forced-command script, owned by root
```

nginx serves only `admin/current` and `landing/current`. No site's root is
`/var/www/vesmo` or `backend/`, so `.env` can never be downloaded. The
backend program itself lives in the Docker image, not in this folder.

## Container settings (`deploy/compose.yml`)

- Service `vesmo-api`, image `vesmo-api:${VESMO_TAG}`.
- `env_file: .env`.
- **Host network:** `network_mode: host`, with the backend listening on its
  default `127.0.0.1:8080`, so it is still reachable only from the server.
  - The backend trusts nginx's `X-Real-IP` only from a loopback address
    (`ratelimit.ClientIP`).
  - On Docker's bridge network, nginx's requests would come from the bridge
    gateway instead. Every customer would then share one rate-limit bucket.
  - The host network keeps the source as 127.0.0.1, with no backend change.
- Non-secret tuning stays at its defaults.
- `mem_limit: 256m`, `restart: unless-stopped`, read-only root filesystem.
- Logging: `json-file`, max 10 MB × 3 files.

## Non-goals

- CI/CD for the app repo.
- A staging environment.
- Zero-downtime blue/green for the API. A few seconds' pause on deploy is
  acceptable: all state is in the database, and the backend re-checks
  half-finished orders on start.
- Monitoring and alerting beyond the deploy health check.
- Nightly `pg_dump`: Neon's restore history covers backups for now (owner
  may revisit).
- Fixing the VPS's other findings: root/password SSH, and Docker ports 3000
  and 4477 open to the network.
- Creating the Neon project; the owner does that and pastes its URL.

## Anti-goals (failure even if it "works")

- Any secret in the repo or in GitHub besides the restricted deploy key.
- A deploy that leaves the API down: a failed health check must put the
  previous version back.
- Anything that touches slimshot, delta, qlip or their nginx sites.
- A GitHub key that can do more than run `vesmo-deploy`.

## Constraints

- **GitHub actions:** only official ones (`actions/checkout`,
  `actions/setup-go`, `actions/setup-node`). Changed parts are detected with
  `git diff` in a shell step, not a third-party action.
- **Database migrations must stay backward-compatible with the previous
  release** (add, don't drop or rename in the same release), so a rollback
  still runs against the migrated database. This becomes a rule for future
  backend work.
- **Neon:** PostgreSQL 17 project, in a region close to the VPS; direct
  (non-pooled) connection string. The backend needs PostgreSQL 15 or later.
- **Ports:** the backend binds only 127.0.0.1:8080 (host network), so nginx
  is the one door in.
- **Public repo:**
  - Deploys run only on pushes to `main`. The "production" environment
    holding the deploy secrets is restricted to the `main` branch.
  - Pull requests (including from forks) run checks without secrets.
  - Never `pull_request_target` with the PR's code.
  - Actions minutes are free for public repos.
  - Making the repo private later changes nothing here.

## Approaches

1. **A. Docker container for the backend; web parts as static files
   (chosen).** Matches how the VPS already runs projects and gives instant
   rollback by image tag. Neon removes the need for a database container.
2. **B. The Go binary as a systemd service.** About the same weight with
   Neon, but runs differently from everything else on the server.
3. **C. Build on the server.** Needs Go and Node there, and builds would
   compete with live projects for CPU. Dropped.

## Repo changes

- `.github/workflows/ci-cd.yml`: the checks, the automatic deploy, and the
  manual "Deploy" run.
- `backend/Dockerfile` and `backend/.dockerignore`.
- `deploy/` (new, at the repo root), holding:
  - `server-setup.sh` and `vesmo-deploy`;
  - `compose.yml`;
  - `nginx/`: the admin and landing sites moved here from `docs/deploy`,
    roots changed to `/var/www/vesmo/<part>/current`, plus the new
    `api.vesmo.techfamz.com` site;
  - `README.md` (the runbook).
- Links to `docs/deploy` (admin README) are updated.

## How we'll know it's done

**On GitHub:**
- A push touching only `admin/` runs only the admin checks.
- A pull request runs checks and never deploys.
- The workflows pass `actionlint`.

**Locally:**
- `vesmo-deploy` refuses anything but its exact commands; tests run it
  against a fake `docker` in a temporary folder.
- `server-setup.sh` passes a dry run: it lists what it would do without
  doing it.

**On the server, after the owner's one-time setup:**
- The first push to `main` puts the API (`https://api.vesmo.techfamz.com/healthz`),
  the admin panel and the landing site live.
- A deliberately broken backend version rolls itself back.
- The "Deploy" button can switch to the previous version.
