# 5SIM API: reference notes

Researched 2026-12-08 from 5SIM's official docs (https://5sim.net/docs, read through the Context7 docs index, because 5sim.net blocks automated fetches).
Items marked **UNVERIFIED** need a real test against our account before we rely on them.

## Basics

- Base URL: `https://5sim.net/v1`
- Auth: `Authorization: Bearer <API_KEY>` and `Accept: application/json`
- Get the key from the 5SIM dashboard. Use the **"5sim protocol"** key, not the deprecated "API1 protocol" key.
- Almost every endpoint is a **GET**, including buy, cancel and finish.
- `/v1/guest/*` endpoints need **no key** (public catalogue and prices).
- `/v1/user/*` endpoints need the key and act on **our** 5SIM balance.
- `/v1/vendor/*` endpoints are for 5SIM's number suppliers ("vendors"). We don't need them.

## Catalogue (public, no key)

| Purpose | Endpoint |
|---|---|
| Countries list | `GET /v1/guest/countries` |
| Products (services) for a country/operator, with price and quantity | `GET /v1/guest/products/{country}/{operator}` (`any` allowed) |
| All prices | `GET /v1/guest/prices` (very large) |
| Prices for one country | `GET /v1/guest/prices?country=england` |
| Prices for one product | `GET /v1/guest/prices?product=telegram` |
| Price for one country and product | `GET /v1/guest/prices?country=england&product=telegram` |

Price shape: `{ country: { product: { operator: { cost, count, rate } } } }`
- `cost`: price per number
- `count`: how many numbers are available right now
- `rate`: delivery success %. It is left out if below 20% or too few orders. **Useful for showing quality.**

`products` shape: `{ "telegram": { "Category": "activation", "Qty": 133, "Price": 21 } }`

**Currency: UNVERIFIED.** The docs don't say. It is probably the currency our 5SIM account is set to; check the dashboard.

## Account

| Purpose | Endpoint |
|---|---|
| Profile and balance | `GET /v1/user/profile` returns `balance`, `frozen_balance`, `rating`, defaults |
| Order history | `GET /v1/user/orders?category=activation\|hosting&limit=&offset=&order=id&reverse=true` |
| Payments history | `GET /v1/user/payments?limit=&offset=&order=id&reverse=true` |
| Max-price limits | `GET /v1/user/max-prices`, `POST /v1/user/max-prices {product_name, price}`, plus a delete |

## Order lifecycle (the core of the app)

| Step | Endpoint |
|---|---|
| Buy one-time activation number | `GET /v1/user/buy/activation/{country}/{operator}/{product}` |
| Buy rented ("hosting") number | `GET /v1/user/buy/hosting/{country}/{operator}/{product}` |
| Check order, get SMS/code | `GET /v1/user/check/{id}` |
| Finish (code received, done) | `GET /v1/user/finish/{id}` |
| Cancel (no SMS yet) | `GET /v1/user/cancel/{id}` |
| Ban (number was already used on that service) | `GET /v1/user/ban/{id}` (one docs example says `/bn/`; the endpoint is `/ban/`) |
| Re-buy same number | `GET /v1/user/reuse/{product}/{number}` (number without `+`) |
| SMS inbox (rented numbers only) | `GET /v1/user/sms/inbox/{id}` |

Optional query params on buy: `forwarding`, `number`, `reuse=1`, `voice=1`, `ref` (referral key), `maxPrice` (only works when operator is `any`).

Buy/check response:
```json
{
  "id": 11631253,
  "phone": "+447350690992",
  "operator": "vodafone",
  "product": "facebook",
  "price": 21,
  "status": "PENDING",
  "expires": "2018-10-13T08:28:38Z",
  "sms": [{ "created_at": "...", "date": "...", "sender": "Facebook", "text": "...: 09363 ...", "code": "09363" }],
  "created_at": "2018-10-13T08:13:38Z",
  "country": "england"
}
```
5SIM extracts the code for us in `sms[].code`.

Lifetime: the docs example shows 15 minutes, but **real orders expire 20 minutes after creation** (Phase 0). Always use 5SIM's `expires`. Rented numbers last longer (for example the `1day` product).

### Statuses

| Status | Meaning |
|---|---|
| `PENDING` | Number being prepared |
| `RECEIVED` | Number ready, waiting for SMS |
| `FINISHED` | Completed |
| `CANCELED` | Cancelled |
| `TIMEOUT` | Expired |
| `BANNED` | Number was already used on that service |

### Errors (HTTP 400, plain text)

- `no free phones`: none in stock for that country/operator/product
- `not enough user balance`: **our 5SIM account** is out of money (never show this to an end user as-is)
- `not enough rating`: our 5SIM account rating is too low (see Risks)
- `select country`, `select operator`, `bad country`, `bad operator`, `no product`
- `server offline`
- cancel/ban: `order not found`, `order expired`, `order has sms`, `hosting order`
- reuse: `reuse not possible`, `reuse false`, `reuse expired`
- `404 order not found` on check; `401` bad key

