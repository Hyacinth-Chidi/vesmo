# Vesmo Plan 3: Android app (function first) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. **Owner's rule for this project: execute natively (superpowers:executing-plans), no subagents.**

**Goal:** A working Vesmo Android app on the existing customer API. Customers can do all of the following, with refunds handled automatically by the backend:
- browse services and countries without an account
- sign in when buying
- buy a number and watch the code arrive
- cancel or report a number
- see their orders
- top up credits with Korapay

**Owner's order of work (2026-12-10):** "build it to function first, then we start enhancing the design, then we will add onboardings." So this plan builds every core screen properly but plainly, on the chosen visual base:
- **direction C's chat-style home**
- **direction A's SIM-card number screen** (mockups: `.superpowers/brainstorm/6305-1796896980/content/app-directions-v3.html`)

A later plan does the design polish and onboarding.

**Architecture:**
- **Location:** a Flutter app in `app/`.
- **API layer:** one `VesmoApi` interface, with an HTTP implementation that holds the access token, refreshes it once on a 401, and maps API errors to `ApiException`.
- **State:** Riverpod providers hold session, catalogue and orders state.
- **Screens:** plain widgets that read providers. Navigation is `go_router` with a bottom-tab shell (Numbers, Orders, Wallet, Account).
- **Tests:** widget and unit tests run against a hand-written `FakeVesmoApi`; no network.

**Tech Stack:**
- Flutter 3.50.2 / Dart 3.14
- `http`, `flutter_riverpod`, `go_router`, `flutter_secure_storage`, `url_launcher`, `intl`, `uuid` (latest stable versions at scaffold time; ledger the versions)
- Fonts bundled as assets: Hanken Grotesk and Archivo (SIL OFL)
- Android only (minSdk 24)

**Spec:** `docs/superpowers/specs/2026-12-08-vesmo-design.md` §11.1 (accounts), §11.2 (app screens), §8 (orders), §7 ("the price shown is the price charged"), §10 (payments). API = `backend/internal/httpapi/{catalog,auth,me,orders,payments,server}.go`.

## Global Constraints

- **Guests browse everything.** Sign-in is required only to buy or top up. The confirm sheet is where a guest is asked to sign in.
- **Credits:** customers see credits, never naira, except on the Korapay price of a pack. Integers only; no floating point for credits or kobo.
- **"The price shown is the price charged":** the buy request sends the credits the customer saw. A 409 `price_changed` shows the new `current_credits` and needs a fresh confirm.
- **One idempotency key per confirm sheet** (UUID v4, created when the sheet opens), reused on retries of that sheet.
- **Countdown** comes from the order's `expires_at` (20 minutes on real 5SIM), never a fixed 15:00. Past expiry it shows "Time's up — if no code came, your credits are on their way back."
- **Active order:** polled every 3 s while its screen is open and the order is ACTIVE; also re-polled immediately when the app returns to the foreground.
- **Tokens:**
  - Access token in memory only.
  - Refresh token in `flutter_secure_storage` (key `vesmo.refresh`).
  - Logout calls `/v1/auth/logout` and clears both.
