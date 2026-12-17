# Vesmo on the web: design

Date: 2026-12-16. Status: approved by the owner on 2026-12-16; built on branch web-version (2026-12-17).

## Why

Vesmo is the Android app today. The owner wants vesmo.techfamz.com itself to be the product, the way 5SIM's website is its application: a visitor lands, finds an app and a country, signs in, tops up and buys a number without installing anything. Three reasons came out of the conversation:

1. **Payments.** On its own website Vesmo can sell vCredits through Korapay with no Google fee and no Play billing rules. That settles the open Google Play billing question for web customers.
2. **Reach.** Customers anywhere, including people verifying accounts on a computer, can use Vesmo with nothing to install.
3. **Search.** Pages written for what people search ("virtual number", "receive SMS online", "WhatsApp virtual number") bring customers in from Google.

Most of the work already exists. The backend serves everything the app uses, and the landing site already reads prices from it at the same address.

## Goals

- Everything a customer can do in the app works on the web: browse, sign up and sign in (email or Google), verify email, reset password, top up through Korapay, buy a number, receive the code, cancel or report a number, see history, use support, change the country for prices, delete the account.
- The homepage is both the landing page and the shop, with the buy panel on the left (layout A, approved).
- Google can read and rank: the homepage, a page per app and a page per country, with real prices from the live catalog.
- Phones get a real landing page that scrolls, not a shrunken desktop.
- The silver Vesmo look throughout. No green success colour; the success tick is black and white.

## Non-goals

- Web push notifications. The code shows while the page is open; the app keeps push.
- Languages other than English.
- Google Play billing on the web. The web only sells through Korapay.
- Changing how the admin panel or the app look.
- A page per app-and-country pair (about 180,000 pages). Only app pages and country pages.

## Anti-goals

- Search pages that make promises Vesmo can't keep. Some apps block virtual numbers, and the FAQ answers say so. No delivery-time claims until Vesmo measures them; "usually within a minute" stays out.
- Copying 5SIM's look. The layout idea is shared; the design is Vesmo's own.
- A web sign-in that a malicious script on the page could steal.
- Charging a price the customer didn't see. Search pages may show yesterday's prices, but the buy panel always loads live prices and the backend checks them.

## Approaches

| | What | Trade-off |
|---|---|---|
| **A (chosen)** | Grow the existing landing site (Next.js, static export) into the web app. Search pages are built ahead of time from the live catalog and rebuilt daily. Signed-in parts run in the browser against the existing API. | Nothing new runs on the VPS. Search pages can show prices up to a day old until the buy panel loads live ones. |
| B | Run the site as a live Next.js server on the VPS. | Always-fresh pages, but a new always-running program to host, restart and watch. |
| Ruled out | Flutter web, reusing the app's code | Google reads Flutter web poorly, which defeats the search goal. |
| Ruled out | A separate address such as app.vesmo… | Splits the one-site idea the owner wants. |

The owner picked A.

## What the owner approved, screen by screen

The mockups live in `.superpowers/brainstorm/4536-1797425777/content/` (git-ignored, kept locally).

### Desktop, signed out: the homepage (`web-home-v3.html`)

- **Header:** logo, How it works, Prices, Sign in, Create account.
- **Left column (380 px):** the buy panel, a dark rounded panel. It holds a search for "an app, website or country", the popular apps with "from V n", a divider, then countries with "from V n" and "All 150". Picking an app shows its countries in the same panel, cheapest first, with a white "Buy for V n" pill on the hovered row. Picking a country shows the apps available there.
- **Right column, top:** the headline beside a big silver SIM card, tilted slightly with a soft glow, at the moment a code arrives ("Code arrived", "482 913", Telegram and the number). Under the headline: the line about receiving SMS online, Create account and Get the Android app buttons, and three figures from the live catalog (countries, apps and websites, minutes to receive a code).
- **Headline copy, using the search keywords:**
  - "Virtual numbers for SMS verification"
  - "Receive SMS online with a virtual phone number from 150+ countries. Verify WhatsApp, Telegram, Google and 1,200 other apps in seconds."
  - The figures come from the catalog at build time.
- **Right column, below:**
  - "Top up once, spend on any app": four packs in the visitor's currency, each with "About n WhatsApp numbers".
  - A "Create account to top up" button.
  - The note "Pay by card, bank transfer or mobile money through Korapay. vCredits don't expire while your account is open." This matches terms.md.
