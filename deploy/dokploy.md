# Vesmo on Dokploy

One repo, three applications and a database in one Dokploy project. Each
application builds its own folder, so each has its own settings, logs,
deploys and rollbacks.

| Application | Dockerfile path | Docker context path | Watch path | Domain | Container port |
|---|---|---|---|---|---|
| API | `backend/Dockerfile` | `backend` | `backend/**` | api.vesmo.techfamz.com | 8420 |
| Admin | `admin/Dockerfile` | `admin` | `admin/**` | admin.vesmo.techfamz.com | 80 |
| Website | `landing/Dockerfile` | `landing` | `landing/**` | vesmo.techfamz.com | 80 |

For all three: provider GitHub, this repo, branch `main`, build type Dockerfile.

## 1. Database

Create a Postgres 17 database in the project. Its *internal* connection URL
is the API's `DATABASE_URL`. Don't give it an external port. Turn on
scheduled backups to an S3-compatible bucket.

## 2. API

Environment:

```
DATABASE_URL=<the database's internal connection URL>
JWT_SECRET=<from /var/www/vesmo/backend/.env>
SETTINGS_ENCRYPTION_KEY=<from /var/www/vesmo/backend/.env>
HTTP_ADDR=0.0.0.0:8420
ADMIN_HOST=admin.vesmo.techfamz.com
TRUSTED_PROXIES=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16
```

- **Keep the same `SETTINGS_ENCRYPTION_KEY`** if the data is copied from the
  old database: without it, the 5SIM, Korapay, email and Google keys stored
  there can't be read.
- `ADMIN_HOST` makes the admin API answer on the admin address only.
- `TRUSTED_PROXIES` are the networks whose `X-Real-IP` the API believes
  (Traefik and the two sites). Never give the API a public port: with these
  set, whoever can reach it directly could pose as any customer address.
- The API updates the database itself when it starts, and the image has its
  own health check. Under Advanced → Swarm Settings → Update Config, use this
  so a version that doesn't become healthy is put back:

  ```json
  { "Parallelism": 1, "Order": "start-first", "FailureAction": "rollback" }
  ```

  Old and new overlap for a few seconds. That's safe: orders, refunds and
  payments are settled under row locks, once each. It's also why migrations
  must work with the previous release.

## 3. Admin and website

Environment, for both, with the API application's *App Name* from Dokploy:

```
API_UPSTREAM=http://<API app name>:8420
```

- The website's build downloads the catalogue from
  `https://api.vesmo.techfamz.com`, so deploy it after the API answers there.
  To read it from elsewhere, set the build-time argument `VESMO_API`.
- The app's Google Play link is the website's build-time argument
  `NEXT_PUBLIC_PLAY_URL`.
- Use the same Update Config as for the API.

## 4. While the server's nginx still has ports 80 and 443

nginx keeps the certificates and passes the three names to Traefik's HTTP
port. Until nginx is gone:

- **HTTPS off** on the three Dokploy domains. Let's Encrypt can't reach
  Traefik while nginx has port 80.
- **Traefik must believe nginx's customer address**, or every customer shares
  one rate limit. In Traefik's `traefik.yml`, under the `web` entry point:

  ```yaml
  entryPoints:
    web:
      address: ":80"
      forwardedHeaders:
        trustedIPs: ["127.0.0.1/32", "10.0.0.0/8", "172.16.0.0/12"]
  ```

- The old `vesmo-api` container keeps running until the new API has taken
  over, then stop it. Two APIs on two databases would both watch the same
  5SIM account.

When Traefik takes 80 and 443: remove `trustedIPs` again, then turn on HTTPS
(Let's Encrypt) on the three domains.

## 5. Deploys from GitHub

Leave Dokploy's own auto-deploy off: GitHub Actions tests first, then tells
Dokploy which applications to deploy. In the repo's Settings → Secrets and
variables → Actions:

| Kind | Name | Value |
|---|---|---|
| Repository variable | `DEPLOY_VIA` | `dokploy` (stops the old deploys over SSH) |
| Repository variable | `DOKPLOY_URL` | Dokploy's public address, `https://…` |
| Repository variable | `DOKPLOY_BACKEND_ID`, `DOKPLOY_ADMIN_ID`, `DOKPLOY_LANDING_ID` | each application's ID |
| Secret in the `production` environment | `DOKPLOY_API_KEY` | a Dokploy API key |

Set `DEPLOY_VIA` as soon as Vesmo runs on Dokploy. Without `DOKPLOY_URL`,
nothing deploys on its own: press Deploy in Dokploy. The website also needs a
daily deploy for current prices; GitHub starts it at 04:23 UTC.
