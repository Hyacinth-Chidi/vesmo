# The main journeys, step by step

Each journey below follows one request from the customer's screen to the
database and the providers, and back. File paths are in the `vesmo` repo
unless they start with `vesmo-app/`. For the parts themselves, see
[backend.md](backend.md), [admin.md](admin.md), [website.md](website.md) and
`vesmo-app/docs/how-it-works.md`.

## 1. Creating an account and signing in

**Ways in:**
- Email and password: `POST /v1/auth/register`, then `POST /v1/auth/login`.
- Google: `POST /v1/auth/google`, with a Google ID token. The website has
  this; the app doesn't yet. The ID token's audience must be one of the
  `google-client-ids` secrets.

**Email check.** After registering, the backend emails a 6-digit code (valid
15 minutes). The customer enters it with `POST /v1/auth/verify-email`. A
customer can browse and buy numbers before verifying. Paying with Korapay
needs a verified email, because Korapay receipts go to it.

**Tokens** (`backend/internal/auth/tokens.go`):

| Token | Lasts | Where the client keeps it |
|---|---|---|
| Access token (JWT) | 15 minutes | In memory only, app and website |
| Refresh token | 60 days since last use in the app, 30 days on the website | App: Android secure storage. Website: an HttpOnly cookie, `vesmo_refresh`, that page scripts can't read |

- When the access token runs out, the client calls `POST /v1/auth/refresh`.
  That answers with a new access token **and a new refresh token**; the old
  refresh token stops working (rotation).
- The website marks its calls with the header `X-Vesmo-Client: web`. That is
  how the backend picks the 30-day lifetime and the cookie. Website refreshes
  are only accepted from the website address set in the admin panel.
- **Replayed refresh tokens:** if a refresh token that was already rotated
  comes back more than 30 seconds later, someone may have stolen it, so every
  session of that customer is signed out. Within 30 seconds it's almost
  always a lost answer or two requests racing, so only that one request
  fails.
- Forgotten password: `POST /v1/auth/forgot-password` emails a code, and
  `POST /v1/auth/reset-password` sets a new password and signs out every
  session.
- Sign-in, registration and code requests are rate-limited per IP address,
  and codes are limited per account per hour and per day.

## 2. Showing what's for sale

1. Every 10 minutes the **catalogue refresher**
   (`backend/internal/catalog/refresh.go`) downloads 5SIM's full price list
   and stores it: services, countries, and offers (each operator's price and
   stock).
2. It then **rebuilds the listings**: one row per service and country, with
   the vCredit price worked out from the cheapest operator in stock, the
   markup and the credit value (`catalog/rebuild.go`, `pricing/pricing.go`).
   Countries whose success rate is below the owner's minimum are left out.
3. The app and website read from those listings:
   - `GET /v1/catalog/services`: the apps, with search and a "popular"
     filter the owner controls;
   - `GET /v1/catalog/services/{slug}/countries`: countries and prices for
     one app;
   - `GET /v1/catalog/countries/{slug}/services`: apps for one country;
   - `GET /v1/logos/{slug}`: an app's logo, from bundled Simple Icons or
     one the owner uploaded.
4. The website's search-engine pages are built from
   `GET /v1/catalog/export` once a day (see [website.md](website.md)).

## 3. Buying a number

The customer taps an app, a country, then Buy. The client sends
`POST /v1/orders` with the service, the country, the price it showed, and a
random **idempotency key**. Retrying with the same key can never charge
twice: it returns the first order. The code is in
`backend/internal/orders/service.go`.

1. **Reserve** (one database transaction):
   - lock the customer's row, so one customer's purchases run one at a time;
   - check the customer isn't blocked and is under the limit of open
     numbers;
   - check the listing exists and its price still matches the price shown
     (if it changed, the answer is `price_changed`, with the new price);
   - create the order as `CREATED`;
   - take the credits with a `purchase` ledger entry. If the balance is too
     low, nothing is saved and the answer is "insufficient credits".
