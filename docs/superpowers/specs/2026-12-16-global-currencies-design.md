# Global currencies — design

Status: for the owner's approval (2026-12-16).

## Why

Vesmo is a global app, but today it reads as a Nigerian one. Every price is
in naira, the copy says "pay in naira", and the legal pages assume Nigerian
customers. The owner wants customers to pay in their own currency wherever
Korapay can collect it, and in US dollars everywhere else.

## Goals

- Customers in countries whose currency Korapay supports see pack prices,
  and pay, in that currency. Everyone else sees and pays in USD.
- The owner manages **one USD price per pack**. Local prices follow daily
  exchange rates, rounded to tidy amounts, with a **safety margin** per
  currency. He can **fix** any pack's price in any currency (e.g. keep
  ₦5,000).
- The owner's **markup** on 5SIM's cost (any percent, and per service if he
  wants) is **his earnings**. Payment fees and currency conversion are
  covered by the customer's price, not taken out of the markup.
- The admin dashboard reports in **US dollars**, with a naira equivalent.
  Customer top-ups are not counted as earnings.
- The app, landing page and legal pages stop assuming Nigeria or naira.
- Nothing changes for Nigerian customers at the switch-over: today's naira
  prices carry over as fixed NGN prices.

## Non-goals

- Google Play billing. If the Play app moves to Play billing, Google sets
  local prices itself. Play pricing and reporting stay as they are.
- Top-ups on the website, refunds in cash, payouts.
- Showing **number** prices in money. Numbers stay priced in vCredits (V).

## Anti-goals (would make this a failure even if it works)

- A customer is charged a different amount from the one they were shown.
- A daily-rate glitch (a bad or missing rate) sells packs below cost.
- Nigerian prices jump on the day this ships.
- Payment fees quietly eat the owner's markup.
- Customers' unspent top-ups look like the owner's profit.
- Floating-point money anywhere.

## Constraints

- **Korapay** collects NGN by card and bank transfer; KES, GHS, XAF, XOF,
  EGP and TZS by mobile money; ZAR by Instant EFT. Whether USD cards work
  depends on the merchant account. **Each currency must be switched on for
  the owner's Korapay account.** The owner checks this in the Korapay
  dashboard.
- Korapay's checkout takes `currency` and an `amount` in major units. Its
  webhook reports the currency and amount actually paid.
- Money stays integer: amounts in each currency's minor units (kobo, cents,
  …); currencies without minor units (XOF, XAF) use whole units.
- 5SIM charges in USD. The owner's real cost of converting local money to
  dollars is usually worse than the official rate, which is what the margin
  covers.
- Techfamz is a Nigerian business: the legal pages keep naming it, the
  Nigeria Data Protection Act and Nigerian law. Customers abroad have their
  own rights too, so a lawyer should check the final legal text.

## Approaches considered

- **A. Automatic:** one USD price, converted daily. Easy, but odd numbers
  and no margin control.
- **B. Manual:** the owner types every price in every currency. Full
  control; goes stale as rates move; up to 8 currencies per pack.
- **C. Automatic with optional fixed prices (chosen):** A, plus a fixed
  price in any currency per pack, plus a margin per currency. One number to
  run, control where it matters, margins protected.

## The design

### 1. Money base moves to USD

- The **vCredit value** becomes a USD amount, in millionths of a dollar
  (e.g. 1 V = $0.003548 → 3548), so precision isn't lost.
- The vCredit value means **what one vCredit is worth to the owner after
  payment fees** (section 4 makes pack prices cover the fees).
- **Markup** stays as today: a default percent on 5SIM's cost (30% now), and
  per-service percents that override it, both in Admin → Pricing. Any
  percent works; the markup is the owner's earnings on each number.
- A number's price in vCredits =
  `max(min price, ceil(5SIM cost × (1 + markup) ÷ vCredit value))`, the same
  formula without the naira step. At switch-over the new value is the old
  one divided by the old naira rate, so **number prices don't change**.
- Each **order** stores the vCredit value it was priced with, in USD, from
  now on. Older orders keep their naira rate, and reports convert them with
  it.

### 2. Currencies

A `currencies` table, one row per Korapay currency (NGN, KES, GHS, ZAR, XOF,
XAF, EGP, TZS) plus USD:

| field | meaning |
|---|---|
| `enabled` | off until the owner confirms Korapay collects it |
| `rate` | minor units per 1 USD, from the daily feed (scaled integer) |
| `rate_at` | when the rate was fetched |
| `rate_pinned` | an owner-typed rate that overrides the feed, or empty |
| `margin_bp` | safety margin in basis points (default 500 = 5%; USD 0) |
| `step_minor` | tidy rounding step (default: NGN ₦50, KES 5, GHS 1, ZAR 1, XOF 50, XAF 50, EGP 5, TZS 500, USD $0.01) |
| `min_minor` | Korapay's minimum charge in that currency |

Which country uses which currency is fixed in code, only where Korapay
collects in that country: NG→NGN, KE→KES, GH→GHS, ZA→ZAR, CI→XOF, CM→XAF,
EG→EGP, TZ→TZS. Every other country (including other XOF and XAF countries),
or a country whose currency is off, uses **USD**.

One Korapay fee setting stays for all currencies for now; the margin covers
the difference between payment methods.

### 3. Daily rates

- A job fetches all rates against USD once a day from a free daily feed
  (planned: ExchangeRate-API's open feed; its coverage and terms are
  confirmed during planning). If its terms ask for credit, the Currencies
  tab in the admin panel shows it.
- A bad answer (missing currency, zero, or a move of more than 20% in a day)
  is ignored and the last good rate is kept.
- If a currency's rate is more than 3 days old, the owner gets an alert
  (through the existing once-a-day alerts). Sales continue on the last good
  rate. A pinned rate never goes stale.

