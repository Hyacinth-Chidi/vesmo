# Vesmo: design

**Date:** 2026-12-08
**Status:** draft for owner approval
**App name:** Vesmo (Play Store title: "Vesmo – Virtual SMS Numbers")
**Domain:** a subdomain of the owner's existing domain **techfamz.com** (owner, 2026-12-09; replaces virtualsms.app). Hostnames confirmed by the owner on 2026-12-09: `vesmo.techfamz.com`, `api.vesmo.techfamz.com`, `admin.vesmo.techfamz.com`.
**Companion reference:** [docs/5sim-api-reference.md](../../5sim-api-reference.md). Exact 5SIM endpoints, fields, statuses, errors and limits, plus what the live API returned on 2026-12-08.

Items marked **(call)** are decisions made during design that the owner did not state directly. The owner can overturn any of them.

---

## 1. What this is and why

Vesmo is an Android app where a customer picks a service (WhatsApp, Telegram, Google, ...) and a country. They get a temporary phone number, and they see the verification code that service sends to it. The numbers come from **5SIM** (5sim.net), bought through 5SIM's API with the owner's single 5SIM account.

**Why customers use Vesmo instead of 5SIM directly:** they pay locally, in naira, through Korapay (card or bank transfer). Paying 5SIM directly is awkward for them. Local payment methods for other countries come later. The owner's profit is the markup between 5SIM's dollar cost and the price customers pay.

## 2. Goals, non-goals, anti-goals

### Goals (version 1)
- Customers can browse services, countries and prices **without an account**. Sign-in is required only when they tap Buy.
- **One-time activation numbers only.** The customer receives a code within the number's lifetime (20 minutes on real 5SIM), or gets their credits back automatically.
- Customers buy **credit packs** (for example 500 credits for ₦3,000, with discounts on bigger packs). There are **two payment options in the app: Korapay (card or bank transfer, listed first) and Google Play billing** (owner). Inside the app, customers see credits, never a naira balance.
- The owner runs everything from an admin panel: prices, packs, orders, customers, money, and the 5SIM balance.
- It runs on the owner's existing VPS alongside other projects with a **small memory footprint**.

### Non-goals (version 1)
- Rented/long-term ("hosting") numbers, number re-use, voice calls, call forwarding.
- An iOS app (Flutter keeps it possible later).
- Withdrawing credits as cash.
- Referral programme (the ledger supports bonus credits, so this is easy to add later).
- More than one customer currency (NGN only in v1; the data model must allow more later).
- Multiple languages.

### Anti-goals (failures even if everything "works")
- **A customer loses credits on a number that never delivered a code.** Refunds must be automatic and reliable, including after server restarts.
- **The owner loses money on an order** because a sale was priced below 5SIM's cost.
- **The 5SIM API key leaks.** It lives only on the server, stored encrypted in the database (§12). It never reaches the app, and the admin panel only ever shows it masked.
- **One customer (or a bug) drains the 5SIM balance** or wrecks the 5SIM account rating.
- **Waiting for the code feels confusing or slow.** This is the moment the product exists for.

## 3. Constraints

- **5SIM behaviour** (details in the reference doc):
  - There are no webhooks, so we must poll for the SMS.
  - Activation orders expire after **20 minutes** on real 5SIM (Phase 0; the docs say 15). Always use 5SIM's `expires`.
  - Limit: 100 requests/second per API key. Hitting a limit 5 times in 10 minutes gets the account blocked for 10 minutes, which would freeze every customer at once.
  - The full price list is about 10 MB.
  - Delivery success rates are often low (WhatsApp USA was 6–35%), so **refunds are a main path, not an edge case**.
  - Prices appear to be USD with 4 decimals.
  - Operator names (`virtual34`) mean nothing to customers.
  - Too many cancellations can lower the account "rating", after which 5SIM refuses purchases (`not enough rating`).
- **One 5SIM account** serves every customer. Its balance must be pre-funded by the owner.
- **The VPS is shared** with other projects. nginx currently owns ports 80/443 (see §12).
- **Google Play payments:** the owner checked Play Console and outside payments are accepted for this app. The app uses Google's **billing choice programme**, which requires:
  - offering **Google Play Billing alongside** the outside method (Korapay)
  - paying Google's **service fee on all purchases**, including Korapay ones (rate depends on the programme terms shown in Play Console)
  - integrating Google's **billing choice APIs**, which show Google's one-time info screen, handle parental controls and **report outside transactions** to Google
  Source: Google's June 2026 announcement. Exact fee rates and reporting steps must be taken from the programme terms and API docs in Play Console at build time.