- **Further down:** How it works, FAQ and the full footer (today's landing sections, rewritten with the keywords).

### Desktop, signed in (`web-account-layouts.html` A and `web-account-pages.html`)

- **Header:**
  - The balance pill (silver V coin, the amount and a Top up button) and the avatar.
  - The avatar menu shows the name and email, then Your numbers (with a count), Wallet, Support, Account, and Sign out in red.
- **The buy panel stays on the left on every signed-in page.** The right side switches between:
  - **Your numbers** (the default):
    - The active number as a big silver SIM card with the countdown, plus "Use this number in Telegram. The code appears here the moment it arrives."
    - Copy number, and Cancel and refund.
    - Below that, earlier numbers with their codes and Done or Refunded tags.
  - **Wallet:**
    - The balance as the big coin, with "vCredits, worth about ₦8,150".
    - Packs in the customer's currency, with the selected pack outlined, and "Pay ₦7,000" with the Korapay note.
    - History: top-ups with the amount paid, numbers bought, and refunds with their reasons.
  - **Support:** conversations on the left and the open conversation on the right, with your messages in white bubbles and Vesmo's in dark ones, plus a reply box. A conversation can be linked to a number.
  - **Account:**
    - The avatar, name, and email with a black-and-white Verified tick.
    - Rows for country for prices, password (changed with an emailed code), help and support, terms and privacy, and Delete account in red.
- **No footer when signed in.**

### Phone, signed out: a landing page (`web-mobile-landing.html`)

A long, scrolling landing page that looks nothing like the desktop but carries the same words:
1. Logo, Sign in and a menu button.
2. The H1 "Virtual numbers for SMS verification" and the receive-SMS-online line.
3. The silver SIM card with a floating "SMS received" notification.
4. "Get a virtual number" and "No code, no charge. Refunds are automatic."
5. "Get a virtual number for any app": search plus app buttons.
6. "How to receive SMS online": three steps.
7. "Virtual numbers for popular apps": links to app pages.
8. "Virtual phone numbers by country": links to country pages.
9. The packs.
10. "Questions about virtual SMS".
11. The footer.

### Phone, signed in

The app-like layout (`web-mobile-options.html` A): search, an Apps or Countries switch, the list, the active number as the silver SIM card on top, and the app's bottom menu (Services, Orders, Wallet, Account) with the dark #2C2C2C capsule. No footer.

The menu maps to addresses:
- Services is `/`.
- Orders is `/numbers/`.
- Wallet is `/wallet/`.
- Account is `/account/`.
- Support opens from Account, as in the app.

### App pages and country pages (`web-seo-pages.html`)

- **App page,** `/virtual-number/<app>/`:
  - **Desktop:** the buy panel opens on that app with every country.
  - **Right side:**
    - A breadcrumb, the H1 "WhatsApp virtual number" and an intro line.
    - Three figures: the cheapest price and its country, the number of countries, and numbers in stock.
    - "How to verify WhatsApp with a virtual number" in three steps, the app's FAQ, and "Also popular" links.
  - **Phone:** the same content as a landing page, with "Cheapest countries for WhatsApp" rows and Buy pills.
- **Country page,** `/virtual-number/<country>/`: "UK virtual phone number", "+44", "Apps that work with UK numbers" with prices, and the same structure.
- **Both:** full landing footer when signed out.

## How it's built

### Site structure (landing site, Next.js static export)

- **`/`** is the homepage. The static HTML is the signed-out landing page, so Google reads it. When the browser holds a session, the page shows the signed-in layout instead.
  - To avoid a flash of the landing page, a small script in the page head checks a non-secret "signed in" hint and hides the landing sections before the first paint.
  - The real session check follows, and the hint is cleared if it fails.
- **Signed in, `/`** shows the buy panel with Your numbers on the right, the same view as `/numbers/`.
- **Signed-in pages:** `/numbers/`, `/wallet/`, `/support/` and `/account/`. They're static shells that load data in the browser. Detail views use query parameters, such as `/numbers/?id=123`, because a static export can't pre-build one page per order.
- **Sign-in, create account, verify email and reset password** open as a sheet over the current page, so a purchase carries on afterwards. Each sheet also has its own address for email links and the back button.
- **`/virtual-number/<slug>/`** has one page per app and one per country.
  - URL slugs come from Vesmo's display names (`united-kingdom`), not 5SIM's internal slugs (`england`).
  - The build fails loudly if an app slug and a country slug collide, so a collision is decided on purpose rather than silently overwriting a page.
- **Pages kept from today:** `/privacy/`, `/terms/` and `/delete-account/`. `sitemap.xml` and `robots.txt` are generated at build time.

### Data and freshness

- **At build time,** the site reads the whole catalog from one new public endpoint, `GET /v1/catalog/export`.
  - It returns every service and, for each, its countries with credits and stock.
  - It's computed in one query from `listings` and cached in memory until the next catalog refresh (every 10 minutes), so repeated calls cost nothing.
  - The existing services list stops at 200 items, which is too few for the build.
- **Which pages get built:**
  - Apps and countries with at least one number in stock get pages and go in the sitemap.
  - Ones with nothing in stock get no page. A page that later empties stays until the next rebuild, then disappears from the sitemap.
- **Rebuilds:** a daily scheduled GitHub Actions run rebuilds and deploys the site, as well as every push to `main` that touches the site.
- **Live data:**
  - The buy panel, packs, balance and everything signed-in always load live.
  - Prices printed on search pages are "from" prices as of the last build. The backend's existing price check protects every purchase.
- **Country buy panels** need a live list of apps per country: a new public endpoint, `GET /v1/catalog/countries/{slug}/services`.

### Search engine basics

- **On every page:** a unique title and description, a canonical address (with a trailing slash, as today), Open Graph tags, and one H1 with H2s for the sections.
- **Structured data:**
  - Organization on the homepage, BreadcrumbList on app and country pages, and FAQPage on pages with FAQs.
  - Since 2023 Google shows FAQ rich results only for a few authoritative sites, so the FAQ markup is harmless but not relied on. This corrects what I told the owner earlier.
- **Page text:**
  - Generated from templates for every app and country.
  - The top 20 apps by popularity also get two or three hand-written sentences and honest app-specific FAQ answers. They live in a content file in the landing repo that the owner can edit.
- **Duplicate content:** each page's unique data (its country or app list, prices and stock) keeps pages from being near-duplicates.
- **Phone and desktop carry the same text,** laid out differently, because Google indexes the phone version.
- **Speed:** fonts self-hosted as today, no third-party scripts on signed-out pages, and images kept to logos and flags.

### Sign-in on the web

- **Tokens:**
  - The access token (15 minutes, as today) is kept in memory only.
  - The refresh token is in an `HttpOnly; Secure; SameSite=Strict` cookie scoped to `/v1/auth/`, so scripts on the page can never read it.
  - On load, the site calls `POST /v1/auth/refresh` and the cookie is sent automatically.
- **Telling web from app:** web sign-in calls send `X-Vesmo-Client: web`.
  - The backend then sets the cookie instead of returning the refresh token in the body.
  - The refresh and logout endpoints read the cookie when there is no token in the body.
- **Cross-site requests:** SameSite=Strict stops other sites from sending the cookie. The API also refuses cookie-based refreshes whose `Origin` isn't the website.
- **How long sessions last** (the owner's rule, 2026-12-16):
  - **App:** 60 days since last use.
  - **Web:** 30 days since last use, today's rule, kept for the web because browsers are more often shared.
  - Each refresh renews the period, as rotation already does.
  - Refresh tokens get a `client` column (`app` or `web`) so rotation renews with the right lifetime. Existing tokens count as `app`.
- **Google sign-in:**
  - Uses Google's sign-in button script on the sign-in sheet.
  - The owner creates a **web client ID** in Google Cloud and adds it to Settings → App sign-in. The backend already accepts a comma-separated list of Google client IDs.
  - The site reads the web client ID from a new public `GET /v1/web-config`. Client IDs aren't secret.
  - The website's security rules (CSP) allow Google's script, frame and connection site-wide, because the sign-in sheet can open on any page. The script itself loads only when the sheet opens, so signed-out search pages stay free of third-party scripts.

### Payments on the web

- **Checkout opens as a pop-up on the wallet page** (owner's call, 2026-12-16), using Korapay's own pop-up checkout ("Checkout Standard"). The customer never leaves vesmo.techfamz.com. Korapay's form runs in Korapay's own secure frame, so card details never touch Vesmo.
- **Starting a payment:**
  - The wallet calls the existing `POST /v1/payments/korapay` with `"checkout": "popup"`.
  - The backend records the pending payment as today, but doesn't create a Korapay checkout link. It returns what the pop-up needs: Korapay's public key, the payment reference, the amount and currency, the customer's name and email, and the address for Korapay's payment notices.
  - The wallet loads Korapay's script only when Pay is pressed, then opens the pop-up with those details.
- **When the pop-up reports success, or closes:**
  - The wallet calls `POST /v1/payments/{id}/check` and shows the result as a toast (A style, no green).
  - The balance rolls up. The webhook stays the source of truth, as in the app.
- **Safety:** credits come only from what Korapay confirms to the server, in the expected currency. The browser can't raise its own credits: a payment for less than the pack price gets proportionally fewer vCredits, as today.
- **A new setting, "Korapay public key"** (it starts `pk_live_`), on the Korapay tab. It's meant to be public. Without it, the website says payments are temporarily unavailable.
- **Currency:** packs show in the visitor's currency.
  - Signed out, the currency comes from the time zone, as the landing site does today.
  - Signed in, it comes from the "country for prices" saved in the browser, which can be changed in Account.

### Receiving the code

While an order waits, the page asks for it every 3 seconds when visible and every 15 seconds when in the background. It stops when the order finishes, and the code appears on the SIM card. The app's polling rhythm is the reference if it differs.

### Backend changes

1. `GET /v1/catalog/export`, cached until the next catalog refresh.
2. `GET /v1/catalog/countries/{slug}/services`.
3. `GET /v1/web-config`, which returns the Google web client ID if set.
4. Web sign-in mode:
   - the `X-Vesmo-Client: web` header and the cookie;
   - the `Origin` check;
   - the `client` column on refresh tokens;
   - lifetimes of 60 days for the app and 30 days for the web.
5. `"checkout": "popup"` on Korapay starts, a "Korapay public key" setting, and a "Website address" setting (default `https://vesmo.techfamz.com`) that website sign-in renewals must come from.

Every database change only adds things, so rollback stays safe.

### Server and deploy changes

- **nginx (landing site):**
  - Proxies all customer `/v1/` routes, not just the four public reads, with all methods allowed.
  - Keeps `/admin/v1/` and `/v1/webhooks/` off this domain.
  - The CSP gains Google's sign-in hosts.
  - The owner applies this by hand on the VPS, as with the earlier port change, because certbot edited those files.
- **GitHub Actions:**
  - A daily `schedule` trigger rebuilds and deploys the site.
  - The site build reads the live API.

### Legal text

- **Privacy:** mention the sign-in cookie. It's strictly necessary, so no cookie banner is needed, and there's no tracking.
- **Terms:** gain nothing new.
- The pending lawyer review still applies.

### Testing

- Each new backend endpoint and the web sign-in mode get Go tests, written failing first:
  - cookie set;
  - no refresh token in the body;
  - Origin refused;
  - lifetimes per client;
  - pop-up payments credit only what Korapay confirms.
- The site gets component tests for the buy panel, sheets, wallet return and code arrival, with the API faked.
- Build checks:
  - the sitemap lists exactly the built pages;
  - each page has one H1, a title and a canonical address;
  - slug collisions fail the build.
- Screenshots of the built site on desktop and a 390 px phone, compared against the approved mockups.

## Left to the builder

- Component structure and file layout in the landing site.
- How the sheet routes are expressed in a static export.
- The exact hint mechanism that prevents the landing flash.
- The exact wording of templated page text, within the keyword and honesty rules above.

## Owner to-dos

1. **A Google web client ID:** create it in Google Cloud and paste it into Settings → App sign-in. Google sign-in on the web waits for this; email sign-in works without it.
2. **Apply the nginx change** on the VPS when the build is ready. I'll give you the commands.
3. **Review the hand-written intros** for the top 20 apps once drafted.
4. **The Korapay public key:** copy it from the Korapay dashboard (API keys, the one starting `pk_live_`) into Settings → Korapay. Website payments wait for this.
5. **The lawyer review** of the legal pages, already pending.
