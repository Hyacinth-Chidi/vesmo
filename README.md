# Vesmo

Vesmo resells one-time SMS verification numbers worldwide. Customers buy
vCredits (V) with Korapay, in their own currency where Korapay collects it and
in US dollars everywhere else, or with Google Play in the Android app. They
spend vCredits on numbers.

**New to the project? Start with
[`docs/how-it-works/`](docs/how-it-works/README.md)**: how the backend, admin
panel, website and app fit together, and the main journeys step by step.

This repo holds everything except the Android app. Each part runs on its own,
with its own toolchain and dependencies; nothing is shared between them.

| Folder | What | Stack | How to run |
|---|---|---|---|
| [`backend/`](backend/README.md) | API for the app (`/v1`) and the admin panel (`/admin/v1`) | Go, PostgreSQL | `backend/README.md` |
| [`admin/`](admin/README.md) | Admin panel at admin.vesmo.techfamz.com | Next.js (static export) | `admin/README.md` |
| [`landing/`](landing/README.md) | Landing site at vesmo.techfamz.com | Next.js (static export) | `landing/README.md` |
| [`brand/`](brand/README.md) | Logo files (SVG and PNG) | — | `brand/README.md` |
| [`deploy/`](deploy/README.md) | Server setup, deploy script, nginx sites, compose file | bash, Docker, nginx | `deploy/README.md` |
| [`docs/`](docs/) | How it works, design, plans, decisions | — | — |

**The Android app** (Flutter) is its own repo, `vesmo-app`, next to this one
(`../vesmo-app`). It talks to the backend only through the customer API.
How it works inside: `vesmo-app/docs/how-it-works.md`.

The product design is
[`docs/superpowers/specs/2026-12-08-vesmo-design.md`](docs/superpowers/specs/2026-12-08-vesmo-design.md).

## Deploy

GitHub Actions ([`.github/workflows/ci-cd.yml`](.github/workflows/ci-cd.yml))
checks every push, testing only the parts that changed. Every merge into
`main` goes live on the VPS by itself:

- the backend as the `vesmo-api` Docker container;
- the admin panel and landing site as plain files under `/var/www/vesmo/`.

One-time server setup, rollback and logs:
[`deploy/README.md`](deploy/README.md).
