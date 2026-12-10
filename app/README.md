# Vesmo Android app

Flutter app for Vesmo customers: pick an app, pick a country, buy a one-time
number with credits, and watch the code arrive. Credits are bought with
Korapay (naira).

Package: `com.techfamz.vesmo` · minimum Android 7.0 (API 24).

## Run it

```sh
flutter pub get
flutter run                                              # talks to https://api.vesmo.techfamz.com
flutter run --dart-define=VESMO_API=http://10.0.2.2:8080 # local backend from the Android emulator
```

On a phone plugged in over USB (USB debugging on), forward the port and use
a profile build — compiled like release, so it starts fast:

```sh
adb reverse tcp:8080 tcp:8080
flutter build apk --profile --target-platform android-arm64 --dart-define=VESMO_API=http://127.0.0.1:8080
adb install -r build/app/outputs/flutter-apk/app-profile.apk
```

`10.0.2.2` is the emulator's address for your computer. Plain `http` is
allowed in debug and profile builds only (`android/app/src/{debug,profile}/AndroidManifest.xml`);
release builds need `https`.

Other build-time values:

| `--dart-define` | Default | |
|---|---|---|
| `VESMO_API` | `https://api.vesmo.techfamz.com` | customer API base |
| `APP_VERSION` | `0.1.0` | shown on the Account tab |

Support email, terms and privacy links are constants in `lib/config.dart`.

## Test

```sh
flutter test
flutter analyze
```

Tests use `test/fake_api.dart` (an in-memory `VesmoApi`) and never touch the
network or a browser.

## Local backend for a full run

From `backend/` (see its README): `vesmo migrate`, `vesmo settings set
--fx-ngn 1500 --credit-value-ngn 5.50`, add a pack, then `vesmo serve`. With
no SMTP configured, email verification codes are printed in the backend log.
`vesmo credits grant --email you@example.com --credits 1000 --reason test`
gives a test account credits. Without a 5SIM key buying a number answers
"temporarily unavailable"; without a Korapay key, buying credits does too.

## Layout

| Path | What |
|---|---|
| `lib/api/` | models, `VesmoApi` interface, HTTP client (token refresh, one retry) |
| `lib/state/` | session (sign-in, restore, refresh token in secure storage), payments, providers |
| `lib/ui/screens/` | Numbers (home, service, confirm), number screen, Orders, Wallet, Account, sign-in flows |
| `lib/ui/widgets/` | SIM card, panels, form parts |
| `lib/format.dart`, `lib/names.dart` | credits, naira, countdowns, dates, phone numbers, display names |

Not yet in the app: Google sign-in, Google Play Billing, push notifications,
onboarding and the design polish pass.
