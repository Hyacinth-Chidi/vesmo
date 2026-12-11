# Onboarding, motion and illustrations — design

Approved by the owner on 2026-12-11 from three companion pages in
`.superpowers/brainstorm/1887-1796979072/content/`:

- `onboarding.html`: style **A, Silver objects** ("i pick A");
- `motion.html`: the working motion sample ("good", except the dark box
  the coins landed in);
- `receiver.html`: option **B**, so coins fly into the big balance coin
  ("i pick B").

Those pages are the visual reference. Where this doc and a page disagree,
this doc wins.

## Intent

The owner asked for a "next level" first impression and app feel:

- a better onboarding with real illustrations;
- "very smooth perfect iOS like animations" across the app;
- illustrations made as vector art (SVG) and used in the app.

Vesmo is a paid tool that people open in a hurry (they need a code now), so
motion must make the app feel fast and solid, never slower.

## Goals

### 1. Onboarding (first launch)

- **Who sees it:** people who aren't signed in and haven't seen it on this
  phone. Any button dismisses it for good: Skip, Look around first, Create
  an account, I have an account. Signed-in people (existing users updating
  the app) never see it.
- **Three pages, swiped or stepped with Next.** Copy as approved:
  1. "A number for every app that needs to text you."
     Body: "WhatsApp, Telegram, Google and hundreds more. Your own number
     stays private."
     Art: the silver SIM-card mark floating, tilted, with WhatsApp,
     Telegram, Google and TikTok tiles around it.
  2. "Pick a country. The code shows up in seconds."
     Body: "See the price and how often codes arrive before you buy."
     Art: four flag coins (GB, US, FR, ID), a small WhatsApp tile, and a
     code card ("Code from WhatsApp", 482 913, "United Kingdom, arrived in
     6 seconds"). The digits drop in one by one each time the page is
     reached.
  3. "No code? Your vCredits come back."
     Body: "Pay in naira. No code in time means an automatic refund."
     Art: V coins fly along a dotted arc into one big V coin. Each arrival
     gives a soft pulse and a green ring, with a "+V 302 back" pill below.
- **Motion:**
  - The pages have depth: objects nearer the viewer move faster than those
    behind, and pages fade as they slide away.
  - Page 1 opens with the objects popping in, followed by the text.
  - The dots stretch with the swipe. Skip fades out on page 3, and "Next"
    turns into "Create an account", with "I have an account · Look around
    first" under it.
  - Swiping past either end resists, like iPhone.
- **Leaving:** onboarding zooms slightly and fades out. Home grows into place
  underneath and its list rises in. "Create an account" then opens Register,
  and "I have an account" opens Sign in. Coming back from either lands on
  home.

### 2. Motion across the app

All motion runs on springs, so a gesture can be caught mid-way and settle
naturally. The values below are starting points; tune them on the phone.

1. **Opening screens.**
   - Pushed screens use the iPhone slide: the new screen comes in from the
     right while the screen behind slips left by a third and dims (black
     overlay up to 45%).
   - Dragging from the left edge goes back, following the finger.
2. **Sheets.**
   - Every bottom sheet becomes a Vesmo sheet: the confirm-number sheet,
     delete account, and the new "Top-up received" sheet.
   - It rises on a spring (0.46 s, bounce 0.16). At the same time, the whole
     app behind it, tab bar included, shrinks to 92.5%, moves down 40 px,
     rounds its corners to 26 px and gains a faint outline. A 60% black
     scrim covers it.
   - Dragging the sheet down closes it, judged by distance and fling speed.
     Pulling it up resists.
   - Sheets stay above the keyboard.
3. **Pressing.**
   - No Android ripples anywhere.
   - Tappable things sink under the finger (0.14 s) and spring back on
     release (0.34 s, bounce 0.38):

     | What | Scale |
     |---|---|
     | List rows | 0.985, plus a faint highlight |
     | Tiles | 0.94 |
     | Buttons | 0.96 |
     | Tab icons | 0.9 |
     | Back button | 0.85 |

   - The press is cancelled if the finger moves (a scroll).
4. **Lists arriving.**
   - The first time these lists load, their first 11 items rise 18 px and
     fade in, 42 ms apart (0.5 s, bounce 0.18): home, a service's
     countries, Orders, wallet history, and Help conversations.
   - A list panel fades in with its first row.
   - It never replays on refresh or scroll, and taps work during it.
5. **Tabs.**
   - The highlight slides to the tapped tab (0.42 s, bounce 0.3) and
     stretches a little on the way.
   - Tab screens cross-fade (0.24 s).
6. **Scrolling.**
   - Every scrollable bounces at the ends like iPhone, with no Android
     stretch.
   - Pull-to-refresh becomes the iPhone spinner that grows as you pull.
   - Large titles: Orders ("My numbers"), Wallet and Account show a big
     title that shrinks into a compact top bar as you scroll, with a
     hairline appearing under it.
   - The country screen does the same, with the service logo beside its
     big title.
7. **The code arriving.**
   - On the number screen, when a code arrives while the screen is open:
     - the code block springs up (0.46 s, bounce 0.4);
     - the digits drop in 70 ms apart (0.5 s, bounce 0.24);
     - the SIM card gives one bump;
     - the phone gives one medium haptic buzz.
   - Opening a number that already has its code shows it still.
8. **Balance.**
   - The home balance and the wallet balance roll digit by digit to a new
     value (0.5 s, bounce 0.24, 45 ms per digit).
   - Leading digits fold away; for example, 1,250 to 948 drops the "1,".
   - When the balance goes up, a green "+V N" chip floats up beside it for
     about two seconds.
   - The roll and the chip only show for a change while the screen is
     already showing a balance. First load, signing in and switching
     accounts show the number still.
9. **Top-up received.**
   - When a payment succeeds, a Vesmo sheet replaces today's snackbar.
   - It shows the coins-into-the-balance-coin art, "Top-up received",
     "+V 2,000 is in your wallet." and a Done button.
   - The balance rolls up behind it.

### 3. Illustrations for empty screens (style A)

| Screen | Art | Title | Line | Button |
|---|---|---|---|---|
| Orders, no numbers | SIM mark and two tiles | No numbers yet | Numbers you get show up here, with their codes. | Get a number (opens the Numbers tab) |
| Orders, guest | Same art | Today's sign-in prompt, kept | | |
| Wallet history, empty | Three V coins | No payments yet | Top-ups, purchases and refunds show up here. | |
| Wallet, guest | Coins art | Today's sign-in prompt, kept | | |
| Help, no conversations | Silver speech bubble and a dark reply bubble | No conversations yet | Ask about a number, a payment or your account. We reply right here. | |

The art floats gently. It is built from the same parts as onboarding.

## Non-goals

- Lottie or Rive animations.
- An iOS build.
- A light theme.
- Sound.
- Logo changes.
- Re-laying-out screens beyond titles, empty states and the sheets above.
- Android 14 predictive-back animations.
- Onboarding for signed-in users.
- A replay-onboarding setting.

## Anti-goals (failure even if it "works")

- Jank on the owner's Infinix X6517 (a budget Android 12 phone).
- Motion that makes anything slower to use. Taps must work during entrance
  animations, and nothing waits for an animation to finish.
- Decoration that moves all the time on working screens. Looping motion
  lives only in onboarding, the empty-state art and the top-up sheet.

## Constraints

**Performance**
- Only movement, scale and fading are animated.
- No blur (no `BackdropFilter`) and no shadows animated per frame.
- Looping art sits in a `RepaintBoundary` and stops when off screen
  (`TickerMode`).

**Accessibility**
- When the phone's "Remove animations" setting is on
  (`MediaQuery.disableAnimations`):
  - springs jump to the end;
  - loops and list entrances are off;
  - sheets and screens appear with a plain fade.
- Every pressable keeps its button semantics.

**Offline first launch**
- Onboarding needs no network, so its logos and flags are bundled:
  - the four brand marks come from Simple Icons (CC0), the same source the
    backend uses;
  - flags come from `country_flags`.

**Project rules**
- Flutter 3.50.2 with `material_ui`.
- `cupertino_ui` becomes a direct dependency; `material_ui` already depends
  on it.
- No other new packages.

**Android gesture navigation**
- On phones using gesture navigation, the system back swipe owns the screen
  edge. Going back still works; it just won't follow the finger.
  3-button navigation gets the full drag.

## Approaches

**Illustrations**
1. **Layered vector art animated in Flutter (chosen).**
   - Static shapes are SVG (`flutter_svg`): the SIM mark, the speech
     bubble, the brand marks.
   - Coins, cards, flags and glows are Flutter widgets.
   - Every layer can move on its own for parallax, popping in and coin
     arcs.
   - Sharp at any size and a small download.
   - This matches the owner's "make it in HTML, use it as SVG".
2. **Lottie or Rive files.** Needs a separate animation editor, adds a
   runtime package and bigger assets, and can't share the app's live data
   or gestures.
3. **Pre-rendered video or GIF.** Heavy and blurry on high-density screens,
   and parallax and swiping are impossible.

**Motion**
1. **Flutter's own pieces plus small Vesmo widgets (chosen).**
   - The iPhone page transition and back swipe come from `cupertino_ui`.
   - Springs use `SpringDescription.withDurationAndBounce`.
   - A custom sheet route uses the router's "delegated transition" to
     shrink the app behind it. Material page routes accept that.
2. **A motion package (for example `flutter_animate`).** Built on timelines,
   not gestures or springs, and adds a dependency for things Flutter already
   has.

## Decided with the owner

- Style A, Silver objects.
- The motion sample as shown.
- Coins fly into the big balance coin (B), not a box.
- The same art for the "Top-up received" moment.
- Copy as approved.

## Calls I made (the owner can overrule)

- Onboarding only for signed-out first launches; shown once per phone.
- Large titles on the tab screens and the country screen only. Other pushed
  screens (number, help, sign-in) keep their compact bar.
- "Top-up received" becomes a sheet instead of the snackbar. Refunds show
  only the "+V N" chip.
- Medium haptic only on code arrival. No haptics on tabs or buttons.
- Spring values as listed, to be tuned on the phone.

## Left to the builder

- Code structure and file names.
- The exact Flutter composition of each illustration, following the mockups.
- Test design.
- Keeping all current behaviour and tests passing. Update the ones that
  assert ripples or the top-up snackbar.

## How we'll know it's done

- `flutter analyze` is clean.
- All existing tests pass, updated where behaviour changed on purpose.
- New tests cover:
  - onboarding shown once, and each button's destination;
  - sheet drag-to-close;
  - press scale;
  - the rolling balance's final value;
  - the code-arrival haptic;
  - reduced motion;
  - the empty states.
- On the owner's Infinix, in a profile build, with the performance overlay
  on: onboarding swipes, screen pushes, back swipes and sheets show no
  sustained red frames.
