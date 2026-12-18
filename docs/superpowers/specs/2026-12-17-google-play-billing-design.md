# Google Play billing in the app, beside Korapay

Date: 2026-12-17. Status: approved by the owner on 2026-12-18, with one change: Vesmo stores no Google Play price (see Admin panel). On 2026-12-18 the owner also decided that customers pay Korapay's fee (see the section of that name).

## Intent

Customers of the Android app choose how to pay for a vCredit pack: **Google Play** or **Korapay**. Google Play gives a checkout people already trust, with the cards saved in their Google account. Korapay keeps card, bank transfer and mobile money in local currency. Both credit the same Vesmo balance. The website stays Korapay only.

## Owner decisions

- Both payment methods are in the Play Store app, for every customer, in every country.
- No RevenueCat. The backend checks purchases with Google itself, as it already does.
- No Google payment on the website.
- Customers pay Korapay's fee on top of the pack price, on the website and in the app (decided 2026-12-18).
- **The owner accepts the policy risk.** Google's Payments policy asks Play apps to sell digital goods through Google Play billing. A second method is allowed only in countries in Google's billing-choice program, and Nigeria is not one of them (December 2026). Google may reject an update or remove the app, and repeated violations can suspend the developer account. The owner has seen other Play apps offer both and has decided to go ahead.

## Goals

1. Tapping a pack opens a small "Pay with" sheet: Google Play first, Korapay under it.
2. Google Play purchases end to end. The server confirms each purchase with Google before crediting it, credits it exactly once, then marks it used so the pack can be bought again.
3. No paid purchase is lost: if the app closes or the network drops mid-purchase, the purchase is delivered on the next app start or wallet visit.
4. Google's own prices in the sheet, in the buyer's Play currency.
5. Reports count what Google really collected and pays out, in dollars.
6. The admin panel can manage Play products and switch Korapay off in the app.

## Non-goals

- Google's billing-choice program (Google's own choice screen and reporting). The backend has a dormant start of this; it stays dormant.
- Google Play on the website, subscriptions, an iPhone app.

## Anti-goals: the build fails if

- a purchase is credited twice, or credited before Google confirms it;
- a paid purchase is never credited;
- a purchase made in one Vesmo account is credited to another;
- the Korapay fee a customer pays is credited as vCredits, or a customer who paid Korapay's full total gets less than the pack.

## How it works

### The "Pay with" sheet (app)

```
  150 vCredits                         ✕
  ────────────────────────────────────
  [G]  Google Play                ₦8,200
       Saved cards and Google Play balance

  [K]  Korapay                    ₦7,000
       Card, bank transfer or mobile money
  ────────────────────────────────────
```

- **Google Play row:** shown when the pack has a Play product, the phone has Google Play billing, and Google returns the product's details. The price is Google's own formatted price.
- **Korapay row:** shown when the pack has a Korapay price in the customer's currency and Korapay is switched on for the app. The price is Vesmo's price, as today.
- One method available: no sheet. The tap goes straight to that method.
- None available: the pack shows "Not available right now", as today.
- The pack card shows the Korapay price when Korapay is available, otherwise Google's price.
- Korapay keeps today's flow: email check first, then the in-app checkout sheet.
- Google Play needs no email check. Google has already charged the customer by the time the server sees the purchase.

### A Google Play purchase

1. **Start listening early.** When a signed-in customer opens the app, it connects to Google Play billing and listens for purchase updates for as long as it runs.
2. **Load prices.** The wallet asks Google for the details of the visible packs' Play products.
3. **Buy.** The app starts Google's checkout for the product as a consumable. It doesn't consume the purchase itself, because the server does that. It passes the customer's Vesmo public ID as the purchase's account ID (`obfuscatedAccountId`).
4. **Purchased.** The app sends `POST /v1/payments/play {product_id, purchase_token}`. The server:
   - checks with Google;
   - refuses a purchase whose account ID belongs to someone else;
   - credits the pack once per purchase token;
   - consumes the purchase.
   The app then shows "Top-up received" and finishes the purchase with the plugin.
5. **Pending** (e.g. cash at a shop, in some countries): the app says "Payment pending. Your vCredits arrive when Google confirms it." The credit comes either when the app next hears from Google or through Google's notification to the server, whichever is first. Both paths already exist on the server.
6. **Interrupted.** On every app start and wallet visit, the app sends the server any purchase Google still holds unfinished. This also clears Google's "already owned" error, which stops the same pack being bought again until the earlier purchase is used.
7. **Another account's purchase** (two Vesmo accounts on one phone): the server refuses it. The app shows "This purchase belongs to another Vesmo account. Sign in to that account to receive it." If that account never claims it, Google refunds it after 3 days.
8. **Cancelled:** nothing happens. **Failed:** an error toast that names Google Play.

### Reports: what Google really collected

Today a Play sale is recorded at the pack's naira price. Buyers pay in their own Play currency, so that is wrong for anyone outside Nigeria, and Google's fee and tax aren't known.

After a Play purchase is credited, the backend asks Google's Orders API (`orders.get`) for the order. It records:
- the buyer's currency;
- the total paid;
- the tax;
- Google's payout to you (`developerRevenueInBuyerCurrency`).

It then converts these to dollars at that day's rate from the existing exchange-rate feed. Where Vesmo has no rate for a currency, the feed provides one; the builder decides how to store it.