2. **Buy from 5SIM:** call 5SIM's buy endpoint with `maxPrice` set to the
   highest cost the customer's price covers. The call doesn't depend on the
   customer's connection: if they hang up, the purchase still finishes.
3. **Settle:**
   - **5SIM sold a number:** the order becomes `ACTIVE`, with the phone
     number and the expiry time 5SIM gives it.
   - **5SIM definitely didn't** (no numbers, price too high, bad request):
     the order becomes `FAILED` and the credits come back with a `refund`
     entry.
   - **It's unclear** (timeout, network error, 5xx): the order stays
     `CREATED`, with the credits held. It is **never** refunded on the spot,
     because 5SIM may have sold the number. The reconciler settles it within
     a few minutes (see step 6).

## 4. Receiving the code

1. Every 4 seconds the **order poller** (`orders/poller.go`) asks 5SIM about
   each `ACTIVE` order, and each `COMPLETED` order that isn't finished or
   expired yet.
2. Each new SMS is saved in `order_sms`, with the sender, the text and the
   code 5SIM extracted. A number can receive several messages, and each is
   kept.
3. The first SMS turns the order `COMPLETED`. Credits are now spent for good.
4. After the change is saved, the customer gets a **push notification**
   through Firebase Cloud Messaging, if a Firebase key is set and the device
   registered a push token. The notification never includes the code.
5. Meanwhile the app's number screen asks `GET /v1/orders/{id}` every 3
   seconds while it is open, and the website does the same.

## 5. Ending a number

| What happens | Call | Result |
|---|---|---|
| Customer cancels before a code arrives | `POST /v1/orders/{id}/cancel` | Cancelled at 5SIM, `REFUNDED`, credits back. The owner sets how many cancels a customer may make per hour. |
| Customer says the number was already used on that app | `POST /v1/orders/{id}/used` | Reported to 5SIM (ban), `REFUNDED`, credits back |
| Customer got the code and is done | `POST /v1/orders/{id}/done` | Finished at 5SIM; the order stays `COMPLETED` |
| Customer reports a problem with a code | `POST /v1/orders/{id}/problem` | Flagged for the owner's review queue in the admin panel |
| 5SIM cancels, times out or bans with no SMS | (poller) | `REFUNDED`, credits back |
| An order stays open long after it should have expired | (poller) | Flagged for review instead of guessed at |

Refunds are ledger entries of kind `refund`. A unique index allows at most
one refund per order, so a refund can never be paid twice.

## 6. The safety nets

`backend/internal/orders/reconcile.go` runs these on timers:

| Every | Job |
|---|---|
| 1 minute | **Recover** `CREATED` orders older than a minute: match each to the 5SIM order it bought and continue, or refund if 5SIM shows no matching purchase after 5 minutes. If several 5SIM orders could match, flag it for the owner instead of guessing. |
| 15 minutes | **Reconcile** with 5SIM's recent orders. Ones that match a Vesmo order are applied, catching anything the poller missed. Ones with no Vesmo order go to the admin panel's Review page. |
| 5 minutes | **5SIM balance:** raise an alert when it's below the owner's threshold. |
| 24 hours | **Ledger check:** every customer's balance must equal the sum of their ledger entries. |

**Alerts** (`backend/internal/notify/alerts.go`) show on the admin dashboard
and are emailed to the owner's alert address, at most once a day per kind of
problem. They close when the problem goes away (for example, the 5SIM
balance is topped up) or when the owner resolves them.

## 7. Buying vCredits with Korapay

1. The customer picks a pack. The client asks `GET /v1/packs?country=XX` for
   prices in the customer's currency (see "Prices in each currency" in
   [backend.md](backend.md)).
2. `POST /v1/payments/korapay` with the pack, the currency and the price
   shown. The backend:
   - checks the email is verified and the account isn't blocked;
   - saves a `pending` payment with a unique reference;
   - asks Korapay to start a checkout for that amount and reference.