- **API base URL:** `--dart-define=VESMO_API=…`, default `https://api.vesmo.techfamz.com`. In dev it is `http://10.0.2.2:8080` (Android emulator → host).
- **Android app id `com.techfamz.vesmo`** (owner's domain). It cannot change after the first Play upload; the owner confirms it before Plan 4.
- **App name:** "Vesmo".
- **Visual tokens** (`lib/ui/theme.dart`). The owner's reference (2026-12-10): a premium dark finance app — black background, charcoal panels, a brushed-silver card, white pill primary buttons, a floating pill menu. It replaces the earlier lilac/sea-blue colours; the layouts stay (C's chat-style list, A's SIM card).

  | Group | Values |
  |---|---|
  | Main | background `#000000`, panel `#161616`, raised `#1F1F1F`, line `#2A2A2A`, text `#F5F5F5`, muted `#8A8A8A`, faint `#5C5C5C` |
  | Primary button | white `#FFFFFF` pill with black text; secondary is a raised tile with a `#2A2A2A` border |
  | Signals | success `#3DD68C`, danger `#E5484D`, warning `#F5A524` — used only for status, never decoration |
  | Silver SIM card | brushed metal: linear gradient `#CFCFCF → #F4F4F4 → #BDBDBD → #E8E8E8` at 135°, chip `#B9B9B9` with darker lines, text `#141414` |
  | Type | Hanken Grotesk for the UI (large light-weight balance with grey decimals-style secondary part); Archivo (wide) for phone numbers and codes |
  | Navigation | floating pill bottom bar (`#1A1A1A`, 1 px `#2A2A2A` border, 28 px radius) with icon tabs; the active tab sits in a lighter `#2A2A2A` circle |
- **Copy:**
  - sentence case, plain verbs, active voice
  - errors say what happened and what to do
  - no all-caps labels
  - the API's `error.message` is shown when present
- **Out of scope here (later plans):**
  - Google sign-in, Google Play Billing and the billing-choice token
  - push notifications (FCM)
  - onboarding, design polish, app icon and splash art
  - store listing
- **Tests:** `cd app && flutter test` (no network). Analysis: `flutter analyze` must be clean.
- **Backend:** unchanged in this plan. If an API gap is found, ledger it as a ruling and add the smallest backend change with a Go test.
- **Execution:** native, TDD per step. Ledger at `.superpowers/sdd/2026-12-10-vesmo-android-app/progress.md`. Branch `android-app` off `main`.

## Review Focus

1. **The access token (15 min) expires while the customer waits for a code or opens Orders.** A single 401 triggers one refresh and a retry. If the refresh fails, the customer is signed out with a message, and on a buy attempt they return to the confirm sheet after signing in. → `refreshesOnceThenRetries` and `refreshFailureSignsOut` (Task 2).
2. **Double-tapping Buy, or the network dropping mid-buy and the customer tapping again**, creates one order. The same sheet reuses its idempotency key, and the button is disabled while the request runs. → `buyTwiceSendsSameKeyOnce` (Task 6).
3. **The app goes to the background while the customer copies the number into WhatsApp, or while paying in the browser.** On return, the active order is re-checked at once and a pending payment is checked with Korapay. → `resumeRepollsActiveOrder` (Task 7) and `resumeChecksPendingPayment` (Task 9).
4. **The price moves between showing and buying** (409 `price_changed`). The sheet shows the new price and needs another tap. No silent charge. → `priceChangedNeedsReconfirm` (Task 6).
5. **The phone clock is wrong or the order is past its expiry.** The countdown never goes negative and shows the time's-up message. Cancel is hidden once `can_cancel` is false. → `countdownClampsAtZero` (Task 7).

---

## File Structure

```
app/                                   flutter create --org com.techfamz --project-name vesmo --platforms android
  pubspec.yaml                         deps, fonts (assets/fonts/*.ttf)
  assets/fonts/                        HankenGrotesk-{Regular,Medium,SemiBold,Bold,ExtraBold}.ttf, Archivo variable or static wide weights
  lib/main.dart                        ProviderScope + VesmoApp
  lib/config.dart                      apiBase from --dart-define
  lib/format.dart                      formatCredits, formatNaira, formatCountdown, formatWhen
  lib/api/models.dart                  Service, Country, Order, Sms, Me, LedgerEntry, Pack, Payment, Tokens
  lib/api/vesmo_api.dart               abstract VesmoApi + ApiException
  lib/api/http_api.dart                HttpVesmoApi (http.Client, token refresh)
  lib/state/providers.dart             apiProvider, sessionProvider, meProvider, …
  lib/state/session.dart               SessionController (secure storage)
  lib/ui/theme.dart                    tokens + ThemeData
  lib/ui/router.dart                   go_router config, tab shell
  lib/ui/widgets/                      service_avatar.dart, sim_card.dart, error_view.dart, credits_chip.dart
  lib/ui/screens/                      home, service, confirm_sheet, order (active number), orders, wallet, account, sign_in, register, verify_email, forgot_password
  test/fake_api.dart                   FakeVesmoApi (in-memory, scripted responses, call log)
  test/*_test.dart
  README.md
```

---

### Task 1: Scaffold, theme, formatting

**Files:**
- Create: `app/` via `flutter create --org com.techfamz --project-name vesmo --platforms android app`, then `app/lib/config.dart`, `app/lib/format.dart`, `app/lib/ui/theme.dart`, `app/assets/fonts/*`, `app/test/format_test.dart`
- Modify: `app/pubspec.yaml`, `app/android/app/src/main/AndroidManifest.xml` (label "Vesmo", INTERNET permission, `usesCleartextTraffic` only in the debug manifest), root `.gitignore` (Flutter build dirs, if not covered)

**Interfaces:**
- Produces:
  - `const String apiBase` (`String.fromEnvironment('VESMO_API', defaultValue: 'https://api.vesmo.techfamz.com')`)
  - `String formatCredits(int c)` → `"1 credit"`, `"1,240 credits"`
  - `String formatNaira(int kobo)` → `"₦3,000"` for whole naira, `"₦3,000.50"` otherwise
  - `String formatCountdown(Duration d)` → `"16:48"`, `"0:05"`, clamped at `"0:00"`
  - `String formatWhen(DateTime t, {DateTime? now})` → `"Today, 14:05"`, `"Yesterday, 09:12"`, `"9 Dec, 14:05"` in local time
  - `ThemeData vesmoTheme()`; `class VesmoColors` with the token constants above; text styles `numberStyle` (Archivo, wide, tabular) and `codeStyle`

- [ ] **Step 1: Scaffold.**
  - Run the `flutter create` command above.
  - `flutter pub add http flutter_riverpod go_router flutter_secure_storage url_launcher intl uuid`
  - Download the OFL font files from the google/fonts GitHub repo into `assets/fonts/` and declare the families `HankenGrotesk` and `Archivo` in `pubspec.yaml`.
  - Set `minSdkVersion 24`.
  - Delete the counter demo and its test.
- [ ] **Step 2: Write failing tests** `test/format_test.dart`:
  - `formatCredits(1) == "1 credit"`, `formatCredits(1240) == "1,240 credits"`
  - `formatNaira(300000) == "₦3,000"`, `formatNaira(300050) == "₦3,000.50"`
  - `formatCountdown(Duration(minutes: 16, seconds: 48)) == "16:48"`, `formatCountdown(Duration(seconds: -5)) == "0:00"`
  - `formatWhen(DateTime(2026,12,10,14,5), now: DateTime(2026,12,10,18)) == "Today, 14:05"`, plus a yesterday case and an older case
- [ ] **Step 3: Run** `flutter test test/format_test.dart` — Expected: FAIL (missing functions).
- [ ] **Step 4: Implement** `format.dart` (intl `NumberFormat('#,##0')`, integer kobo maths), `config.dart` and `theme.dart`.
- [ ] **Step 5: Run** `flutter test && flutter analyze` — Expected: PASS, no issues. Then run `flutter build apk --debug` — Expected: builds.
- [ ] **Step 6: Commit** `feat(app): scaffold Flutter app with theme, fonts and formatting`

---

### Task 2: API models, client and token refresh

**Files:**
- Create: `app/lib/api/models.dart`, `app/lib/api/vesmo_api.dart`, `app/lib/api/http_api.dart`, `app/test/http_api_test.dart`, `app/test/fake_api.dart`

**Interfaces:**
- Produces (Dart; JSON keys as in the Go handlers):
  - `class ApiException implements Exception { final int status; final String code; final String message; final Map<String, dynamic> extra; }`
    - Network failure → status 0, code `network`, message `"Can't reach Vesmo. Check your connection and try again."`
  - `class Tokens { String access; DateTime accessExpiresAt; String refresh; }`
  - `class Service { slug, name, int? fromCredits, bool inStock, int countryCount, bool popular }`
  - `class Country { slug, name, iso, prefix, int credits, double? successRate, bool inStock }`
  - `class Sms { sender, text, code, DateTime receivedAt }`
  - `class Order { String id; service, country; int credits; String status; String phone; DateTime? expiresAt; DateTime createdAt; bool needsReview; bool canCancel; List<Sms> sms }` with `bool get isActive => status == 'ACTIVE'`
  - `class Me { id, email, name, bool emailVerified, int balance }`
  - `class LedgerEntry { int id; String kind; int amount; DateTime createdAt; String? orderId }`
  - `class Pack { int id; name; int credits; String badge; int korapayKobo }` (the Play price is ignored in this plan)
  - `class Payment { String id; reference; provider; status; int? creditsGranted; String? checkoutUrl; DateTime createdAt }`
  - `abstract class VesmoApi`:
    - `services({String q = '', bool popular = false, int limit = 200})`
    - `countries(String service, {String sort = 'success', String q = ''})`
    - `register(email, password, name)`, `login(email, password)` → `Tokens`
    - `logout()`, `forgotPassword(email)`, `resetPassword(email, code, newPassword)`, `verifyEmail(code)`, `resendVerification()`
    - `me()`, `ledger({int before = 0})`
    - `buy({service, country, credits, idempotencyKey})` → `Order`
    - `orders({bool activeOnly = false, int before = 0})`, `order(id)`, `cancel(id)`, `reportUsed(id)`, `done(id)`, `reportProblem(id, note)`
    - `packs()`, `startKorapay(packId)` → `Payment`, `payment(id)`, `checkPayment(id)`
    - plus `set onSignedOut(void Function() cb)` and `Future<void> restore(String refreshToken)`
  - `class HttpVesmoApi implements VesmoApi`:
    - constructor `(http.Client client, String base, {required Future<void> Function(String? refresh) saveRefresh})`
    - Authed calls add `Authorization: Bearer <access>`.
    - On a 401 from an authed call, it calls `POST /v1/auth/refresh` once (shared in-flight future, so parallel calls refresh once), saves the new refresh token, then retries the original request once.
    - If the refresh fails, it clears tokens, calls `saveRefresh(null)` and `onSignedOut`, then throws `ApiException(401, 'signed_out', 'Please sign in again.')`.
  - `test/fake_api.dart`: `class FakeVesmoApi implements VesmoApi` with public fields to script data (`services`, `countriesBySlug`, `me`, `orders`, `packs`), a `List<String> calls` log, and `Object? nextError` / per-method error queues.

- [ ] **Step 1: Write failing tests** `test/http_api_test.dart`, using `package:http/testing.dart` `MockClient`:
  - `parsesServicesAndCountries`: JSON from the Go handler shapes → models. `success_rate` null → `successRate == null`.
  - `mapsApiErrors`: a 409 body `{"error":{"code":"price_changed","message":"The price has changed.","current_credits":320}}` → `ApiException(code: 'price_changed', extra['current_credits'] == 320)`. A socket exception → status 0 with the network message.
  - `refreshesOnceThenRetries`:
    - `GET /v1/orders` answers 401, then 200.
    - `/v1/auth/refresh` answers new tokens.
    - The result is the order list, the refresh is called exactly once, the retried request carries the new access token, and the new refresh token is saved.
  - `parallelCallsShareOneRefresh`: two concurrent authed calls both get a 401 → one refresh call.
  - `refreshFailureSignsOut`: refresh answers 401 → `saveRefresh(null)` called, `onSignedOut` fired, and an `ApiException.code == 'signed_out'` is thrown.
  - `buySendsExactBody`: the body equals `{"service":"whatsapp","country":"usa","credits":302,"idempotency_key":"k1"}`.
- [ ] **Step 2: Run** `flutter test test/http_api_test.dart` — Expected: FAIL.
- [ ] **Step 3: Implement** the models (`fromJson` factories), `VesmoApi`, `HttpVesmoApi` and `FakeVesmoApi`.
- [ ] **Step 4: Run** `flutter test && flutter analyze` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(app): API models and HTTP client with one-shot token refresh`

---

### Task 3: Session and sign-in screens

**Files:**
- Create: `app/lib/state/session.dart`, `app/lib/state/providers.dart`, `app/lib/ui/screens/sign_in_screen.dart`, `register_screen.dart`, `verify_email_screen.dart`, `forgot_password_screen.dart`, `app/test/session_test.dart`, `app/test/auth_screens_test.dart`

**Interfaces:**
- Produces:
  - `abstract class TokenStore { Future<String?> read(); Future<void> write(String? v); }` and `SecureTokenStore` (flutter_secure_storage key `vesmo.refresh`)
  - `class SessionController extends Notifier<SessionState>` with `SessionState { bool signedIn; Me? me; bool restoring; String? notice }`
    - `restore()`: on start, a stored refresh token → `api.restore`, then `me()`
    - `signIn(email, password)`, `register(email, password, name)`, `signOut()`, `refreshMe()`
    - `onSignedOut` → `signedIn: false, notice: "You were signed out. Please sign in again."`
  - Providers: `apiProvider` (overridable in tests), `tokenStoreProvider`, `sessionProvider`
  - Screens:
    - **Sign in:** fields Email and Password; buttons "Sign in", "Create an account", "Forgot password?"
    - **Register:** fields Name, Email and Password (8–72 characters, shown as a hint)
    - **Verify email:** "Enter the 6-digit code we sent to {email}", a code field (digits only, max 6) and "Send a new code"
    - **Forgot password:** two steps — email, then code + new password
  - Each sign-in screen takes an optional `String? next` route and goes there on success (default: back).
  - API messages are shown under the form. Weak password / email taken / bad credentials use the API's text.

- [ ] **Step 1: Write failing tests**
  - `restoresSessionFromStoredToken` (session_test): the store holds `"r1"` → the fake `restore` is called with `"r1"`, `me` loads, `signedIn` is true.
  - `signOutClearsEverything`: `logout` is called on the API, the store is written null, `signedIn` is false.
  - `signedOutNoticeShown`: the fake fires `onSignedOut` → state notice is `"You were signed out. Please sign in again."`.
  - `signInSubmits` (widget): enter email and password, tap "Sign in" → the fake gets `login(a@x.com, password123)`; on success the navigator pops with `true`.
  - `signInShowsApiError`: the fake throws `ApiException(401,'bad_credentials','Wrong email or password.')` → the text is shown and the button is re-enabled.
  - `verifyCodeDigitsOnly`: typing `12a3456789` leaves `123456`; submit → `verifyEmail('123456')`.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `flutter test && flutter analyze` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(app): session restore, sign in, register, email verification and password reset`

---

### Task 4: App shell and home (chat-style service list)

**Files:**
- Create: `app/lib/main.dart` (replace), `app/lib/ui/router.dart`, `app/lib/ui/widgets/service_avatar.dart`, `app/lib/ui/widgets/error_view.dart`, `app/lib/ui/screens/home_screen.dart`, `app/test/home_test.dart`

**Interfaces:**
- Produces:
  - **Routes (go_router):**
    - Tab shell: `/` Numbers (home), `/orders`, `/wallet`, `/account`
    - Pushed: `/service/:slug`, `/order/:id`, `/sign-in?next=`, `/register`, `/verify-email`, `/forgot-password`
  - **Home** (direction C):
    - title "Who needs to text you?"
    - a balance line `"1,240 credits in your wallet"` when signed in, or a "Sign in" text button for guests
    - a search field "Search apps and websites" (debounced 300 ms → `services(q:)`)
    - a "Popular" section from `services(popular: true)`, then "All apps" (`services(limit: 200)`)
    - Each row: `ServiceAvatar` (circle, initial, colour from a fixed palette by slug hash), name, `"from 99 credits in 38 countries"`, or "Out of stock" greyed.
    - Tapping a row → `/service/:slug`.
  - `ErrorView({required ApiException error, required VoidCallback onRetry})` shows the message and a "Try again" button.

- [ ] **Step 1: Write failing tests** `home_test.dart`:
  - `guestSeesServicesAndSignIn`: the fake has 3 services (one out of stock) → names shown, `"from 99 credits in 38 countries"` shown, out-of-stock row shows "Out of stock", and the "Sign in" button is visible.
  - `signedInShowsBalance`: me balance 1240 → `"1,240 credits in your wallet"`.
  - `searchFiltersViaApi`: typing "tele" (after the debounce, `tester.pump(Duration(ms: 350))`) → the fake records `services(q: tele)`.
  - `tapOpensService`: tapping WhatsApp → the location is `/service/whatsapp`.
  - `errorThenRetry`: the first `services` call throws a network error → the message and "Try again" show; tapping it reloads the list.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.** Use a `NavigationBar` with tabs labelled Numbers, Orders, Wallet, Account.
- [ ] **Step 4: Run** `flutter test && flutter analyze` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(app): app shell, navigation and chat-style home`

---

### Task 5: Service screen (countries)

**Files:**
- Create: `app/lib/ui/screens/service_screen.dart`, `app/test/service_test.dart`

**Interfaces:**
- Produces the screen for `/service/:slug`:
  - Title is the service name (from the catalogue list, or the slug).
  - "Search countries" field.
  - Sort toggle: "Best success" (default) / "Lowest price" → `countries(slug, sort: 'success'|'price', q:)`.
  - Rows: country name, `"+44"` prefix, credits, success shown as `"82% success"` (rounded to whole %), or nothing when null.
  - Out-of-stock rows are listed last, greyed, labelled "Out of stock", and can't be tapped.
  - Tapping an in-stock row opens the confirm sheet (Task 6) with `(service, country)`.

- [ ] **Step 1: Write failing tests**
  - `listsCountriesWithOutOfStockLast`: the fake returns `[usa in stock, england out of stock, nigeria in stock]` → in-stock rows come before England; England shows "Out of stock" and tapping it opens nothing.
  - `sortTogglesRequest`: tap "Lowest price" → the fake records `countries(whatsapp, sort: price)`.
  - `successRateShown`: `successRate 82.4` → `"82% success"`.
  - `tapOpensConfirm`: tap USA → the sheet titled `"WhatsApp in USA"` is visible.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `flutter test && flutter analyze` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(app): service screen with country search, sort and out-of-stock last`

---

### Task 6: Confirm and buy

**Files:**
- Create: `app/lib/ui/screens/confirm_sheet.dart`, `app/test/confirm_test.dart`

**Interfaces:**
- Produces `Future<void> showConfirmSheet(BuildContext, {required Service service, required Country country})`, a modal bottom sheet showing:
  - `"WhatsApp in United Kingdom"`
  - the price `"302 credits"`
  - the line "If no code arrives in time, your credits come back automatically."
- Behaviour by state:
  - **Guest:** "Sign in to buy" → `/sign-in?next=` returning to the sheet. After sign-in the sheet stays open with the same key.
  - **Balance below the price:** "You need 62 more credits" and a "Top up" button → `/wallet`.
  - **Otherwise:** "Buy for 302 credits".
- Buy calls `buy(service, country, credits: shown, idempotencyKey: sheetKey)`. The key is created once in `initState` (uuid v4).
- On success: close the sheet, go to `/order/:id`, refresh `me`.
- Errors:

  | Code | Effect |
  |---|---|
  | `price_changed` | Show "The price is now 320 credits." and change the button to "Buy for 320 credits" (the next buy sends 320 with the same key) |
  | `no_numbers` | Show the API message plus "Try another country." |
  | `insufficient_credits` | Switch to the top-up state |
  | `too_many_active` | API message plus a "See my numbers" link → `/orders` |
  | `blocked`, `unavailable`, network | API message |

- [ ] **Step 1: Write failing tests**
  - `guestMustSignIn`: no session → "Sign in to buy" shown, no buy call; tapping it navigates to `/sign-in`.
  - `lowBalanceOffersTopUp`: balance 240, price 302 → "You need 62 more credits" and "Top up".
  - `buyTwiceSendsSameKeyOnce`:
    - The fake's `buy` waits on a completer. Tapping Buy twice → one call, and the button is disabled while pending.
    - Then the fake throws a network error, and the third tap → a second call with the same `idempotencyKey` as the first.
  - `priceChangedNeedsReconfirm`: the fake throws `price_changed` with `current_credits 320` → "The price is now 320 credits."; the next tap sends `credits: 320` with the same key; no buy call happens without that tap.
  - `successOpensOrder`: buy returns an order with id `o1` → the location is `/order/o1`.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `flutter test && flutter analyze` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(app): confirm sheet with sign-in gate, top-up prompt and safe buying`

---

### Task 7: Active number screen (SIM card)

**Files:**
- Create: `app/lib/ui/widgets/sim_card.dart`, `app/lib/ui/screens/order_screen.dart`, `app/test/order_screen_test.dart`

**Interfaces:**
- Produces:
  - `SimCard({required String phone, required String subtitle, required Duration? left})` — direction A: sea-blue card with a clipped top-right corner, gold chip, the number in Archivo wide, `"Time left"` and `formatCountdown(left)`, subtitle `"WhatsApp in United Kingdom"`. A "Copy number" icon button copies the phone (Clipboard) and shows a "Number copied" snackbar.
  - `/order/:id` screen:
    - **Loads** `order(id)`.
    - **While ACTIVE:**
      - polls every 3 s and whenever the app is resumed (`AppLifecycleListener`)
      - a 1-second ticker updates the countdown from `expiresAt - now`
    - **No SMS:** "Waiting for the code…" with a small progress indicator, and the line "Use this number on {service} now. The code will appear here."
    - **Code arrived:** "Code from {service}" with the code in Archivo large plus a "Copy" button. Every SMS's full text is listed under it, newest first.
    - **Actions:**
      - "Cancel" — only if `canCancel`; confirm dialog "Cancel this number? Your 302 credits come back."
      - "Number already used" — only ACTIVE with no SMS; confirm, then `reportUsed`.
      - "Done" — ACTIVE with an SMS; `done`.
      - "Report a problem" — when an SMS exists; a dialog with a text field, then `reportProblem`.
    - **Finished states:**
      - REFUNDED: "Refunded — 302 credits are back in your wallet."
      - FAILED: "This number couldn't be bought. Your credits were returned."
      - COMPLETED: the codes stay visible.
    - Polling stops when the order is not ACTIVE or the screen is disposed.
    - After the expiry passes and the order is still ACTIVE, the screen shows "Time's up — if no code came, your credits are on their way back." and keeps polling.

- [ ] **Step 1: Write failing tests** (fake clock: inject `DateTime Function() now` into the screen; `tester.pump` advances timers)
  - `showsSimCardAndCountdown`: `expiresAt = now + 16:48` → "16:48" and "+44 7700 900461" shown; after `pump(1s)` it shows "16:47".
  - `countdownClampsAtZero`: `expiresAt = now - 30s`, ACTIVE → "0:00" and the time's-up message; no "Cancel" when `canCancel` is false.
  - `pollsUntilCodeArrives`: the first `order()` has no SMS and the second has code 482913 → after `pump(3s)` "482913" is shown and a copy button exists; polling stops once the fake returns COMPLETED.
  - `resumeRepollsActiveOrder`: simulating `AppLifecycleState.resumed` causes an immediate `order()` call (call count +1 without a timer tick).
  - `cancelConfirms`: tap Cancel → dialog → confirm → `cancel(id)` called → the screen shows the refunded state from the response.
  - `reportProblemSendsNote`: with an SMS present, tap "Report a problem", type "not my code", send → `reportProblem(id, 'not my code')`.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `flutter test && flutter analyze` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(app): SIM-card number screen with live countdown, polling and order actions`

---

### Task 8: Orders tab

**Files:**
- Create: `app/lib/ui/screens/orders_screen.dart`, `app/test/orders_test.dart`

**Interfaces:**
- Produces `/orders`:
  - **Guest:** "Sign in to see your numbers" with a Sign in button.
  - **Signed in:**
    - an "Active" section (`orders(activeOnly: true)`), each row showing a live countdown
    - then "History": the latest 50 from `orders()`, with no paging. `GET /v1/orders` pages by an internal numeric id the customer API does not expose; paging is a later improvement.
    - Each history row: service, country, phone, status in words (Waiting for code / Code received / Refunded / Failed), the first code if any, `formatWhen(createdAt)`
    - Tapping a row → `/order/:id`
    - Pull to refresh

- [ ] **Step 1: Write failing tests**
  - `guestPrompt`: no session → "Sign in to see your numbers".
  - `activeFirstThenHistory`: the fake has one ACTIVE and two finished orders → "Active" contains the active one and "History" the others in order; a REFUNDED row reads "Refunded".
  - `codeShownInHistory`: a COMPLETED order with code 482913 → "482913" in its row.
  - `tapOpensOrder` → `/order/<id>`.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `flutter test && flutter analyze` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(app): orders tab with active numbers and history`

---

### Task 9: Wallet and Korapay top-up

**Files:**
- Create: `app/lib/ui/screens/wallet_screen.dart`, `app/lib/state/payments.dart`, `app/test/wallet_test.dart`

**Interfaces:**
- Produces `/wallet`:
  - **Guest:** sign-in prompt.
  - **Signed in:**
    - balance `"1,240 credits"`
    - "Buy credits": packs from `packs()`, each showing `"500 credits"`, badge, `"₦3,000"` and a "Buy" button
    - "History" from `ledger()`, with kinds in words: topup "Credits bought", purchase "Number bought", refund "Refund", bonus "Bonus", reversal "Payment reversed", adjustment "Adjustment"; amount ± coloured; `formatWhen`.
  - **Buy:**
    - Email not verified → a dialog "Verify your email to buy credits" → `/verify-email`.
    - Otherwise `startKorapay(packId)` → `launchUrl(checkoutUrl, mode: LaunchMode.externalApplication)` and remember the pending payment in `pendingPaymentProvider`.
  - **When the app resumes with a pending payment:** call `checkPayment(id)`.
    - succeeded → snackbar "500 credits added", refresh `me` and the ledger, clear pending
    - failed/expired → "Payment didn't go through." and clear
    - still pending → a banner "Waiting for Korapay to confirm your payment…" with a "Check again" button
  - Errors: `email_unverified` → the verify dialog; `unavailable` → the API message.

- [ ] **Step 1: Write failing tests** (inject a `Future<bool> Function(Uri) launcher` so the test can observe the URL)
  - `packsListed`: the fake has 2 packs → "500 credits", "₦3,000" and the "Best value" badge shown.
  - `unverifiedMustVerify`: `me.emailVerified false` → tapping Buy shows "Verify your email to buy credits" and makes no `startKorapay` call.
  - `buyOpensCheckout`: verified → `startKorapay(1)` is called and the launcher receives `https://checkout.korapay.com/VSM1`.
  - `resumeChecksPendingPayment`: after Buy, simulate `resumed` → `checkPayment(id)` is called; the fake returns succeeded with 500 granted → "500 credits added".
  - `stillPendingShowsBanner`: `checkPayment` returns pending → the banner and "Check again" are shown.
  - `ledgerKindsInWords`: entries topup +500 and purchase -302 → "Credits bought" "+500" and "Number bought" "-302".
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `flutter test && flutter analyze` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(app): wallet with credit packs, Korapay checkout and credit history`

---

### Task 10: Account tab

**Files:**
- Create: `app/lib/ui/screens/account_screen.dart`, `app/test/account_test.dart`

**Interfaces:**
- Produces `/account`:
  - **Guest:** "Sign in" and "Create an account" buttons.
  - **Signed in:**
    - name, email, and "Email verified" or a "Verify email" button
    - "Sign out" (confirm dialog)
  - **Always:**
    - "Help and support" → `mailto:support@techfamz.com` (constant `supportEmail` in `config.dart`; the owner can change it)
    - "Terms" → `https://vesmo.techfamz.com/terms`
    - "Privacy" → `https://vesmo.techfamz.com/privacy`
    - app version (`String.fromEnvironment('APP_VERSION', defaultValue: '0.1.0')`)
  - The signed-out notice from the session is shown as a snackbar on whichever tab is open (wired in the shell).

- [ ] **Step 1: Write failing tests**
  - `guestButtons`: no session → "Sign in" and "Create an account".
  - `signedInDetails`: me (verified) → email shown and "Email verified".
  - `signOutConfirms`: tap Sign out → confirm → the session's `signOut` is called and the guest buttons appear.
  - `supportOpensMail`: the launcher receives `mailto:support@techfamz.com`.
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `flutter test && flutter analyze` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(app): account tab with sign out, support and legal links`

---

### Task 11: Run it for real (emulator against the local backend)

**Files:**
- Create: `app/README.md`
- Modify: `app/android/app/build.gradle(.kts)` (applicationId `com.techfamz.vesmo`, versionName from pubspec), `app/android/app/src/debug/AndroidManifest.xml` (`android:usesCleartextTraffic="true"` for `http://10.0.2.2`)

- [ ] **Step 1: Build** `flutter build apk --debug` — Expected: `build/app/outputs/flutter-apk/app-debug.apk`.
- [ ] **Step 2: End-to-end on the Android emulator (manual, ledgered).**
  1. Start the backend on the dev DB with the fake-free real catalogue (it refreshes from 5SIM's public price list), with `settings set --fx-ngn 1500 --credit-value-ngn 5.50`.
  2. Create a pack via the admin API or SQL.
  3. Start an emulator (`flutter emulators --launch <id>`, creating a Pixel AVD if none exists), then run `flutter run --dart-define=VESMO_API=http://10.0.2.2:8080`.
  4. Check:
     - home lists real services
     - a service shows countries with out-of-stock last
     - register, verify the email (the code is in the backend log while SMTP is unset), and grant test credits with `vesmo credits grant`
     - the confirm sheet shows the price; buying without a 5SIM key on dev gives "temporarily unavailable" (expected)
     - Wallet lists the pack; Buy opens the browser (Korapay test checkout only if the owner has supplied a test key, otherwise the expected "unavailable" message)
     - Orders and Account work
     - signing out and back in works
  5. Take emulator screenshots (`adb exec-out screencap -p`) of home, service, confirm, wallet and account, and save them to the workspace for the owner.
- [ ] **Step 3: Run** `flutter test && flutter analyze` and the backend suite — Expected: all PASS.
- [ ] **Step 4: Commit** `feat(app): Android config, README and verified debug build`

---

## Not in this plan

- Design polish (spacing, illustrations, motion, the scratch/typing ideas) and onboarding: the next plan, after the owner reviews the working app.
- Google sign-in, Google Play Billing and the billing-choice token, FCM push: they need the Play Console app, a Firebase project and OAuth client IDs from the owner; a separate plan.
- Release signing, app icon, store listing, deployment: Plan 4.