### 4. Pack prices

- A pack has a **USD price** (cents), replacing the naira price as its base.
- A pack may have a **fixed price** per currency.
- **Price in currency X** = the fixed price if there is one, else
  `round up to step(USD price × rate × (1 + margin))`, never below `min_minor`.
- **Fees are added to the pack price, not taken from the markup.** Each
  pack has a **floor** per payment method: the lowest price at which the
  pack still nets its vCredits' worth after that method's fee.
  - Korapay: `credits × vCredit value ÷ (1 − Korapay fee)`, in USD.
  - Google Play: `credits × vCredit value ÷ (1 − Play fee)`. Play prices
    themselves stay out of scope; the check converts today's Play price
    with today's naira rate.
- The admin panel shows each pack's floor beside its price, fills it in as
  the suggested price for a new pack, and **warns** when a price is below
  it: the USD price, a Play price, or a fixed local price converted at
  today's rate (the currency margin is not counted towards the floor; it's
  there for conversion losses). This replaces today's margin warnings with
  the same idea, per currency.
- Google's **external-billing fee** (11% in settings today) applies only
  inside Google's billing choice program, which Nigerian developers can't
  join yet. It's set to 0 at switch-over; the owner sets it again if he
  enrols.

### 5. Buying a pack

1. The app asks for packs with its **country**; the server answers with the
   currency and each pack's price in it.
2. To buy, the app sends the pack, the currency and **the amount it showed**.
   The server works the price out again. If it differs (rates updated in
   between), it answers "price changed" and the app refreshes the list. The
   customer is never charged an amount they didn't see. The app shows a
   short "Prices just updated" toast with the new list.
3. The payment stores its **currency**, the expected amount, the rate used,
   and the USD value. Korapay is asked to charge that currency and amount.
4. When Korapay reports the payment, the currency must match the payment's;
   otherwise it goes to review with no credits, as non-NGN payments do today.
   Over- and underpayments are credited at the smallest pack's price **in
   the same currency** (today's rule, per currency).
5. Fees are recorded in the payment's currency, with a USD value for reports.

### 6. Reports (admin dashboard)

All money is shown in **US dollars**, each figure with its **naira
equivalent** at today's NGN rate underneath (e.g. "$1,240 ≈ ₦1.9m").

- **Earnings** (the headline): for every number **delivered** in the
  period, the vCredits charged × the vCredit value they were priced with,
  minus what 5SIM charged. That is the markup. Refunded numbers count
  nothing.
- **Customer top-ups:** what customers paid in, after payment fees, labelled
  as customers' money until they spend it. Never added to earnings.
- **Customer balances:** vCredits bought and not yet spent, × the current
  vCredit value. The numbers the owner still owes customers.
- **5SIM spend:** what 5SIM charged for delivered numbers.
- The chart shows earnings per day as its main line and top-ups as a dashed
  line, both labelled.

Each payment carries its USD value. Old naira payments and orders are
converted with the naira rate stored on them.

### 7. Admin panel

- **Packs:** a USD price per pack; under it, each enabled currency's price
  as customers see it, with an optional fixed price to type in.
- **Settings → Currencies (new tab):** each currency's on/off switch,
  today's rate and its age, the margin, the rounding step, and an optional
  pinned rate.
- **Pricing:** the vCredit value in USD; the default markup and
  per-service markups as today.
- **Packs** also show each pack's fee floors and warnings (section 4).

### 8. App

- **Country for prices:** the SIM's country; if there is no SIM, the mobile
  network's country; then the phone's region setting. Customers can change
  it in **Profile → Country for prices** (supported countries plus "Other —
  US dollars"). Stored on the phone and sent with pack and top-up requests.
- **Wallet:** prices in that currency, formatted for it (₦5,000, KSh 650,
  GH₵ 60, R 95, CFA 3,000, E£ 250, TSh 12,500, $4.99).
- **History** shows each payment in the currency it was paid in; so does
  the admin panel's payments list.
- If neither the customer's currency nor USD is enabled, the wallet says
  "Top-ups aren't available in your country yet."
- **Copy:** onboarding "Pay in naira" → "Pay with card, bank or mobile
  money"; help "back as naira" → "back as cash".

### 9. Landing page

The site is static, so it picks the currency from the browser's time zone
(Africa/Lagos → NGN, Africa/Nairobi → KES, … else USD) and shows pack prices
in it. "Pay in naira" copy becomes currency-neutral.

### 10. Legal pages (default texts)

- Terms: "priced in naira" → "priced in your local currency or US dollars";
  "can't be swapped back to naira" → "can't be swapped back to money".
- Privacy and terms keep Techfamz, the NDPA and Nigerian law, and add that
  customers outside Nigeria keep the rights their own laws give them.
  Flagged for a lawyer's review.
- Texts the owner already edited in the admin panel are not overwritten;
  he updates those himself (the new wording is in the defaults to copy).

### 11. Switch-over (migration)

- Each pack's USD price = today's naira price ÷ today's naira rate, rounded
  to the cent. Its naira price becomes its **fixed NGN price**, so Nigerian
  prices don't move.
- The vCredit value in USD = today's naira value ÷ today's naira rate.
- NGN and USD start enabled; the other currencies start off until the owner
  switches them on.
- Google's external-billing fee is set to 0 (section 4).
- Existing payments become `currency = NGN`, amounts unchanged.

## Left to the builder

Table and column names; the rate's integer scale; the exact JSON shapes;
the job's schedule; the currency symbols and formats; how the SIM country is
read on Android (a small platform channel); tests at every step.

## Open (owner)

- **Which currencies the Korapay account can collect**, USD most of all.
  Building doesn't wait for this: each currency has an on/off switch.