### Rate limits

- 100 req/s per IP (HTTP 503), 100 req/s per API key (HTTP 429), 100 req/s per number (HTTP 503)
- Hit a limit 5 times in 10 minutes and you are **banned for 10 minutes**
- **No webhooks.** We must poll `/check/{id}` (or the orders list) to learn when the SMS arrives.

## Live data check (2026-12-08): where the real API differs from the docs

Calls made to the public `/v1/guest/*` endpoints, no key needed:

- **Size:** 153 countries and 1,390 services (all `activation`). The full `GET /v1/guest/prices` response is **~10 MB**, so the app must never fetch it. Our server caches it.
- **`?product=X` is shaped product → country → operator**, not country-first as the docs example suggests:
  `{"whatsapp": {"usa": {"virtual8": {"cost": 0.85, "count": 26329, "rate": 22.92, ...}}}}`
- **Extra fields not in the docs:** `rate1`, `rate3`, `rate24`, `rate72`, `rate168`, `rate720` give the delivery success % over the last 1h, 3h, 24h, 72h, 7 days and 30 days. `rate` can be `0` or missing.
- **Success rates can be low.** For WhatsApp USA, offers ranged from 6% to 35%. Many orders will get no SMS, so **refunds are a normal path, not an edge case.**
- **Operators are named `virtual2`, `virtual34` and so on.** The names mean nothing to customers, so pick the operator automatically.
- **Costs have 4 decimals** (for example `0.2769`). Never use floats; store integer units of 1/10000.
- **Currency looks like USD:** WhatsApp numbers cost $0.06 to $10.70, with Nigeria at 0.28. Still confirm on the dashboard.
- **Nigeria:** 275 services available. Sample cheapest prices: WhatsApp 0.28, Telegram 0.32, Google 0.26, Facebook 0.14, Instagram 0.06, TikTok 0.24, OpenAI 0.08.

## Phase 0 results (2026-12-09, real 5SIM, backend's own Go client)

Four real purchases of the cheapest offer (usa / aol / any operator, $0.0081 each). **Net cost: $0.0000**, because every order was refunded.

| Test | What happened | Design impact |
|---|---|---|
| **Price cap** (`maxPrice=0.0040`, below cost) | `200` with plain-text body `no free phones, max price`. Nothing charged. | **maxPrice with operator=any IS enforced**, so `orders.Buy` is safe. The client now maps any body starting with `no free phones` to `ErrNoFreePhones` (commit 41acedf; it was wrongly "ambiguous"). |
| **Buy** | `status=RECEIVED` immediately. `balance` dropped by the price and `frozen_balance` rose by the same amount. | Charging is a hold, as the design assumed. |
| **Cancel at once** | Allowed with **no minimum wait**: `CANCELED`, money back instantly (balance restored, frozen 0). | Cancel button can be enabled immediately. |
| **Repeat cancel on an already-cancelled order** | Cloudflare **403 "Sorry, you have been blocked"** (HTML) for that request only; the next request worked. | Never repeat actions on settled orders. The backend already only cancels ACTIVE orders, and an HTML 403 is a definite `*APIError`. |
| **Orders list** while an order was open | Shows the open order with live `status` and `sms` field. | Batch status checks via `/user/orders` are possible later. |
| **Ban** ("number already used") | `BANNED`, **refunded instantly**. | Customer refund on ban is matched by 5SIM's refund to us. |
| **Timeout** (left untouched) | Still `RECEIVED` at expiry; **`TIMEOUT` within ~1.5 min after `expires`**, refunded automatically. | Poller + 2-min grace is right. |
| **Lifetime** | `expires` = `created` + **20 minutes** (not the docs' 15). | The backend uses 5SIM's `expires`; the app must show a countdown from `expires_at`, never a fixed 15:00. |
| **Rating** | 96 before and after (1 cancel, 1 ban, 1 timeout). | Small numbers of cancels don't move it. The threshold is still unknown. |
| **User-Agent** | Go's default client works for `/guest/*` and `/user/*`. Python-urllib's default is blocked (Cloudflare 1010). | No custom User-Agent needed. |

Balance and prices are in the same unit as the public price list (WhatsApp 0.06–10.70 ⇒ USD). The account showed **1.2000**: the owner confirmed (2026-12-09) the top-up was less than $2, so no deposit fee was taken and the balance is plain USD.

### Still unverified

1. What lowers `rating`, and the threshold for `not enough rating`.
2. Whether 5SIM's terms allow reselling, and whether partner/reseller pricing exists (the owner is contacting 5SIM).
