# Vesmo

Vesmo resells one-time SMS verification numbers to customers in Nigeria. They
pay in naira and spend vCredits (V).

This repo holds everything except the Android app. Each part runs on its own,
with its own toolchain and dependencies; nothing is shared between them.

| Folder | What | Stack | How to run |
|---|---|---|---|
| [`backend/`](backend/README.md) | API for the app (`/v1`) and the admin panel (`/admin/v1`) | Go, PostgreSQL | `backend/README.md` |
| [`admin/`](admin/README.md) | Admin panel at admin.vesmo.techfamz.com | Next.js (static export) | `admin/README.md` |
| [`landing/`](landing/README.md) | Landing site at vesmo.techfamz.com | Next.js (static export) | `landing/README.md` |
| [`brand/`](brand/README.md) | Logo files (SVG and PNG) | — | `brand/README.md` |
| [`docs/`](docs/) | Design, plans, decisions, deploy configs | — | — |

**The Android app** (Flutter) is its own repo, `vesmo-app`, next to this one
(`../vesmo-app`). It talks to the backend only through the customer API.

The product design is
[`docs/superpowers/specs/2026-12-08-vesmo-design.md`](docs/superpowers/specs/2026-12-08-vesmo-design.md).
The nginx configs for deployment are in [`docs/deploy/`](docs/deploy/).