3. The customer pays on Korapay's page:
   - **app:** inside the app, in a web view sheet;
   - **website:** in Korapay's pop-up, on the same page.
4. Korapay calls `POST /v1/webhooks/korapay`. The backend checks the
   webhook's signature, then **asks Korapay itself** about the charge. It
   never trusts the webhook's body alone. Only a successful charge for the
   right amount is credited.
5. **Crediting** is one transaction: the payment becomes `succeeded` and a
   `topup` ledger entry adds the pack's credits. A unique index allows one
   top-up per payment, so a repeated webhook can't credit twice.
6. The client calls `POST /v1/payments/{id}/check` when the checkout closes.
   That asks Korapay too, so the customer sees the result at once even if the
   webhook is late.
7. Every 5 minutes a sweeper re-checks payments still pending, in case both
   the webhook and the client's check were lost.

## 8. Buying vCredits with Google Play (app only)

The design is `docs/superpowers/specs/2026-12-17-google-play-billing-design.md`.

1. Packs with a Google Play product ID show a Google Play option in the
   app's "Pay with" sheet. Google shows its own price in the buyer's Play
   currency. The price itself is set in Play Console, not in Vesmo.
2. The app starts the purchase with `obfuscatedAccountId` set to the
   customer's public ID. This ties the purchase to one Vesmo account.
3. When Google confirms, the app sends the product ID and purchase token to
   `POST /v1/payments/play`. The backend:
   - asks the Google Play Developer API whether the purchase is real and
     paid, and checks it belongs to this customer;
   - credits the pack once (same `topup` rule as Korapay);
   - then tells Google the purchase was used ("consumed"), so the pack can
     be bought again. A worker retries any unconsumed purchase every 5
     minutes.
4. If the app closes mid-purchase, it finds the unfinished purchase on the
   next start or wallet visit and sends it again. Sending it again is safe.
5. Google also pushes purchase events to `POST /v1/webhooks/play` (RTDN,
   through Pub/Sub; the push's signed token is checked).
6. Every 6 hours the backend asks Google for **refunded or voided**
   purchases and takes the credits back with a `reversal` entry.
7. For reports, the backend fetches from Google's Orders API what the buyer
   really paid, the tax, and Vesmo's payout.

## 9. Help and support

- Customers open a conversation (`POST /v1/support/threads`), pick a topic,
  and can attach one of their orders.
- The owner answers from the admin panel's Support page.
- `GET /v1/me` returns `support_unread`, the number of replies the customer
  hasn't read. The app and website show it as a red dot.
- Opening a conversation marks its replies as read.

## 10. Deleting an account

`POST /v1/me/delete`, confirmed with the password (or the email, for
Google-only accounts):

- refused while the customer has a number open;
- otherwise, in one transaction: the email, name, password and Google ID
  are erased; sessions, email codes, push tokens and received SMS are
  deleted; any remaining balance is written off with a `forfeit` ledger
  entry;
- the customer row itself stays, anonymised, because payments and the ledger
  point to it.

The public page `/delete-account/` explains this for Google Play's data
safety form.

## 11. What the owner can do to an order, payment or customer

All of these go through the admin API, and each one is written to the audit
log with the admin who did it:

| Action | Call |
|---|---|
| Ask 5SIM again about an order | `POST /admin/v1/orders/{id}/recheck` |
| Refund an order by hand | `POST /admin/v1/orders/{id}/refund` |
| Close a review item | `POST /admin/v1/orders/{id}/resolve`, `POST /admin/v1/reconcile/{id}/resolve` |
| Re-check a payment with the provider | `POST /admin/v1/payments/{id}/recheck` |
| Reverse a payment (takes its credits back) | `POST /admin/v1/payments/{id}/reverse` |
| Add or remove credits, with a reason | `POST /admin/v1/users/{id}/adjust` |
| Block or unblock a customer | `POST /admin/v1/users/{id}/block`, `…/unblock` |
