# Onboarding, motion and illustrations — decisions

Design: `docs/superpowers/specs/2026-12-11-onboarding-and-motion-design.md`.
Plan: `docs/superpowers/plans/2026-12-11-onboarding-and-motion.md`.

## Chosen by the owner (2026-12-11)

- **Illustration style A, "Silver objects".** The brushed-silver SIM-card mark,
  app tiles, flag coins and V coins on black, with a soft glow.
- **The motion sample** (`.superpowers/brainstorm/.../motion.html`):
  - iPhone push with dim;
  - sheets that shrink the app;
  - presses that sink;
  - lists rising in;
  - the sliding tab highlight;
  - big titles;
  - the code arriving with a buzz;
  - the rolling balance.
- **Coins fly into the big balance coin (option B), not into a box.** The same
  art is used on onboarding page 3 and in the "Top-up received" sheet.

## Calls made while designing (the owner can overrule)

- Onboarding shows only on a first launch by someone signed out, once per
  phone. Updating users who are signed in never see it.
- Big shrinking titles only on My numbers, Wallet, Account and the country
  screen. Other pushed screens keep their compact bar.
- "Top-up received" is a sheet instead of the old "V 500 added" snackbar.
  Refunds show the green "+V N" chip beside the balance.
- One medium haptic buzz, only when a code arrives.

## Calls made while building

- **Names.** Our springs are `VesmoSprings`, because `material_ui` already has
  a `Springs` class.
- **Screen dim.** Pushed screens use Cupertino's transition plus a 45% dim of
  the screen behind. The builder deliberately provides no "delegated"
  transition, because that would suppress the dim.
- **Sheets.**
  - They use Flutter's own route simulation hook for their springs.
  - They close with a non-bouncing spring that carries the finger's speed.
    With a bounce, the bounded route animation would stall at 0 and leave an
    invisible barrier blocking taps.
- **Tabs.** Tabs keep their 54×44 size and gain the sample's 6 px gap.
- **Press.**
  - Every tappable is wrapped in `Pressable` (47 places).
  - The support thread's number card sinks as a whole.
  - Disabled buttons don't sink, so they never look tappable.
- **Home entrance.** On home only the list rises in. The greeting and balance
  are on screen before the list data arrives, and would otherwise blink out
  and back.
- **Gain chip.** The "+V N" chip sits in the corner of the balance block, so
  it never shifts the layout or overflows a long balance.
- **SIM bump.** The SIM card bumps by about 2%; the sample's value was too
  small to see.
- **Settle time.** A spring counts as finished when movement is below a
  pixel. The strict test made animations run about a second past visible
  motion.
- **Animated wrappers.** These keep the same shape from start to finish:
  - list entrance;
  - pop-in;
  - the code digits;
  - the onboarding layers;
  - the onboarding gate.

  Swapping a wrapper away when an animation ended rebuilt its content from
  scratch. That replayed the code drop and lost state. Found and pinned by
  tests.
- **Decorative art.** Art coins are decorative and silent to screen readers.
  The `VCoin` that marks real amounts still says "vCredits".
- **Onboarding page 3.** Its buttons accept taps only once the page has fully
  arrived. "Next" and "Create an account" share a spot, so fast taps on Next
  could otherwise create an account by accident.
- **Text scaling.** The page-2 code and the "I have an account · Look around
  first" row shrink rather than overflow with very large text settings.
- **Opening sign-up or sign-in from onboarding.** Register and Sign in are
  opened one frame after the app appears. Opening them in the same frame left
  no home screen underneath to go back to.
- **Android back during onboarding.** It goes to the previous page. On page 1
  it leaves the app.
- **Storage errors.** If the phone's secure storage fails, onboarding is
  skipped. It never blocks the app.

## Springs (`app/lib/ui/motion/springs.dart`)

| Spring | Duration | Bounce | Used for |
|---|---|---|---|
| sheet | 460 ms | 0.16 | sheets opening |
| press | 140 ms | 0 | sinking under the finger |
| release | 340 ms | 0.38 | springing back |
| pager | 500 ms | 0.1 | onboarding pages |
| tab | 420 ms | 0.3 | tab highlight |
| fade | 240 ms | 0 | tab cross-fade |
| enter | 500 ms | 0.18 | list entrance, onboarding words, leaving onboarding |
| pop | 460 ms | 0.4 | code card, gain chip, onboarding objects |
| digit | 500 ms | 0.24 | code digits, rolling balance |
| bump | 400 ms | 0.58 | SIM card bump |

These are the sample's values, not yet tuned on the phone (see below).

## Good to know

- **Android gesture navigation.** On phones using it, Android's own back
  swipe owns the screen edge. Going back still works, but it doesn't follow
  the finger the way it does on iPhone. With 3-button navigation, the in-app
  edge drag works.
- **Seeing onboarding again.** Clear the app's data
  (`adb shell pm clear com.techfamz.vesmo`) or reinstall.
- **Frame timings.** `--dart-define=VESMO_PERF=true` shows the frame-timing
  overlay; see `app/README.md`.
- **Brand marks.** The WhatsApp, Telegram, Google and TikTok marks are bundled
  in `app/assets/brands/` (Simple Icons, CC0), so first launch works offline.
- **Visual check.** All three onboarding pages, the empty screens and the
  top-up sheet were rendered at 360×800 dp with the real fonts and compared
  with the approved samples.

## Still to do

- **Phone check (step 14).** The phone wasn't connected when the build
  finished. A profile APK with the frame overlay builds cleanly
  (`app-profile.apk`, 39 MB).
- **Toasts.** Replace the grey snackbars with Vesmo toasts (step 15). The
  owner picks a style from `toast.html` (A drops from the top, B rises above
  the tabs, C a centre badge).
