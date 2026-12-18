# How Vesmo works

Start here if you are new to the project. This folder explains how the
pieces fit together and why they are built the way they are. Each part's own
README covers how to install, run and test it.

| Read | For |
|---|---|
| This page | What Vesmo is, the four parts, how they connect, the words we use |
| [flows.md](flows.md) | The main journeys step by step: sign-in, buying a number, receiving the code, topping up, refunds, support |
| [backend.md](backend.md) | The Go API and its background workers: packages, data, money rules, providers |
| [admin.md](admin.md) | The owner's admin panel |
| [website.md](website.md) | The public website, which is also a full web shop |
| `vesmo-app/docs/how-it-works.md` | The Android app (in its own repo) |
| [`deploy/README.md`](../../deploy/README.md) | Servers, CI/CD, rollback, logs |

## What Vesmo is

Vesmo sells one-time phone numbers for receiving SMS verification codes. A
customer who needs to verify an account on WhatsApp, Telegram or any of
hundreds of other apps picks the app and a country. Vesmo rents a number and
shows the code when it arrives. If no code arrives, the customer gets their
credits back.

- **Where the numbers come from:** [5SIM](https://5sim.net), a wholesale
  provider. Vesmo pays 5SIM in US dollars from a prepaid 5SIM balance.
- **What customers pay with:** vCredits (V), Vesmo's own unit. They buy
  vCredit packs with real money and spend vCredits on numbers.
- **How customers buy packs:**
  - with Korapay (card, bank transfer, mobile money) in their own currency
    where Korapay collects it, and in US dollars everywhere else;
  - with Google Play, in the Android app only.
- **How Vesmo earns:** the markup the owner adds on top of 5SIM's price. A
  top-up is the customer's money, not earnings, until it is spent on a number
  that is delivered.

## The four parts

| Part | Where | Stack | Runs as |
|---|---|---|---|
| **Backend**: API and background workers | `vesmo/backend` | Go 1.27, PostgreSQL (Neon) | One binary in the `vesmo-api` Docker container |
| **Admin panel** for the owner | `vesmo/admin` | Next.js 16, React 19, TanStack Query, Tailwind 4 | Static files at admin.vesmo.techfamz.com |
| **Website**: landing pages and web shop | `vesmo/landing` | Next.js 16, React 19, Tailwind 4 | Static files at vesmo.techfamz.com |
| **Android app** | the `vesmo-app` repo | Flutter, Riverpod, go_router | Google Play, package `com.techfamz.vesmo` |

The admin panel and the website are **static exports**: plain HTML, CSS and
JS that nginx serves. There is no Node.js server in production. Everything
dynamic comes from the backend's JSON API.

The parts share no code. The contract between them is the HTTP API:

- `/v1/...` is the customer API, used by the app and the website;
- `/admin/v1/...` is the admin API, used by the admin panel only.

## How they connect

```
 Android app ─────── https://api.vesmo.techfamz.com/v1 ──────┐
                                                             │
 Website (browser) ─ https://vesmo.techfamz.com/v1 ──────────┤  nginx on the VPS
                     (same site, proxied by nginx)           │
                                                             ▼
 Admin panel ─────── https://admin.vesmo.techfamz.com/admin/v1 ──► vesmo-api (Go, 127.0.0.1:8420)
                     (same site, proxied by nginx)                    │
                                                                      ├─► PostgreSQL (Neon)
                                                                      ├─► 5SIM: buy numbers, read SMS
                                                                      ├─► Korapay: checkouts, charge checks
                                                                      ├─► Google Play Developer API + Pub/Sub pushes
                                                                      ├─► Firebase Cloud Messaging (push)
                                                                      ├─► SMTP (verification codes, owner alerts)
                                                                      └─► open.er-api.com (daily exchange rates)
```

Rules that hold everywhere:

- **Only the backend holds money logic and talks to providers.** Two
  exceptions run on the customer's device: Korapay's checkout page and Google
  Play's purchase screen. Both only hand back a reference, and the backend
  confirms that reference with the provider before giving any credits.
- **Provider keys live in the database, encrypted** (AES-256-GCM). The owner
  sets them in the admin panel. The server's environment holds only three
  secrets: the database URL, the JWT signing secret and the key that
  decrypts the stored provider keys.
- **The website and admin panel call the API on their own site** (nginx
  proxies the path), so there is no CORS anywhere. The app calls
  `api.vesmo.techfamz.com` directly.
- **Money is always an integer**, never a float. See "Money units" below.

## Words we use

| Word | Meaning |
|---|---|
| vCredit (V) | The customer's unit. Whole numbers only. Shown as "1,240 vCredits". |
| Credit value | How many US dollars one vCredit is worth. The owner sets it in the admin panel (Pricing). Nothing is for sale until it is set. |
| Markup | The owner's margin on top of 5SIM's cost, in percent. One default, plus optional per-app overrides. |
| Service | An app or website a number is for (5SIM calls it a "product"), e.g. `whatsapp`. |
| Listing | One service in one country, with its vCredit price and stock. Rebuilt from 5SIM's price list every 10 minutes. |
| Order | One number bought for one service in one country. Statuses: `CREATED`, `ACTIVE`, `COMPLETED`, `REFUNDED`, `FAILED`. |
| Pack | A vCredit bundle sold for real money (e.g. 150 V). Has a US dollar price, optional fixed prices per currency, and an optional Google Play product ID. |
| Payment | One attempt to buy a pack, with Korapay or Google Play. |
| Ledger | The append-only list of every vCredit movement. A customer's balance is the sum of their ledger. |
| Alert | A problem the owner should see, e.g. a low 5SIM balance. Shown on the dashboard and emailed at most once a day per kind. |
| RTDN | Google Play's real-time developer notifications: Google pushes purchase events to our webhook. |
| Region | The country whose currency a customer pays in. The app guesses it from the SIM card; the customer can change it. |

## Money units

| Unit | Used for | Example |
|---|---|---|
| Credits (`money.Credits`) | vCredits | `150` |
| USD4 (`money.USD4`) | 5SIM costs, reports | `1234` = $0.1234 |
| USD6 | the credit value | `3667` = $0.003667 per vCredit |
| Minor units | prices in a currency | `700000` kobo = ₦7,000 |
| Micros | Google Play amounts | `4990000` = 4.99 in the buyer's currency |
| Basis points (bp) | percentages | `3000` = 30% |

The vCredit price of a listing is the 5SIM cost plus markup, divided by the
credit value, rounded up and never below the minimum price:

```
credits = ceil(5SIM cost in $ × (1 + markup) ÷ credit value)
```

The backend also works out the highest 5SIM cost a price still covers, and
sends that to 5SIM as `maxPrice` on every purchase, so a price rise at 5SIM
can never make Vesmo sell at a loss. The code is in
`backend/internal/pricing/pricing.go`.

## Running everything on your computer

1. **PostgreSQL 15 or newer.** Create a database for the app and another for
   tests.
2. **Backend** (`backend/README.md`): set `DATABASE_URL`, `JWT_SECRET` and
   `SETTINGS_ENCRYPTION_KEY`, then run `vesmo migrate`. Set prices with
   `vesmo settings set --credit-value-usd 0.003667 --markup-percent 30`.
   Create yourself an admin with `vesmo admin create`, then run
   `vesmo serve`. Without a 5SIM key, buying a number answers "temporarily
   unavailable". Without SMTP, email codes are printed in the log.
3. **Admin panel** (`admin/README.md`): `npm install`, then
   `VESMO_API=http://127.0.0.1:8080 npm run dev`. Add the 5SIM key and a
   pack from the panel.
4. **Website** (`landing/README.md`): `npm run dev` on port 3100. In the
   admin panel, set Settings → App sign-in → Website address to
   `http://localhost:3100`, or website sign-in is refused.
5. **App** (`vesmo-app/README.md`):
   `flutter run --dart-define=VESMO_API=http://10.0.2.2:8080` on the
   emulator.

To give a test account vCredits without paying:
`vesmo credits grant --email you@example.com --credits 1000 --reason test`.

## Branches, deploys and where decisions live

- Every push runs CI on the parts it changed. A push to `main` also deploys
  those parts to the VPS. Work happens on feature branches, which are merged
  into `main` when the owner asks.
- Each feature has a design (`docs/superpowers/specs/`) and a plan
  (`docs/superpowers/plans/`). Shorter "why we did it this way" notes are in
  `docs/*-decisions.md`. Read the design before changing a feature: it lists
  what must never happen (for example, crediting a payment twice).
- 5SIM's API, as Vesmo uses it: `docs/5sim-api-reference.md`.

## Not finished yet (December 2026)

- **Google Play billing** is built on the `play-billing` branch (backend and
  admin) and in the app. It goes live once the owner sets up products,
  a service account and purchase notifications in Play Console.
- **Customers paying Korapay's fee on top of the pack price** is designed
  (in the Google Play billing design) but not built yet.
- **The app has no Google sign-in or push notifications yet.** The backend
  already supports both (`POST /v1/auth/google`, `POST /v1/me/push-tokens`).
- **Several codes for one number:** the backend stores every SMS a number
  receives (`order_sms`), and keeps checking a number after its first code
  until it is finished or expires. Whether the app and website show all of
  them is still to be checked.