For the dashboard:
- **Paid** is the total.
- **Fees** are total minus payout, which covers Google's fee and tax.

A worker retries orders it couldn't fetch. Until Google's order arrives, a Play sale counts at the pack's dollar price ("Price ($)"), less the Play fee setting. If the order still can't be fetched after 24 hours, the sale goes on the reconcile list and keeps that estimate.

Test purchases (licence testers) move no money, so they count as $0.

### Packs API

`GET /v1/packs` keeps its shape for installed apps. Apps that send `play=1` also get:
- packs that have a Play product but no Korapay price, with a null `price_minor`;
- `play.product_id` on each pack;
- `korapay_in_app` (true or false) at the top level.

### Admin panel

- **Pack form:** "Google Play product ID" only. Vesmo stores no Play price: Google's real prices come from Google.
  - Under the ID, the form shows the lowest price that covers Google's fee: "Set at least $X in Play Console", where X = credits × vCredit value ÷ (1 − Google Play fee).
  - The owner sets that dollar price (or higher) in Play Console and lets Google convert it per country.
  - Today's naira Play price is no longer used.
- **Settings → Korapay:** a "Korapay in the app" switch, on by default. Off hides Korapay in the app and refuses app-started Korapay payments. The website is unaffected. It exists so the owner can respond quickly if Google sends a policy notice.
- **Payments list:** Google Play payments show the buyer's currency and amount.

### Testing

- **App:** a fake Google Play billing layer drives every flow above in widget tests.
- **Backend:** the existing fake Play client gains `GetOrder`.
- **Real purchases** work only on a build installed from a Play testing track, by accounts listed as licence testers. The builder prepares that build; the owner uploads it.

## Customers pay Korapay's fee

The owner decided on 2026-12-18 that customers pay Korapay's fee on top of the pack price. Google Play is unchanged: Google's fee always comes out of the price.

**How it works:**
- **Korapay's checkout setting:** Korapay has a setting for who pays its fee (`merchant_bears_cost`), and Vesmo sets it to the customer. It applies to both the app's in-app checkout and the website's pop-up. The server tells the website's pop-up which to use, so the two can't differ.
- **Vesmo can't show the exact fee in advance:** Korapay works it out for the method the customer picks (card, bank transfer or mobile money) and shows it on its own page before they pay.
- **What customers see before paying:**
  - the website's wallet, under the Pay button: "Card, bank transfer or mobile money, through Korapay. Korapay adds its fee at checkout."
  - the homepage prices: "Pay by card, bank transfer or mobile money through Korapay, which adds its fee at checkout. vCredits don't expire while your account is open."
  - the app: the Korapay row in the "Pay with" sheet reads "₦4,999 + fee", and the wallet says "Korapay adds its fee at checkout." under the packs.
  - the Terms gain one sentence: Korapay may add its own fee at checkout, and when it does, the customer sees it before paying.
- **A switch:** Admin → Settings → Korapay → "Customers pay Korapay's fee", on by default. Turning it off goes back to the owner paying the fee. Each payment remembers who pays its fee when it starts, so flipping the switch never changes a payment in progress.
- **Crediting:**
  - A customer who pays Korapay's full total gets exactly the pack.
  - The fee never becomes extra vCredits.
  - Underpaid and overpaid bank transfers follow today's rules, applied to what is left after Korapay's fee.
- **Reports:** the payment counts at the pack price, and Korapay's fee is not the owner's cost. The payment view shows the fee the customer paid.
- **Prices:** a pack's price then only needs to cover its vCredits, plus Google's fee on Korapay sales if Vesmo ever joins billing choice. The pack form's "Covers fees from $X" hint drops by Korapay's fee.
- **Old app versions** show the pack price without the note. Korapay's page still shows the fee before the customer pays.

**Risk, and how the build handles it:**
- Korapay's docs don't say exactly how a payment check reports the amounts when the customer pays the fee.
- One developer reported a failed top-up after turning this setting on.
- So before building, the builder makes real sandbox payments with the customer paying the fee, one by card and one by bank transfer, and writes the crediting rule from Korapay's actual answers.
- If Korapay's checkout refuses the setting, this part stops and the owner is told.

## Owner setup in Play Console (the builder can't do these)

1. **Payments profile** with your bank account (Settings → Monetization → Payments profile). Google pays out monthly once the balance reaches $100.
2. **Enrol in the 15% service fee program**, then set Admin → Settings → Google Play fee to 15%.
3. **One in-app product per pack**, with the same product ID as in the admin panel and a US$ price.
4. **A service account** that can view financial data and manage orders. Paste its JSON key in Admin → Settings → Google Play.
5. **Real-time notifications:**
   - a Pub/Sub topic with a push subscription to `https://api.vesmo.techfamz.com/v1/webhooks/play`;
   - authentication using that service account;
   - the audience as set in the admin panel.
6. **Testing:** upload the build to internal testing and add licence testers.

## Left to the builder

- Plugin: Flutter's official `in_app_purchase`, with the Android add-on where needed. Check its current API before use.
- How the app finishes a purchase the server has already consumed. Follow the plugin's docs, and treat "already consumed" as done.
- Logos and exact wording in the sheet, in the app's existing sheet style: dark, no green, a black-and-white tick.
- Where Play rates for unlisted currencies are stored.