- **Korapay:** bank transfer pay-ins use a temporary virtual account per transaction. The minimum is ₦100. Webhooks are signed (`Kora-Signature`), and Korapay advises re-checking each payment through its transaction query API before fulfilling it.

## 4. Approaches considered

### 4a. System shape: owner picked **A**

| | Approach | Trade-off |
|---|---|---|
| **A ✅** | **One Go binary** (app API, admin API, price refresher, order poller, Korapay webhook), PostgreSQL, and the **Next.js admin as a static export** (no Node process). | Least memory, one thing to deploy. The admin can't use Next.js server features, which it doesn't need. Restarts are safe because all state is in the database. |
| B | Same Go binary, but Next.js admin running as its own Node server. | Adds roughly 150–300 MB RAM, running 24/7, for server rendering a private admin panel doesn't need. |
| C | Separate Go processes (API, poller, payments) plus a Redis queue. | Built for multi-server scale. More processes and memory now. A can be split this way later. |

### 4b. Customer money: owner picked **credits**

| | Approach | Trade-off |
|---|---|---|
| Naira wallet | Customers see a naira balance. | Simple to understand. But the owner is exposed when the naira weakens after a top-up, and every future country needs its own currency logic. |
| **Credits ✅** | Customers buy credit packs. Every service is priced in credits. | Protects the owner from exchange-rate swings (reprice in credits), makes promotions easy, works the same in every future country. Needs a careful pricing rule (§7) so discounted packs stay profitable. |

### 4c. Product scope: owner picked **one-time activations only** for v1
Rentals add an inbox, renewals and long-lived tracking. They are deferred to v2.

### 4d. Technology (owner's decisions)
- **Go** for the API, chosen for low memory on the shared VPS.
- **Flutter** for the Android app.
- **Next.js** for the admin panel, as a static export per 4a.
- **nginx** as the web server, the same one already on the VPS (owner, final). Details at deployment (§12).
- **PostgreSQL (call):** money needs real transactions and row locks. If Postgres already runs on the VPS, add a database to it rather than running a second server.

## 5. System overview

```
Flutter app (Vesmo) ─┐
                     ├──HTTPS──▶ nginx ──▶ Go binary ──▶ 5SIM API (one account, key on server only)
Admin (static files) ┘                      │   ├──▶ Korapay API          ◀── Korapay webhooks
                                            │   ├──▶ Google Play Developer API ◀── Play purchase notifications
                                            │   └──▶ Firebase Cloud Messaging (push)
                                            ▼
                                        PostgreSQL
```

Hostnames **(owner-confirmed 2026-12-09):**
- `api.vesmo.techfamz.com`: the Go API
- `admin.vesmo.techfamz.com`: the static admin panel, served by nginx; nginx also proxies `/admin/v1/` on this host to the Go binary, so the admin API is same-origin
- `vesmo.techfamz.com`: a simple landing page with a Play Store link, terms and privacy (required by Google Play)

Inside the Go binary there are five long-running parts:
1. **HTTP API:** public catalogue, customer endpoints, admin endpoints, Korapay webhook.
2. **Price refresher:** keeps the catalogue current (§6).
3. **Order poller:** watches every open order with 5SIM (§8).
4. **Reconciler:** periodically cross-checks our records against 5SIM's order history and balance (§8.6), and against pending payments (§10).
5. **Alerter:** warns the owner when the 5SIM balance is low or something doesn't add up.

## 6. Catalogue (services, countries, prices)

- Source: `GET /v1/guest/prices` (all, ~10 MB) and `GET /v1/guest/countries`. Both are public, no key.
- **Refresh every 10 minutes (call).** Decode the 10 MB response as a stream, not all into memory at once, to keep memory low. Upsert raw offers into an `offers` table: country, product, operator, cost (integer, units of $0.0001), count, rates.
- **The full 5SIM catalogue is offered (owner):** every service (platform or site) and every country 5SIM lists. Browsing works like 5SIM's: **search for the platform or site first, then pick the country.**
- The app **never** downloads 5SIM data. The Go API serves small, pre-computed lists:
  - popular services (an admin-curated list, initially WhatsApp, Telegram, Google, Facebook, Instagram, TikTok, OpenAI, X)
  - search across all ~1,390 services
  - for one service: the countries offering it, with **price in credits**, **success rate** and an in-stock flag, plus a **country search box**
- **One offer per service and country (call).** Customers don't choose operators. The displayed price comes from the operator 5SIM would sell at for `operator=any` within our cost limit. The displayed success rate is the best available among in-stock operators at that price. The builder decides the exact choice, as long as we never show a price that doesn't cover the cost (§7).
- **Out of stock is shown, not hidden (call, following "everything 5SIM offers").**
  - A country whose operators all have zero stock right now appears **at the end of the list, marked "Out of stock"**, with its price.
  - It **cannot be bought**: the server refuses without charging and without calling 5SIM.
  - A service with no stock anywhere still appears in search, also marked out of stock.
- **Admin-set minimum success rate (call):** offers below it are hidden. Default 0, so nothing is hidden until the owner decides.
- Service display names and icons: 5SIM gives only slugs (`whatsapp`). Ship a curated name and icon map for popular services; others show a cleaned-up slug.

## 7. Pricing: dollars to credits

Admin-controlled settings:
- **Exchange rate**, ₦ per $1. Entered manually **(call)**, with history kept. Automatic rate fetching can come later.
- **Default markup %**, plus **per-service overrides**.
- **Minimum price** in credits **(call)**, so tiny 5SIM prices don't round to near zero.
- **Credit packs:** credits, price in ₦, active flag, optional badge such as "Best value".

**Price rule:**

```
credits = ceil( cost_usd × fx_rate × (1 + markup) / base_naira_per_credit )
          then at least the minimum price
```

- `base_naira_per_credit` is the **credit value for pricing**, an admin setting **(call)**.
  - It does **not** change by itself when packs are added, edited or switched off. Credits customers already hold never become worth more than prices assume.
  - The admin panel **warns when any active pack sells credits below this value**, because that pack would lose money on some orders. Set it at or below the biggest-discount pack.
  - Raising it later is allowed, with a warning showing how many credits customers hold that were bought cheaper.
  - Bonus credits (₦0 paid) are counted as a marketing cost, not priced separately.
- **Fees must be covered by the markup:** Korapay's fee, plus **Google's service fee, which applies to Korapay purchases too** (§3). The admin dashboard shows margin after all fees.
- **Google Play Billing purchases carry Google's extra billing fee.** That's why packs have **a separate ₦ price per payment method** (§10). The Play price is set higher so a Play-bought credit nets at least the credit value for pricing. The admin panel warns when it doesn't.
- **Price protection at purchase:**
  - The Go server works out the **maximum dollar cost** the customer's credit price covers.
  - It passes that cost as `maxPrice` on the 5SIM buy call with `operator=any` (5SIM honours `maxPrice` only with `any`).
  - If 5SIM can't sell within that cost, the purchase fails cleanly and the customer is refunded at once. Phase 0 must confirm `maxPrice` behaves this way (§13).
- Prices recompute automatically whenever 5SIM prices, the rate, markups or packs change.
- **The price shown is the price charged.** The app sends the credit price it displayed. If the server's current price is higher, the buy is rejected with "price changed" and the new price is shown. The customer is never silently charged more.

## 8. Orders

### 8.1 Lifecycle

```
          buy request
              │  (credits debited, same DB transaction as order row)
              ▼
         ┌─────────┐   5SIM buy error      ┌────────┐
         │ CREATED │ ────────────────────▶ │ FAILED │  (credits refunded)
         └────┬────┘                       └────────┘
              │ 5SIM returns number
              ▼
         ┌─────────┐   code arrives        ┌───────────┐
         │ ACTIVE  │ ────────────────────▶ │ COMPLETED │  (credits kept)
         └────┬────┘                       └───────────┘
              │ customer cancels / timeout at expiry / number already used (ban)
              ▼
         ┌──────────┐
         │ REFUNDED │  (credits refunded)
         └──────────┘
```

Mapping from 5SIM statuses:

| 5SIM status | Our status |
|---|---|
| `PENDING`, `RECEIVED` (no SMS yet) | ACTIVE |
| Any SMS (with or without an extracted code, see §8.3) | COMPLETED |
| `FINISHED` | COMPLETED |
| `CANCELED` or `TIMEOUT` without SMS | REFUNDED |
| `BANNED` | REFUNDED |

Whether 5SIM refunds *us* for bans is confirmed in Phase 0. The customer is refunded regardless.

### 8.2 Buying
1. The app sends `service`, `country`, the credit price it displayed, and an **idempotency key**. A double-tap or network retry must never buy twice.
2. In one DB transaction:
   - check the price
   - check the customer has fewer than **3 active orders (call, approved)**
   - check the balance is enough
   - insert the order as CREATED
   - insert the ledger debit
3. Call 5SIM `buy/activation/{country}/any/{product}?maxPrice=...`.
4. **Success:** store the 5SIM order id, phone, real cost and expiry, and set ACTIVE.
   **Failure:** set FAILED and insert the refund.
   - `no free phones`: "No numbers available right now, try another country."
   - `not enough user balance` (the *owner's* 5SIM account): a generic "temporarily unavailable" to the customer, plus an **urgent alert to the owner**.
   - Rating, server and other errors: generic message plus an alert.
5. **If the server crashes between steps 2 and 4:** on startup, any CREATED order older than about 1 minute is checked against 5SIM order history (§8.6). We either adopt the 5SIM order or fail and refund ours.

### 8.3 Watching for the code (poller)
- One background worker. It loads all ACTIVE orders from the DB on startup, so restarts are safe.
- **It checks each order about every 4 seconds (call)** with `GET /v1/user/check/{id}`.
- All 5SIM calls go through **one shared rate limiter (call: 20 requests/second)**, well under 5SIM's 100. On a 429 or 503 response it backs off with exponential delay.
- Phase 0 tests whether `GET /v1/user/orders?category=activation` can check many orders in one call, which would scale better.
- **When the first SMS arrives** (whether or not 5SIM extracted a `code`):
  - store the SMS (sender, full text, code)
  - set COMPLETED
  - send a **push notification** with the code, or the start of the text if there is no code
  - the order is now charged
- **An SMS without an extracted code counts as delivered (call).**
  - 5SIM refuses cancel and ban once any SMS has arrived, so the owner has paid for it.
  - The app always shows the **full SMS text** next to the code, so customers can read codes 5SIM's extraction missed.
  - If the message clearly isn't the code (spam, or a message meant for someone else), the customer taps **"Report a problem"**. The order goes to a review queue in admin, where the owner can refund by hand.
  - There is never an automatic refund once any SMS has arrived.
- **After the first code:** the order stays watchable until 5SIM's expiry, so a second SMS (for example a resent code) still shows up at no extra cost **(call)**. At expiry, or when the customer taps Done, call 5SIM `finish`.
- **At expiry:** the poller re-checks once 5SIM's `expires` time has passed. No SMS means REFUNDED. If 5SIM still says RECEIVED a couple of minutes past expiry, keep checking for a while longer. If it stays stuck, flag it for the owner. Never refund twice or leave an order hanging (§8.6).

### 8.4 Customer actions on an ACTIVE order
- **Cancel:** only while no SMS has arrived. Call 5SIM `cancel`, then REFUNDED.
  - 5SIM may require a minimum wait before cancelling; Phase 0 tells us. If so, the button stays disabled with a countdown.
  - **Repeated quick cancellations (call):** a soft per-customer limit, for example a cool-down after 5 cancels in an hour. This protects the account rating. The owner can tune it in admin.
- **"Number already used":** the customer reports the service said the number is taken. Call 5SIM `ban`, then REFUNDED.
- **Done:** after a code arrives. Call 5SIM `finish`.

### 8.5 Order record
Each order stores:
- customer, service, country
- credits charged, **5SIM cost (USD, 4 decimals)**, the exchange rate and the credit value used
  (so the owner sees an **estimated** profit per order, valuing credits at the credit value for pricing.
  Exact cash figures are the dashboard totals in §11.3. The ledger does not track which purchased batch each credit came from.)
- 5SIM order id, phone number, operator, expiry, all SMS received
- full status history with timestamps

### 8.6 Reconciliation (safety net)
- **Every 15 minutes (call):** compare our recent orders with `GET /v1/user/orders?category=activation`. Settle any mismatch (crash recovery, missed updates) and list anything unresolved in the admin panel.
- **Every 5 minutes:** read `GET /v1/user/profile` for the 5SIM balance. Alert below an admin-set threshold.
- **Daily:** check that every customer's cached balance equals the sum of their ledger entries (§9).

## 9. Wallet and ledger

- **The ledger is the source of truth.** It is append-only and never edited. A customer's balance is the sum of their entries.
- A cached `balance` column on the user is updated **in the same transaction** as each ledger insert. This makes it fast to read and safe from double-spending.
  - Purchases are only allowed when the balance covers the price, so normal use never goes below zero.
  - **The only way below zero is a `reversal`.** A payment refunded or charged back after its credits were spent leaves a negative balance. That account cannot buy until it is back above zero, and it is flagged in admin.
- Amounts are **integer credits**. Real money elsewhere is integers too: ₦ in **kobo**, USD in **$0.0001 units**. No floats anywhere in the money path.

| Entry kind | Sign | Links to |
|---|---|---|
| `topup` | + | payment |
| `bonus` | + | promotion / admin note (counted separately from paid credits in reports) |
| `purchase` | − | order |
| `refund` | + | order |
| `reversal` | − | payment that was refunded, voided or charged back (Google Play voided purchase, Korapay chargeback) |
| `adjustment` | ± | admin user + required reason |

- Database rules enforce: **each order has exactly one `purchase` and at most one `refund`**, and each payment gives at most one `topup` and at most one `reversal`. This makes double refunds and double credits impossible even if code runs twice.
- **Credits don't expire** in v1 **(call, approved)**.

## 10. Payments

- **Two providers at launch: Korapay (listed first) and Google Play Billing (owner).**
  - **Build order (call):** Korapay first, Google Play Billing second. **Both must be live before the app is published**, because Google's billing choice programme requires Play Billing to be offered alongside Korapay (§3).
- **Payment providers sit behind one interface**, so a country's local method can be added later without touching orders or the ledger:
  - start a payment
  - handle the webhook
  - verify the payment
- **Korapay (v1)** uses Korapay's hosted checkout, which offers card and bank transfer (a temporary virtual account per payment). It needs the customer's name and email.
- **Flow:**
  1. The customer picks a pack.
  2. The Go server creates a `payment` row (pending) and gets a Korapay checkout with our reference.
  3. The app opens the checkout.
  4. Korapay sends the webhook. We **verify the signature**, then **re-query the transaction from Korapay**, and only then credit.
  5. Crediting is idempotent on the payment reference.
- **Amount mismatch** (Korapay reports underpayments and overpayments) **(call)**:
  - **at or above the pack price:** the pack's credits, **plus** any extra at the **standard rate** (the ₦-per-credit of the smallest pack), rounded down
  - **below the pack price:** the whole amount at the standard rate, rounded down
- **Pending payments** that never complete are expired after a while. A periodic check of pending payments against Korapay catches any missed webhooks.
- **Google's billing choice flow (Korapay purchases inside the app):**
  - The app integrates Google's billing choice APIs (Play Billing Library). Google shows its one-time information screen.
  - Each Korapay purchase is **reported to Google** as the programme requires, and Google's service fee is owed on it.
  - The builder takes the exact API calls, reporting deadline and fee rate from Google's current programme docs and Play Console terms. Check that the Flutter in-app-purchase plugin supports billing choice; if not, use a small native Android bridge.
  - Reporting status is stored per payment, and unreported Korapay purchases show up in admin.
- **Google Play Billing:**
  - Each credit pack is a **consumable in-app product** in Play Console, priced in ₦ there. Prices are higher than the Korapay price to cover Google's fees (§7).
  - **Flow:**
    1. The app buys through Play.
    2. The app sends the purchase token to the Go server.
    3. The server **verifies it with the Google Play Developer API**.
    4. The server credits the `topup`, idempotent on the purchase token.
    5. The server **consumes** the purchase, so the pack can be bought again.
  - **Google's real-time purchase notifications** (Pub/Sub) are received by the Go server.
    - Purchases that never reached our server are recovered and credited.
    - Voided or refunded purchases create a `reversal` (§9).
- **Korapay checkout opens in an in-app web view or the external browser (call; builder picks whichever Korapay supports best).**

## 11. Accounts, the app and the admin panel

### 11.1 Customer accounts
- **Guests can browse everything.** Signing in is required only to buy or top up **(owner)**.
- Sign-in methods **(call, approved):** **email + password** (email verified before first top-up) and **Sign in with Google**.
  - Google sign-in is accepted only when Google reports the email as verified. An unverified Google email never creates or links an account.
  - Linking Google to an existing account whose email was never verified clears that account's password and signs out its sessions. This protects against someone pre-registering a victim's email.
- Tokens: short-lived access token plus refresh token. Passwords hashed with a modern algorithm (argon2id or bcrypt).
- Push notifications via **Firebase Cloud Messaging** (Firebase is also needed for Google sign-in).
- An email provider is needed for verification and password reset (§15).

### 11.2 Flutter app: screens
1. **Home:** search bar for platforms and sites across the whole 5SIM catalogue, a popular services grid, and a balance chip (or "Sign in").
2. **Service:** country list with a **country search box**, price in credits, success %, in stock.
   - Sortable by success or price; default sort is by success **(call)**.
   - Out-of-stock countries are listed last, greyed out, with Buy disabled.
3. **Confirm:** "WhatsApp · United Kingdom · 302 credits". The sign-in gate appears here for guests. If the balance is too low, it links to Buy credits.
4. **Active number (the key screen):**
   - big phone number with a copy button
   - countdown to the number's `expires_at` (20 minutes on real 5SIM)
   - "Waiting for SMS..." state
   - **code appears large with a copy button**
   - buttons: Cancel (before code), Number already used, Done (after code)
   - works when reopened from a push notification or the orders list
5. **Orders:** active orders first, then history with status and code.
6. **Wallet:** balance, credit packs (with discount badges), credit history from the ledger. After a pack is picked, the payment choice shows **Korapay first, then Google Play**, each with its own ₦ price. Google's billing choice screen is shown wherever its programme requires.
7. **Account:** sign in/out, support contact, terms and privacy.

Visual design is left for a later design pass with the owner.

### 11.3 Admin panel (Next.js static export)
- **Dashboard:**
  - 5SIM balance, with a low-balance warning
  - **cash in** (₦ actually received through payment providers, after fees) and **cash out** (dollars spent at 5SIM, converted at the exchange rate). These are the exact money figures.
  - estimated profit per order and per service
  - credits held by customers (what the owner still owes in service)
  - active orders, success rate, alerts, review queue (§8.3)
- **Pricing:** exchange rate (with history), default markup, per-service markups, minimum price, minimum success rate, popular services list.
- **Credit packs:** create, edit, reorder, deactivate. Each pack has a Korapay ₦ price and a Google Play product ID and price. A warning shows if either nets less than the credit value for pricing after fees.
- **Orders:** search and filter. The detail view shows the timeline, SMS, raw 5SIM data, and manual retry or refund (with reason).
- **Customers:** search, detail, ledger, manual credit adjustment (reason required), block or unblock.
- **Payments:** Korapay and Google Play payments, their statuses, mismatches, reversals, and Korapay purchases not yet reported to Google.
- **Reconciliation:** unresolved items from §8.6.
- **System settings (owner):** the **5SIM API key** is entered and replaced here, not in a server file.
  - It is shown masked (last 4 characters only), with a "Test connection" button that reads the 5SIM balance.
  - **Korapay keys and Google Play credentials are managed the same way (call).**
  - Changes take effect within about 30 seconds without a restart, and every change is audit-logged.
- **Admin users:** separate admin accounts with **two-factor login (call)**. Every admin action goes to an audit log.

## 12. Deployment

- **Go binary** as a systemd service with a memory limit. **PostgreSQL**: reuse an existing server if present, otherwise a lean install. **Nightly `pg_dump` backups** copied off the VPS **(call)**.
- **nginx** (already on the VPS) serves this project too (owner). It reverse-proxies `api.vesmo.techfamz.com` to the Go binary and serves the static admin and landing page.
  - `.app` domains require HTTPS, so certificates are needed for every hostname (e.g. Let's Encrypt via certbot).
  - Details are settled at deployment time.
- **Provider keys are database-managed (owner).**
  - **Every external service credential is a system setting** stored in the database and set from the admin panel (§11.3), so it can be changed without touching the server (owner). That covers:
    - the 5SIM API key
    - Korapay keys
    - Google Play and Firebase credentials
    - the Google sign-in client IDs
    - the email (SMTP) server login
  - They are encrypted with AES-256-GCM before storage, so a database backup or leak does not expose them.
  - **If no 5SIM key is set yet:** the catalogue still works, because 5SIM's price list is public. Buying is refused with "temporarily unavailable" and the owner is alerted.
- **Only three values stay in the server's environment**, because the server needs them before it can read the database:
  - the database address
  - the sign-in token secret
  - the **settings encryption key**, which unlocks the stored provider keys
  These sit in a file readable only by the service, never in the repo, the app or the admin bundle.
- Logs: structured. A health endpoint is used for uptime checks.

## 13. Phase 0: test 5SIM's money behaviour first

Before the money code is written, run a throwaway test with the owner's real 5SIM key and about $1 balance:
1. Confirm the **currency** of `cost`, `price` and `balance`.
2. Buy one cheap number. Record the balance and `frozen_balance` **before, during and after**.
3. **Cancel** it. When, and how much, is refunded? Is there a minimum wait before cancel is allowed?
4. Let one **time out**. Is it refunded automatically?
5. **Ban** one (if practical). Is it refunded?
6. Check that **`maxPrice` with `operator=any`** refuses to sell above the limit.
7. Check whether `GET /v1/user/orders` returns live SMS for open orders, which would let one call check many orders.
8. Note any **rating** change after cancels.

The results update the reference doc. If they contradict §8 or §9, the design is revised before building continues.

## 14. Risks and open items

| Risk | Impact | Owner action / mitigation |
|---|---|---|
| Google billing choice programme terms: fee rate, reporting rules, enrolment for this app | Fees higher than priced in; app rejected if reporting or info screen is missing | Owner confirmed Play Console accepts outside payments. **Owner enrols the app in the programme and notes the fee rate for Nigeria** before Play Billing work starts. Builder follows the current programme API docs (§10). |
| Korapay may treat this business category as restricted | Payments blocked | **Owner confirms with Korapay** during merchant onboarding. The provider interface makes switching possible. |
| 5SIM terms on reselling unknown | Account closure | **Owner checks 5SIM terms / asks support.** Ask about partner or referral pricing too. |
| 5SIM account rating falls from customer cancels | All purchases refused | Cancel limits (§8.4), alerting on `not enough rating`. |
| 5SIM's API becomes unusable for us (blocked, terms, closure) | No numbers to sell | The number supplier sits behind one interface in the backend (the orders code never calls 5SIM directly), so another provider can be plugged in. **The owner's rule: alternatives must be direct number providers, not other resellers.** |
| 5SIM balance runs out | All purchases fail | Low-balance alerts, urgent alert on first `not enough user balance`. |
| Naira weakens sharply | Margin shrinks | Owner updates exchange rate in admin; prices recompute. |
| Abuse (stolen cards, fraud accounts) | Chargebacks | Email verification, order limits, admin block. More controls if needed. |

## 15. Left to the builder

- Go packages, project layout, migration tool, HTTP router; Flutter state management and packages; admin UI library.
- Exact refresh, poll and limiter numbers within the stated bounds. These are tunable settings.
- The exact rule for choosing the displayed success rate per service and country (§6).
- Email provider for verification and reset (any transactional provider, or SMTP).
- Alert channel for the owner (email at minimum; a Telegram bot is a nice addition).
- Landing page content and styling for vesmo.techfamz.com (minimal: app link, terms, privacy).
- Service icon set.

## 16. Calls made in this design (please check)

- PostgreSQL as the database (reuse the existing one if present).
- Hostnames: `api.`, `admin.`, and a landing page on `vesmo.techfamz.com` (subdomains of the owner's techfamz.com).
- Catalogue refresh every 10 min with stream decoding; poll every ~4 s; 20 req/s shared limiter.
- One offer per service and country, chosen automatically, bought with `operator=any` + `maxPrice`.
- Minimum price and minimum-success-rate settings.
- The price shown is the price charged ("price changed" instead of silent increases).
- Order stays watchable after the first code until expiry; second SMS free.
- Soft cancel limit per customer.
- Credit value for pricing is an admin setting that never moves by itself; warning when a pack sells below it. Profit per order is an estimate; dashboard cash in/out is exact.
- Any SMS counts as delivered; full SMS text always shown; "Report a problem" goes to an admin review queue, with no automatic refund after an SMS.
- Overpayment: pack credits plus the extra at the standard rate; underpayment: whole amount at the standard rate.
- Payments: Korapay built first, Google Play Billing second, both live before the app is published. Each pack has a separate price per payment method. Google voids and chargebacks create a `reversal` that can make a balance negative (that account is blocked from buying until it's back above zero).
- Email verification before first top-up.
- Admin two-factor login and audit log; nightly off-VPS backups.
