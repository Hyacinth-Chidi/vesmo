# Onboarding, motion and illustrations Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the Vesmo Android app a first-launch onboarding in silver style A, iPhone-like spring motion everywhere, and style-A illustrations for empty screens and the top-up moment.

**Architecture:** Small motion primitives live in `app/lib/ui/motion/`:
- springs;
- a press wrapper;
- the page transition;
- the sheet route;
- list entrance;
- rolling numbers;
- fading tab branches.

Illustrations live in `app/lib/ui/art/`: SVG for static shapes, Flutter widgets for everything that moves. Screens adopt these pieces one concern per task. Onboarding sits in `app/lib/ui/onboarding/` as a gate above the router.

**Tech Stack:** Flutter 3.50.2, `material_ui`, `cupertino_ui` (made direct), Riverpod 3.5, go_router 18.2, flutter_svg 2.5, country_flags 4.1, flutter_test.

**Spec:** `docs/superpowers/specs/2026-12-11-onboarding-and-motion-design.md` (approved 2026-12-11). Visual reference: `.superpowers/brainstorm/1887-1796979072/content/{onboarding,motion,receiver}.html`.

## Global Constraints

**Dependencies**
- Only new dependency: `cupertino_ui: ^1.1.8` (already resolved transitively). No other packages.
- Import it with a `show` list (`CupertinoPageTransitionsBuilder`, `CupertinoSliverRefreshControl`, `CupertinoPageTransition`), because unprefixed `cupertino_ui` names clash with `material_ui`.

**What may animate**
- Only translate, scale and opacity.
- No `BackdropFilter`, and no shadows animated per frame.
- Looping art sits in a `RepaintBoundary` and its controller uses the State's vsync, so `TickerMode` stops it off screen.

**Reduce motion**
- Read `MediaQuery.disableAnimationsOf(context)` through the `reduceMotion(context)` helper (Task 1).
- When it is on:
  - springs jump to their end;
  - loops and list entrances are off;
  - sheets and screens use a plain fade.
- Haptics still fire.

**Semantics**
- Every pressable keeps the semantics of the widget it wraps (`Pressable` is a `Listener`, never a gesture detector).

**Springs**
All values use `SpringDescription.withDurationAndBounce(duration, bounce)`:

| Spring | Duration | Bounce |
|---|---|---|
| sheet | 460 ms | 0.16 |
| press | 140 ms | 0 |
| release | 340 ms | 0.38 |
| pager | 500 ms | 0.1 |
| tab | 420 ms | 0.3 |
| fade | 240 ms | 0 |
| enter | 500 ms | 0.18 |
| pop | 460 ms | 0.4 |
| digit | 500 ms | 0.24 |
| bump | 400 ms | 0.58 |

**Press scales**

| What | Scale |
|---|---|
| Rows | 0.985, plus a white highlight at 6% |
| Tiles | 0.94 |
| Buttons | 0.96 |
| Tab icons | 0.9 |
| Back button | 0.85 |

**Copy (exact)**

| Where | Text |
|---|---|
| Onboarding page 1 | "A number for every app that needs to text you." / "WhatsApp, Telegram, Google and hundreds more. Your own number stays private." |
| Onboarding page 2 | "Pick a country. The code shows up in seconds." / "See the price and how often codes arrive before you buy." |
| Onboarding page 3 | "No code? Your vCredits come back." / "Pay in naira. No code in time means an automatic refund." |
| Onboarding buttons | "Next", "Skip", "Create an account", "I have an account", "Look around first" |
| Onboarding page 2 code card | "Code from WhatsApp", "482 913", "United Kingdom, arrived in 6 seconds" |
| Onboarding page 3 pill | "+V 302 back" |
| Orders, empty | "No numbers yet" / "Numbers you get show up here, with their codes." / button "Get a number" |
| Wallet history, empty | "No payments yet" / "Top-ups, purchases and refunds show up here." |
| Help, no conversations | "No conversations yet" / "Ask about a number, a payment or your account. We reply right here." |
| Top-up received sheet | "Top-up received" / "<formatSigned(credits)> is in your wallet." / "Done" |

**Colours**
- Use `VesmoColors`.
- Silver is `VesmoColors.simSilver` with stops `[0, .38, .66, 1]`.
- Dim behind pushed screens: black at 45%.
- Sheet scrim: black at 60%.
- Sheet surface: `VesmoColors.panel` with top radius 28.

**Verification**
- `cd app && flutter analyze` must be clean.
- `cd app && flutter test` must be all green.
- Never run `dart format` on whole folders; it reformats unrelated files. Format only the files you touched.

**Commits**
- On branch `onboarding-motion`.
- Each message ends with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

**Tests**
- `pumpApp` and `pumpWith` gain `{bool motion = false}`.
- With `motion: false` they set reduce motion through `tester.platformDispatcher.accessibilityFeaturesTestValue = const FakeAccessibilityFeatures(disableAnimations: true)`, cleared in `addTearDown`. That keeps existing tests deterministic.
- Motion tests pass `motion: true`.

## Review Focus

1. **A sheet with the keyboard open** (the delete-account password). The sheet and its button stay above the keyboard. Test: Task 3 `sheetStaysAboveKeyboard`.
2. **Tapping Next quickly** on onboarding lands on the last page without skipping past it or throwing. Test: Task 12 `rapidNextStopsOnLastPage`.
3. **A balance changing its number of digits** (948 to 1,250 to 1,000,000) settles on the right grouped text. Test: Task 8 `rollsAcrossDigitCount`.
4. **Android system back during onboarding** goes to the previous page; on page 1 it leaves the app as usual. Test: Task 13 `systemBackGoesToPreviousPage`.
5. **Secure storage throwing** on some phones must never block the app: treat the error as "seen" and show home. Test: Task 13 `storeErrorSkipsOnboarding`.

---

### Task 1: Springs, reduce-motion helper and `Pressable`

**Files:**
- Create: `app/lib/ui/motion/springs.dart`, `app/lib/ui/motion/pressable.dart`
- Test: `app/test/motion_test.dart`

**Interfaces:**
- Produces:
  - `abstract final class Springs` with `static final SpringDescription` fields: `sheet, press, release, pager, tab, fade, enter, pop, digit, bump`, using the values from Global Constraints.
  - `class SpringCurve extends Curve`: `const SpringCurve(this.spring)`. It maps `t ∈ [0,1]` over the spring's settle time from 0 to 1, overshoot included. `transform(1) == 1`.
  - `Duration settleTime(SpringDescription s)`: the first time `|x−1| < 0.001` and `|v| < 0.001`, stepping 1 ms up to 3 s, for a 0→1 simulation.
  - `bool reduceMotion(BuildContext context)`.
  - `extension SpringDrive on AnimationController { TickerFuture springTo(double target, SpringDescription s, {double velocity = 0}) }`, using `animateWith(SpringSimulation(...))`.
  - `class Pressable extends StatefulWidget`: `const Pressable({super.key, required Widget child, double scale = .96, bool highlight = false, bool enabled = true})`.

- [ ] **Step 1: Write the failing tests** in `app/test/motion_test.dart`:

```dart
test('springCurveEndsAtOne', () {
  expect(SpringCurve(Springs.enter).transform(0), 0);
  expect(SpringCurve(Springs.enter).transform(1), 1);
  final peak = [for (var i = 1; i < 100; i++) SpringCurve(Springs.pop).transform(i / 100)].reduce(max);
  expect(peak, greaterThan(1), reason: 'bouncy springs overshoot');
});
testWidgets('pressableSinksAndSpringsBack', (t) async {
  await t.pumpWidget(const Directionality(textDirection: TextDirection.ltr,
      child: Center(child: Pressable(scale: .9, child: SizedBox(width: 100, height: 100)))));
  final g = await t.startGesture(t.getCenter(find.byType(Pressable)));
  await t.pump(const Duration(milliseconds: 300));
  expect(pressScale(t), closeTo(.9, .01));
  await g.up();
  await t.pumpAndSettle();
  expect(pressScale(t), 1);
});
testWidgets('pressableCancelsWhenFingerMoves', ...); // down, pump 300ms, moveBy(Offset(0, 30)), pumpAndSettle → pressScale == 1
testWidgets('pressableDoesNotScaleWhenMotionReduced', ...); // FakeAccessibilityFeatures(disableAnimations: true) → after down+300ms pressScale == 1
```

`pressScale(t)` reads the `Transform` directly under `Pressable`: `t.widget<Transform>(find.descendant(of: find.byType(Pressable), matching: find.byType(Transform)).first).transform.getMaxScaleOnAxis()`.

- [ ] **Step 2: Run `cd app && flutter test test/motion_test.dart`**. Expected: FAIL to compile (`Springs`, `Pressable` undefined).

- [ ] **Step 3: Implement `springs.dart` and `pressable.dart`.**
  - `Pressable` uses an `AnimationController.unbounded` (0 = rest, 1 = pressed).
  - `Listener.onPointerDown` → `springTo(1, Springs.press)`.
  - A pointer moving more than `kTouchSlop` from where it went down, or `onPointerUp`/`onPointerCancel` → `springTo(0, Springs.release)`.
  - Build: `Transform.scale(scale: 1 - (1 - scale) * v)` always present.
  - When `highlight`, a `DecoratedBox` with `Colors.white.withValues(alpha: .06 * v.clamp(0, 1))` over the child, clipped to the child's bounds.
  - When `reduceMotion`, the scale stays 1 (the highlight still works).

- [ ] **Step 4: Run `cd app && flutter test test/motion_test.dart`**. Expected: All tests passed!

- [ ] **Step 5: Commit**: `git add app/lib/ui/motion app/test/motion_test.dart && git commit -m "feat(app): springs and press motion"`.

---

### Task 2: App frame — no ripples, bouncy scrolling, iPhone transitions with dim

**Files:**
- Create: `app/lib/ui/app.dart`, `app/lib/ui/motion/page_transitions.dart`
- Modify:
  - `app/pubspec.yaml`: add `cupertino_ui: ^1.1.8`.
  - `app/lib/ui/theme.dart`: `vesmoTheme()`.
  - `app/lib/main.dart`: use `VesmoMaterialApp`.
  - `app/test/test_app.dart`: `pumpApp`, `pumpWith`, `motion` flag.
  - `app/test/account_test.dart`: delete `panelsShowTapRipples`.
- Test: `app/test/app_frame_test.dart`

**Interfaces:**
- Consumes: `reduceMotion` (Task 1).
- Produces:
  - `class VesmoMaterialApp extends StatelessWidget`: `const VesmoMaterialApp({super.key, required GoRouter router, TransitionBuilder? builder})`. It builds `MaterialApp.router` with title `'Vesmo'`, `debugShowCheckedModeBanner: false`, `vesmoTheme()`, `scrollBehavior: const VesmoScrollBehavior()`, `showPerformanceOverlay: const bool.fromEnvironment('VESMO_PERF')` and `builder`.
  - `class VesmoScrollBehavior extends MaterialScrollBehavior`:
    - physics: `BouncingScrollPhysics(parent: AlwaysScrollableScrollPhysics())`;
    - `buildOverscrollIndicator` returns `child`.
  - `class VesmoPageTransitionsBuilder extends PageTransitionsBuilder`:
    - Same `transitionDuration` as `CupertinoPageTransitionsBuilder`.
    - Normally, a `Stack` of Cupertino's transition and an `IgnorePointer` + `FadeTransition(key: const ValueKey('page-dim'), opacity: secondaryAnimation × 0.45)` over a black `ColoredBox`.
    - With reduce motion, `FadeTransition(opacity: animation)` only.
  - Test helpers:
    - `pumpApp(tester, c, {String location = '/', bool motion = false})`;
    - `pumpWith(tester, c, child, {bool motion = false})`;
    - `void reduceMotionFor(WidgetTester t)`.

- [ ] **Step 1: Write the failing tests** in `app/test/app_frame_test.dart`:

```dart
test('noRipples', () => expect(vesmoTheme().splashFactory, NoSplash.splashFactory));
test('androidUsesIphoneTransitions', () =>
    expect(vesmoTheme().pageTransitionsTheme.builders[TargetPlatform.android], isA<VesmoPageTransitionsBuilder>()));
testWidgets('scrollingBounces', ...); // VesmoMaterialApp page with a ListView → ScrollConfiguration.of(ctx).getScrollPhysics(ctx) is BouncingScrollPhysics
testWidgets('pushedScreenDimsTheOneBehind', (t) async {
  final r = await pumpApp(t, testContainer(FakeVesmoApi()..services_ = catalogue()), motion: true);
  await t.pumpAndSettle();
  r.push('/help');
  await t.pumpAndSettle();
  final dims = t.widgetList<FadeTransition>(find.byKey(const ValueKey('page-dim'), skipOffstage: false))
      .map((f) => f.opacity.value).toList();
  expect(dims, containsAll([closeTo(.45, .001), 0.0]));
});
testWidgets('reducedMotionFadesScreens', ...); // pumpApp(motion: false), push('/help'), pump(100ms) → find.byType(CupertinoPageTransition) findsNothing
```

- [ ] **Step 2: Run `cd app && flutter test test/app_frame_test.dart`**. Expected: FAIL to compile.

- [ ] **Step 3: Implement.**
  - `vesmoTheme()` adds:
    - `splashFactory: NoSplash.splashFactory`;
    - `highlightColor: Colors.transparent`;
    - `hoverColor: Colors.transparent`;
    - `pageTransitionsTheme: PageTransitionsTheme(builders: {TargetPlatform.android: VesmoPageTransitionsBuilder(), TargetPlatform.iOS: VesmoPageTransitionsBuilder()})`.
  - `main.dart` builds `VesmoMaterialApp(router: _router)`.
  - `pumpApp` builds `VesmoMaterialApp`.
  - `pumpWith` builds `MaterialApp(theme: vesmoTheme(), scrollBehavior: const VesmoScrollBehavior(), home: child)`.
  - With `motion == false`, both call `reduceMotionFor(tester)` first.
  - Delete `panelsShowTapRipples`: ripples are removed by design. Ledger it as a ruling.

- [ ] **Step 4: Run `cd app && flutter test`**. Expected: All tests passed! (the 84 old ones plus the new ones). Then run `flutter analyze`. Expected: No issues found!

- [ ] **Step 5: Commit**: `feat(app): iPhone transitions, bouncy scrolling, no ripples`.

---

### Task 3: Vesmo sheet (spring, drag to close, app shrinks behind)

**Files:**
- Create: `app/lib/ui/motion/sheet.dart`
- Modify:
  - `app/lib/ui/screens/confirm_sheet.dart` (`showConfirmSheet`)
  - `app/lib/ui/screens/delete_account_sheet.dart` (`showDeleteAccountSheet`)
- Test: `app/test/sheet_test.dart`

**Interfaces:**
- Consumes: `Springs.sheet`, `reduceMotion`, `SpringDrive` (Task 1).
- Produces:
  - `Future<T?> showVesmoSheet<T>(BuildContext context, {required WidgetBuilder builder, bool dismissible = true})`. It always pushes on the root navigator, so the tab bar shrinks too.
  - `class VesmoSheetRoute<T> extends PopupRoute<T>`.

- [ ] **Step 1: Write the failing tests** in `app/test/sheet_test.dart`:
  - `sheetOpensAndScrimClosesIt`: open a sheet showing `Text('Hello')`, `tapAt(const Offset(10, 10))`, `pumpAndSettle`. Expect `Hello` findsNothing.
  - `flingDownClosesSheet`: `t.fling(find.text('Hello'), const Offset(0, 300), 1500)`. Expect gone.
  - `smallDragSpringsBack`: `t.drag(find.text('Hello'), const Offset(0, 30))`. Expect still shown.
  - `appBehindShrinks` (motion: true): after opening, `t.widget<Transform>(find.byKey(const ValueKey('sheet-behind'))).transform.getMaxScaleOnAxis()` is `closeTo(.925, .001)`.
  - `accountSheetShrinksTabBarToo` (pumpApp, motion: true, signed in): open Account → Delete account. Expect `find.ancestor(of: find.byTooltip('Wallet'), matching: find.byKey(const ValueKey('sheet-behind')))` findsOneWidget.
  - `sheetStaysAboveKeyboard`: `t.view.viewInsets = const FakeViewPadding(bottom: 900)` (dpr 3, so 300 logical). The sheet has a `TextField` and a `FilledButton('Go')`. Expect `t.getBottomLeft(find.text('Go')).dy <= t.view.physicalSize.height / 3 - 300`.
  - `reducedMotionSheetFades` (motion: false): `find.byKey(const ValueKey('sheet-behind'))` findsNothing, and the sheet content is shown.

- [ ] **Step 2: Run `cd app && flutter test test/sheet_test.dart`**. Expected: FAIL to compile.

- [ ] **Step 3: Implement `sheet.dart`.**
  - **Route:**
    - `barrierColor: Colors.black.withValues(alpha: .6)`, `barrierDismissible: dismissible`, `barrierLabel: 'Close'`;
    - transition duration 460 ms, reverse 380 ms.
  - **Driving the controller:**
    - `didPush` drives the controller with `animateWith(SpringSimulation(Springs.sheet, 0, 1, 0))`.
    - Closing uses `animateBackWith(SpringSimulation(Springs.sheet, value, 0, v))`, so the status ends `dismissed` and the route finalises. Plain `animateWith` would end `completed`.
  - **Content:**
    - `Align(bottomCenter)`, then `Padding(bottom: MediaQuery.viewInsetsOf(context).bottom)`, then `Material(color: VesmoColors.panel, shape: top radius 28)`, then `SafeArea(top: false)`;
    - inside, a `Column(min)`: a grabber (38×5, radius 3, `#4A4A4A`, 10 px top, 18 px bottom) and the builder's content.
  - **Transitions:** slide from `Offset(0, 1)` by the raw (linear) animation. With reduce motion, a `FadeTransition`.
  - **Dragging:**
    - A vertical drag on the surface sets `controller.value -= dy / height`.
    - Dragging up past 1 rubber-bands: translate `-.12 × height × (1 − 1/(1 + over × 4))`.
    - On release, `v = −velocityY / height`. Close (`navigator.pop()` with that velocity) if `v < −1.4`, or if `value < .7 && v < .4`. Otherwise spring back to 1.
  - **`delegatedTransition`:**
    - Returns `child` when `reduceMotion`.
    - Otherwise an `AnimatedBuilder` on `secondaryAnimation` (t), building `Transform(key: ValueKey('sheet-behind'), alignment: Alignment.topCenter, transform: translate(0, 40t) × scale(1 − .075t))`, then `ClipRRect(radius 26t)`, then a foreground outline (white at 10% × t, 1 px).
  - **Migration:**
    - `showConfirmSheet` and `showDeleteAccountSheet` call `showVesmoSheet<void>`.
    - Drop their `showModalBottomSheet` options and any drag handle of their own.
    - Keep their content and padding.

- [ ] **Step 4: Run `cd app && flutter test`**. Expected: All tests passed! The existing confirm/account sheet tests must pass unchanged.

- [ ] **Step 5: Commit**: `feat(app): Vesmo sheets that shrink the app behind`.

---

### Task 4: Tab bar highlight and fading tab screens

**Files:**
- Create: `app/lib/ui/motion/fading_branches.dart`
- Modify:
  - `app/lib/ui/shell.dart` (tab bar)
  - `app/lib/ui/router.dart` (`StatefulShellRoute.indexedStack` becomes `StatefulShellRoute(navigatorContainerBuilder: ...)`)
- Test: `app/test/tabs_test.dart`

**Interfaces:**
- Consumes: `Springs.tab`, `Springs.fade`, `Pressable`, `reduceMotion`, `SpringDrive`.
- Produces: `class FadingBranches extends StatefulWidget`: `const FadingBranches({super.key, required int index, required List<Widget> children})`.

- [ ] **Step 1: Write the failing tests** in `app/test/tabs_test.dart`:
  - `tabHighlightSlidesToTappedTab` (motion: true):
    - tap `byTooltip('Wallet')`, then `pump(100ms)`;
    - the highlight offset `getTopLeft(byKey('tab-highlight')).dx − getTopLeft(byKey('tab-bar')).dx` is strictly between 6 and 126;
    - after `pumpAndSettle` it equals `6 + 2 * 60`.
  - `tabsCrossFade` (motion: true):
    - tap Wallet, then `pump(60ms)`;
    - both `find.text('Who needs to text you?')` and the Wallet screen's sign-in prompt text are found;
    - after `pumpAndSettle`, the home text findsNothing.
  - The existing `bottom menu switches tabs` stays green.

- [ ] **Step 2: Run `cd app && flutter test test/tabs_test.dart`**. Expected: FAIL.

- [ ] **Step 3: Implement.**
  - **Tab bar** (`ValueKey('tab-bar')`):
    - Positions as today (4 slots of 54×40, gap 6, padding 6).
    - The sliding highlight `Container(key: ValueKey('tab-highlight'), 54×40, radius 20, color 0xFF2C2C2C)` is driven by an unbounded controller whose value is the tab index (`springTo(i, Springs.tab, velocity: current)`).
    - `left = 6 + value × 60`; `scaleX = 1 + min(.3, |velocity| × .05)`.
    - Each tab is `Pressable(scale: .9)` around today's `Tooltip`/`Semantics`/`InkWell`, without the `AnimatedContainer` colour.
    - Icon colour: `VesmoColors.text` when selected, otherwise `0xFF7A7A7A`.
  - **`FadingBranches`:**
    - All children sit in a `Stack`.
    - The current child fades 0→1 with `Springs.fade`, the previous one 1→0.
    - Any child that is neither current nor fading out is `Offstage` + `TickerMode(enabled: false)`.
    - Non-current children sit in `IgnorePointer`.
    - With reduce motion, it switches instantly.
  - The router builds `FadingBranches(index: shell.currentIndex, children: children)`.

- [ ] **Step 4: Run `cd app && flutter test`**. Expected: All tests passed!

- [ ] **Step 5: Commit**: `feat(app): sliding tab highlight and fading tabs`.

---

### Task 5: Large titles and iPhone pull-to-refresh (`VesmoScrollView`)

**Files:**
- Create: `app/lib/ui/widgets/vesmo_scroll_view.dart`
- Modify: the scroll structure of `home_screen.dart`, `orders_screen.dart`, `wallet_screen.dart`, `account_screen.dart` and `service_screen.dart`. Each screen's `ListView` (and `RefreshIndicator`/`AppBar`) is replaced.
- Test: `app/test/scroll_test.dart`

**Interfaces:**
- Produces: `class VesmoScrollView extends StatelessWidget`:

```dart
const VesmoScrollView({super.key, this.title, this.titleLeading, this.showBack = false, this.onRefresh,
    required this.children, this.padding = const EdgeInsets.fromLTRB(18, 8, 18, 110)});
final String? title; final Widget? titleLeading; final bool showBack;
final Future<void> Function()? onRefresh; final List<Widget> children; final EdgeInsets padding;
```

- [ ] **Step 1: Write the failing tests** in `app/test/scroll_test.dart`. Each uses `pumpWith(motion: true)` with a `VesmoScrollView(title: 'Wallet', children: 40 rows of height 60 with text 'row $i')`.
  - `largeTitleShrinksIntoBarOnScroll`:
    - At the top, `find.byKey(ValueKey('compact-title'))` findsNothing.
    - The large title's `Opacity` is 1.
    - After `drag(find.byType(CustomScrollView), Offset(0, -300))` and `pumpAndSettle`, the compact title's `Opacity` is 1 and the large title's is 0.
  - `pullDownRefreshes`: drag `row 0` by `Offset(0, 220)`, then `pumpAndSettle`. Expect the refresh counter is 1.
  - `backButtonPops`: with `showBack: true` inside a pushed route, tap `byTooltip('Back')` then `pumpAndSettle`. Expect the route is popped.

- [ ] **Step 2: Run `cd app && flutter test test/scroll_test.dart`**. Expected: FAIL.

- [ ] **Step 3: Implement.**
  - **Structure:** `CustomScrollView` with these slivers:
    - when there is a title: a pinned `SliverPersistentHeader`; otherwise a `SliverToBoxAdapter` the height of the top safe area;
    - when there is `onRefresh`: `CupertinoSliverRefreshControl(onRefresh: onRefresh)`;
    - `SliverPadding(padding, SliverList.list(children))`.
  - **Header extents:** `minExtent = topPadding + 52`, `maxExtent = topPadding + 104`, with `t = shrinkOffset / 52`.
  - **Compact bar (52 high):**
    - when `showBack`, a back button: `Pressable(scale: .85)` with a chevron icon and tooltip `'Back'`, calling `Navigator.maybePop`;
    - a centred compact title `Text(key: ValueKey('compact-title'), style: ui(16, weight: 600))`, built only when `t > 0`, at opacity `clamp(t × 1.6 − .6)`;
    - a hairline (`VesmoColors.line`) at opacity `t`.
  - **Large title (52 high):** `Row(titleLeading, gap 12, Text(key: ValueKey('large-title'), style: ui(30, weight: 600)))` at opacity `1 − t` and scale `1 − .08t`, aligned left.
  - Background `VesmoColors.background`.
  - **Screens:**
    - Home: no title; `onRefresh` is today's callback; padding `(18, 16, 18, 110)`.
    - Orders: title `'My numbers'`; `onRefresh: _load` when signed in.
    - Wallet: title `'Wallet'`; `onRefresh` as today.
    - Account: title `'Account'`.
    - Service: title `svc.name`, `titleLeading: ServiceAvatar(slug, name, size: 34)`, `showBack: true`.
    - Guest states move into `children`.
    - Remove the `AppBar`s from these five screens.

- [ ] **Step 4: Run `cd app && flutter test`**. Expected: All tests passed! Update any existing test that relied on an `AppBar` back button; it now uses `byTooltip('Back')`. Ledger each such change.

- [ ] **Step 5: Commit**: `feat(app): large titles and iPhone pull to refresh`.

---

### Task 6: Pressing everywhere

**Files:**
- Modify: every tappable under `app/lib/ui/screens/` and `app/lib/ui/widgets/`:
  - home `_ServiceRow` and `_Tile`;
  - service `_CountryRow`;
  - orders row;
  - help row;
  - account rows;
  - support-thread send button;
  - wallet pack buttons;
  - every `FilledButton`, `OutlinedButton`, `TextButton` and `IconButton` in screens, sheets and `ErrorView`;
  - the SIM card copy button.
- Test: `app/test/press_test.dart`

**Interfaces:**
- Consumes: `Pressable` (Task 1).

- [ ] **Step 1: Write the failing tests** in `app/test/press_test.dart` (motion: true). Each asserts `find.ancestor(of: X, matching: find.byType(Pressable))` findsOneWidget, and that its `scale` matches:
  - home service row (`find.text('WhatsApp')`): `.985`, `highlight: true`;
  - home tile (`find.text('Top up')`, signed in): `.94`;
  - confirm sheet primary button: `.96`;
  - service screen back (`byTooltip('Back')`): `.85`.

- [ ] **Step 2: Run `cd app && flutter test test/press_test.dart`**. Expected: FAIL.

- [ ] **Step 3: Wrap each tappable** in `Pressable` with the scale from Global Constraints. Rows get `highlight: true`. Keep the inner `InkWell` or button, so taps and semantics are unchanged.

- [ ] **Step 4: Run `cd app && flutter test`**. Expected: All tests passed!

- [ ] **Step 5: Commit**: `feat(app): springy press on every tappable`.

---

### Task 7: Lists rise in on first load

**Files:**
- Create: `app/lib/ui/motion/entrance.dart`
- Modify:
  - `home_screen.dart`: header items, then rows, counted in order.
  - `service_screen.dart`: country rows.
  - `orders_screen.dart`: order rows.
  - `wallet_screen.dart`: history rows.
  - `help_screen.dart`: conversation rows.
- Test: `app/test/entrance_test.dart`

**Interfaces:**
- Consumes: `Springs.enter`, `SpringCurve`, `reduceMotion`.
- Produces:
  - `class EntranceGroup extends StatefulWidget`: `const EntranceGroup({super.key, required bool ready, required Widget child})`.
    - It plays once, the first time `ready` is true.
    - One linear controller over `60 + 42 × 10 ms + settleTime(Springs.enter)`.
  - `class Entrance extends StatelessWidget`: `const Entrance({super.key, required int index, required Widget child, bool rise = true})`.
    - Its local progress is `SpringCurve(Springs.enter)` over `(elapsed − (60 + 42 × index)) / settle`.
    - Opacity `clamp(p × 1.3)`; translate Y `(1 − p) × 18` when `rise`.
    - `index >= 11`, no group, or reduce motion returns `child` unchanged.

- [ ] **Step 1: Write the failing tests** in `app/test/entrance_test.dart`. Each uses an `EntranceGroup(ready: true)` around 15 `Entrance` items, each a 40-high box with text `'i$i'`.
  - `itemsRiseInOnce`:
    - at `pump()`, item 0's opacity is 0;
    - after `pump(120ms)`, item 0 > 0 and item 5 == 0;
    - after `pumpAndSettle`, all are 1;
    - rebuilding the parent (new `ready: true` widget, same State) keeps item 0 at 1 on the next frame.
  - `itemsPastElevenShowImmediately`: item 11 has no `Opacity` ancestor below the group at `pump()`.
  - `reducedMotionShowsAllAtOnce` (motion: false): item 0 has no `Opacity`.
  - `tapsWorkDuringEntrance`: item 3 is a `TextButton`. Tap at `pump()`; the callback fires.

- [ ] **Step 2: Run `cd app && flutter test test/entrance_test.dart`**. Expected: FAIL.

- [ ] **Step 3: Implement `entrance.dart`** (`EntranceGroup` exposes its animation through an `InheritedWidget`).
  - Apply it to the five screens. `ready` means the screen's list data is loaded.
  - Wrap each list `Panel` in `Entrance(index: <first row's index>, rise: false)`, so it fades in with its first row.

- [ ] **Step 4: Run `cd app && flutter test`**. Expected: All tests passed!

- [ ] **Step 5: Commit**: `feat(app): lists rise in on first load`.

---

### Task 8: Rolling balance and gain chip

**Files:**
- Create: `app/lib/ui/motion/rolling_number.dart`, `app/lib/ui/motion/gain_chip.dart`
- Modify:
  - `home_screen.dart`: the balance `Text` becomes `RollingNumber(key: ValueKey(me.id), ...)`, plus a `GainChip` on gain.
  - `wallet_screen.dart`: balance, as `RollingNumber(key: ValueKey(me.id), ...)` with no chip.
- Test: `app/test/rolling_number_test.dart`

**Interfaces:**
- Consumes: `Springs.digit`, `Springs.pop`, `reduceMotion`, `groupDigits` (`app/lib/format.dart`).
- Produces:
  - `class RollingNumber extends StatefulWidget`: `const RollingNumber(this.value, {super.key, required TextStyle style, ValueChanged<int>? onGain})`.
    - When idle (or with reduce motion), it renders exactly `Text(groupDigits(value), style: style)`.
    - While rolling, it renders a `Row(key: ValueKey('rolling'))` of digit columns.
    - `onGain(delta)` fires only when `value` increases on a later build.
  - `class GainChip extends StatefulWidget`: `const GainChip({super.key, required int amount})`.
    - It shows the `formatSigned(amount)` green pill (as in `motion.html` `.mx-refund`).
    - It pops in with `Springs.pop`, holds, and fades out by 2.4 s, all on one controller (no `Timer`), then builds `SizedBox.shrink()`.

- [ ] **Step 1: Write the failing tests** in `app/test/rolling_number_test.dart` (motion: true):
  - `firstBuildShowsNumberStill`: `RollingNumber(1250)`. Expect `find.text('1,250')` immediately, and `byKey('rolling')` findsNothing.
  - `changeRollsThenSettlesOnNewValue`: change to 948, then `pump(50ms)`. Expect `byKey('rolling')` found; after `pumpAndSettle`, `find.text('948')`.
  - `rollsAcrossDigitCount`: 948 → 1250 → 1000000, settling each time. Expect `'1,250'` then `'1,000,000'`.
  - `gainCallbackOnlyOnIncrease`: gains recorded `[302]` for 948→1250. Nothing for 1250→948, nothing on the first build.
  - `gainChipShowsThenHides`: `'+V 302'` found at `pump(300ms)`; after `pump(3s)`, findsNothing.
  - The existing home test `find.text('1,240')` stays green.

- [ ] **Step 2: Run `cd app && flutter test test/rolling_number_test.dart`**. Expected: FAIL.

- [ ] **Step 3: Implement `RollingNumber`.**
  - **Rolling:**
    - Lay out the digits of the longer of the old and new values, with commas where `groupDigits` puts them.
    - Each digit column is a `ClipRect` one line high, holding a column of digits 0–9 translated by `−digit × lineHeight`.
    - Each column springs from its old to its new digit (`Springs.digit`), starting 45 ms after the column to its left. One controller drives all columns, timed against each column's settle.
  - **Folding:** leading columns that the new value doesn't have fold away (`Align(widthFactor: 1 − fold)`, opacity `1 − fold`), with their comma.
  - When everything settles, go back to the plain `Text`.
  - **Home:**
    - The State keeps `int? _gain` and an int `_gainKey`.
    - `onGain` sets both. `GainChip(key: ValueKey(_gainKey), amount: _gain!)` is `Positioned` top-right of the balance row.

- [ ] **Step 4: Run `cd app && flutter test`**. Expected: All tests passed!

- [ ] **Step 5: Commit**: `feat(app): balance rolls like a counter`.

---

### Task 9: The code arriving

**Files:**
- Create: `app/lib/ui/motion/pop_in.dart`, `app/lib/ui/widgets/code_digits.dart`
- Modify:
  - `app/lib/ui/screens/order_screen.dart`: `_status` code branch, and arrival detection.
  - `app/lib/ui/widgets/sim_card.dart`: optional `bump` animation.
- Test: `app/test/order_screen_test.dart` (add tests)

**Interfaces:**
- Consumes: `Springs.pop`, `Springs.digit`, `Springs.bump`, `reduceMotion`.
- Produces:
  - `class PopIn extends StatefulWidget`: `const PopIn({super.key, required bool animate, required Widget child})`.
    - When `animate`, the child rises 30 px, scales `.9 → 1` and fades in once (`Springs.pop`).
    - Otherwise it shows the child still.
  - `class CodeDigits extends StatefulWidget`: `const CodeDigits(this.code, {super.key, required TextStyle style, required bool animate})`.
    - It always contains `SelectableText(code, style: style)`, which stays copyable and findable.
    - When `animate`, that text sits at opacity 0 under a `Row(key: ValueKey('code-digits'))` overlay. Each digit drops from −22 px at scale .7 (`Springs.digit`), 70 ms apart, and the overlay is removed when done.
  - `SimCard` gains `final Animation<double>? bump`: scale `1 + .03 × bump.value`.

- [ ] **Step 1: Write the failing tests** in `app/test/order_screen_test.dart`. Record haptics with `t.binding.defaultBinaryMessenger.setMockMethodCallHandler(SystemChannels.platform, ...)`, collecting the args of `HapticFeedback.vibrate` calls.
  - `codeArrivalBuzzesOnce`: replies are no code, then code, then code. After the polls, `haptics == ['HapticFeedbackType.mediumImpact']`.
  - `openingWithCodeDoesNotBuzz`: the first reply already has an SMS. Expect `haptics` empty.
  - `codeDigitsDropIn` (motion: true):
    - right after arrival, `pump(100ms)`: `byKey('code-digits')` is found;
    - after `pump(2s)`: findsNothing, and `find.text('482913')` is found.
  - Existing `pollsUntilCodeArrives` and `copy code puts it on the clipboard` stay green.

- [ ] **Step 2: Run `cd app && flutter test test/order_screen_test.dart`**. Expected: FAIL.

- [ ] **Step 3: Implement.**
  - `_OrderScreenState` keeps `bool? _hadCode`.
  - The first loaded order sets it without animating.
  - A later order with a code, when `_hadCode == false`, sets `_reveal = true`, calls `HapticFeedback.mediumImpact()`, and kicks the bump: an unbounded controller, `animateWith(SpringSimulation(Springs.bump, 0, 0, 7))`.
  - The code block (from "Code from …" through the SMS texts) is wrapped in `PopIn(animate: _reveal)`.
  - The code itself uses `CodeDigits(code, style: codeStyle(size: 40), animate: _reveal)`.

- [ ] **Step 4: Run `cd app && flutter test`**. Expected: All tests passed!

- [ ] **Step 5: Commit**: `feat(app): the code arrives with a pop, a drop and a buzz`.

---

### Task 10: Style-A art kit and empty states

**Files:**
- Create:
  - `app/assets/brands/{whatsapp,telegram,google,tiktok}.svg`
  - `app/lib/ui/art/art.dart`
  - `app/lib/ui/art/empty_art.dart`
  - `app/lib/ui/widgets/empty_state.dart`
- Modify:
  - `app/pubspec.yaml`: `flutter: assets: - assets/brands/`.
  - `orders_screen.dart`: empty and guest states.
  - `wallet_screen.dart`: empty history and guest state.
  - `help_screen.dart`: no conversations.
  - Existing tests that assert the old empty copy.
- Test: `app/test/empty_states_test.dart`

**Interfaces:**
- Produces, in `art.dart`:
  - `Floating({required Widget child, double amplitude = 8, Duration period = const Duration(milliseconds: 4600), double phase = 0, double tilt = 0})`: a sine bob plus a tilt in degrees, in a `RepaintBoundary`, static when motion is reduced.
  - `Glow({required double size, Color color = Colors.white, double opacity = .1})`.
  - `enum Brand { whatsapp, telegram, google, tiktok }`.
  - `BrandTile(Brand brand, {double size = 56})`. Colours, as mark on tile:

    | Brand | Mark | Tile |
    |---|---|---|
    | whatsapp | `#25D366` | `#0F2D1E` |
    | telegram | `#26A5E4` | `#0D2533` |
    | google | `#4285F4` | `#16213A` |
    | tiktok | `#F5F5F5` | `#242424` |

    The tile radius is `size × .3`, the mark is `size × .5`, drawn with `SvgPicture.asset('assets/brands/<name>.svg', colorFilter)`.
  - `SilverMark({double size = 186, double tilt = -8})`: `vesmoMarkSvg` with a drop shadow.
  - `FlagCoin(String iso, {double size = 62})`: `Flag(iso, size: size)` with a 3 px `#1A1A1A` ring and an outer 1.5 px `#4A4A4A` ring.
- Produces, in `empty_art.dart`: `NumbersArt()`, `CoinsArt()`, `ChatArt()`, each 236×150. The layouts are those of the `motion.html` "empty screens" panels.
- Produces, in `empty_state.dart`: `EmptyState({required Widget art, required String title, required String body, Widget? action})`.

- [ ] **Step 1: Generate the brand SVGs.**
  - Run from the repo root: `py -I -c "import gzip,json;d={x['s']:x['p'] for x in json.load(gzip.open('backend/internal/logos/simpleicons.json.gz'))};[open(f'app/assets/brands/{s}.svg','w').write(f'<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 24 24\"><path d=\"{d[s]}\"/></svg>') for s in ['whatsapp','telegram','google','tiktok']]"`.
  - Expected: four files, each containing `<path d="M`.

- [ ] **Step 2: Write the failing tests** in `app/test/empty_states_test.dart`:
  - `ordersEmptyShowsArtAndGetANumber` (signed in, no orders): `'No numbers yet'` and `'Numbers you get show up here, with their codes.'` are found. Tapping `'Get a number'` makes `currentPath == '/'`.
  - `walletHistoryEmpty`: `'No payments yet'` and its line.
  - `helpEmpty`: `'No conversations yet'` and its line.
  - `artLoopsStopWhenMotionReduced`: on the Orders empty screen with `motion: false`, `pumpAndSettle()` completes. With `motion: true`, `t.binding.hasScheduledFrame` stays true after `pump(1s)`.
  - `brandAssetsAreBundled`: `rootBundle.loadString('assets/brands/whatsapp.svg')` contains `'<path'`.

- [ ] **Step 3: Run `cd app && flutter test test/empty_states_test.dart`**. Expected: FAIL.

- [ ] **Step 4: Implement the art kit and `EmptyState`, then wire them in.**
  - Orders, signed in with no numbers at all: `EmptyState(NumbersArt, ..., action: Pressable(FilledButton('Get a number', → context.go('/'))))`.
  - Orders with active numbers but no history: keep `'Nothing finished yet.'`.
  - Guest Orders and Wallet: put the art above today's prompts (`NumbersArt` / `CoinsArt`).
  - Wallet with empty history: `CoinsArt`.
  - Help with no conversations: `ChatArt`.
  - Update existing tests that asserted the old empty sentences, and ledger the change.

- [ ] **Step 5: Run `cd app && flutter test`**. Expected: All tests passed!

- [ ] **Step 6: Commit**: `feat(app): style A art and empty screens`.

---

### Task 11: Coins into the balance coin, and the Top-up received sheet

**Files:**
- Create: `app/lib/ui/art/coin_flow.dart`, `app/lib/ui/screens/top_up_sheet.dart`
- Modify: `app/lib/ui/screens/wallet_screen.dart` (the `succeeded` branch of `_check`)
- Test: `app/test/wallet_test.dart` (update and add)

**Interfaces:**
- Consumes: `showVesmoSheet`, `Pressable`, `VCoin` look, `formatSigned`.
- Produces:
  - `class CoinFlowArt extends StatefulWidget`: `const CoinFlowArt({super.key, Widget? pill})`.
    - It is laid out in a 264×330 box (scale it with `FittedBox` at the call site).
    - It shows option B from `receiver.html`.
  - `Future<void> showTopUpReceived(BuildContext context, int credits)`.

- [ ] **Step 1: Write the failing tests** in `app/test/wallet_test.dart`:
  - Change `resumeChecksPendingPayment`: expect `'Top-up received'` and `'+V 500 is in your wallet.'` instead of the snackbar. Tap `'Done'` and `pumpAndSettle`; `'Top-up received'` findsNothing.
  - `coinFlowIsStillWhenMotionReduced`: `pumpWith(CoinFlowArt())` with `motion: false`. `pumpAndSettle()` completes.

- [ ] **Step 2: Run `cd app && flutter test test/wallet_test.dart`**. Expected: FAIL.

- [ ] **Step 3: Implement `CoinFlowArt`** with one repeating 3.3 s controller.
  - **Geometry** (in the 264×330 box):
    - path `M230 22 C 248 112, 196 168, 132 214`, drawn dotted (`#3A3A3A`, 1.5 px, dashes 3/7);
    - green glow centred at (132, 214), radius 130, at 20%;
    - big 116 px coin at (74, 156), with a ring of the same size;
    - three 42 px coins, phase-shifted by 1/3.
  - **Coin motion** at phase `u`, eased with `Cubic(.55, 0, .8, .6)`:
    - opacity goes 0 → 1 by `u = .08`;
    - scale `.9` at `.88`;
    - `.45` with opacity 0 at `1`.
  - **Arrivals** (every 1.1 s, after the first full cycle):
    - the big coin scales `1.08 → 1` over the first 35% of each 1.1 s window;
    - the ring scales `1 → 1.75` while its opacity goes `.7 → 0`.
  - `pill` sits centred at y = 292.
  - With reduce motion: the big coin and pill only.
  - **Sheet:** `showTopUpReceived` opens `showVesmoSheet` with:
    - the art at height 220;
    - `Text('Top-up received', ui(22, weight: 600))`;
    - `Text('${formatSigned(credits)} is in your wallet.', ui(14, muted))`;
    - `Pressable(FilledButton('Done'))`, which pops.
  - **Wallet:** the `succeeded` branch calls `showTopUpReceived(context, p.creditsGranted ?? 0)` when mounted, instead of the snackbar.

- [ ] **Step 4: Run `cd app && flutter test`**. Expected: All tests passed!

- [ ] **Step 5: Commit**: `feat(app): top-up received sheet with coins flowing in`.

---

### Task 12: Onboarding screen

**Files:**
- Create: `app/lib/ui/onboarding/onboarding_screen.dart`, `app/lib/ui/onboarding/onboarding_art.dart`
- Test: `app/test/onboarding_test.dart`

**Interfaces:**
- Consumes: art kit (Task 10), `CoinFlowArt` (Task 11), `Springs.pager`/`pop`/`enter`, `SpringCurve`, `Pressable`, `reduceMotion`.
- Produces:
  - `enum OnboardingExit { lookAround, createAccount, signIn }`.
  - `class OnboardingScreen extends StatefulWidget`: `const OnboardingScreen({super.key, required ValueChanged<OnboardingExit> onDone})`.
  - `class OnboardingScreenState`, public so the gate can call `bool previousPage()`. It returns false on page 1.
  - `ParallaxLayer({required int page, required double depth, required Widget child})`: offset `(page − controller.page) × width × (depth − 1)`.

- [ ] **Step 1: Write the failing tests** in `app/test/onboarding_test.dart`. Use `pumpWith(OnboardingScreen(onDone: exits.add))` on a phone-sized view (1236×2745 at dpr 3).
  - `showsThreePagesWithApprovedCopy`:
    - page 1's title and body (exact copy) are shown;
    - tap `'Next'`, `pumpAndSettle`: page 2's title;
    - tap `'Next'` again: page 3's title, `'Create an account'`, `'I have an account'` and `'Look around first'`;
    - `find.text('Skip').hitTestable()` findsNothing.
  - `swipeChangesPage`: `fling(find.byType(PageView), Offset(-300, 0), 1000)`. Expect page 2's title.
  - `buttonsReportTheirExit`:
    - Skip → `[OnboardingExit.lookAround]`;
    - on page 3, Create an account → `createAccount`;
    - I have an account → `signIn`;
    - Look around first → `lookAround`.
  - `rapidNextStopsOnLastPage`: tap Next 5 times with `pump(30ms)` between, then `pumpAndSettle`. Expect page 3's title, no exception, and `exits` empty.
  - `parallaxMovesLayersAtDifferentSpeeds` (motion: true):
    - `startGesture` on the `PageView`, `moveBy(Offset(-150, 0))`, `pump()`;
    - the dx shift of `byKey('layer-mark')` differs from the dx shift of `byKey('layer-whatsapp')` by more than 20 px.
  - `previousPageGoesBack`: on page 2, `state.previousPage()` returns true and page 1 shows. On page 1 it returns false.

- [ ] **Step 2: Run `cd app && flutter test test/onboarding_test.dart`**. Expected: FAIL.

- [ ] **Step 3: Implement.**
  - **Pager:**
    - `PageView` with `_PagerPhysics extends PageScrollPhysics`, whose `spring` getter returns `Springs.pager`. The parent is the app's bouncing physics.
    - Page opacity is `clamp(1 − |page − i| × 1.15)`.
    - Next animates to `min(2, _target + 1)` with `SpringCurve(Springs.pager)` over its settle time; `_target` is tracked so rapid taps never pass 2.
  - **Art** is laid out in a 330×340 box (scaled to width) at the `motion.html` positions and depths:
    - **Page 1:**
      - glow at (165, 170), depth .4;
      - `SilverMark` 186 at (72, 62), floating with tilt −8°, depth .6, key `layer-mark`;
      - tiles: WhatsApp 56 at (22, 44), depth 1.35, key `layer-whatsapp`; Telegram 56 at (252, 94), depth 1.6; Google 56 at (32, 244), depth 1.2; TikTok 46 at (250, 254), depth 1.5;
      - copy depth 1.
    - **Page 2:**
      - glow at (165, 160);
      - flag coins of 62: gb at (26, 58), depth 1.45; us at (98, 22), depth 1.2; fr at (170, 18), depth .85; id at (242, 52), depth 1.3;
      - code card from x 26 to 304 at top 156, depth .7;
      - WhatsApp 42 at (262, 138), depth 1.15;
      - copy depth 1.1;
      - the code digits land every time page 2 becomes current: 220 ms, then 70 ms each, from −16 px at scale .7.
    - **Page 3:** `CoinFlowArt(pill: '+V 302 back' pill)`; copy depth 1.1.
  - **Intro (page 1):** objects pop in 70 ms apart (`Springs.pop`, from +26 px at scale .55); the title and body rise 18 px from 260 ms (`Springs.enter`).
  - **Footer:**
    - dots 6 px high, width `6 + 16a`, colour lerped from `#3A3A3A` to `VesmoColors.text`;
    - Next (`Pressable` `FilledButton`, 50 high, full width) cross-fades into the page-3 group by `t = clamp(page − 1)`. The group is `Create an account` (`FilledButton`), then a `Row` of `TextButton` `I have an account`, `·`, `TextButton` `Look around first`;
    - Skip (a top-right `TextButton`) has opacity `1 − t` and sits in `IgnorePointer` when `t > .5`.
  - **Reduce motion:** no intro, no floating, and Next jumps.

- [ ] **Step 4: Run `cd app && flutter test`**. Expected: All tests passed!

- [ ] **Step 5: Commit**: `feat(app): onboarding screens in style A`.

---

### Task 13: Onboarding gate — shown once, exit into home, destinations

**Files:**
- Create: `app/lib/state/onboarding.dart`, `app/lib/ui/onboarding/onboarding_gate.dart`
- Modify:
  - `app/lib/main.dart`: `VesmoMaterialApp(router: _router, builder: (c, child) => OnboardingGate(router: _router, child: child!))`.
  - `app/test/test_app.dart`: `MemoryOnboardingStore`, and `testContainer(..., {OnboardingStore? onboarding})` defaulting to seen.
- Test: `app/test/onboarding_gate_test.dart`

**Interfaces:**
- Consumes: `OnboardingScreen`, `OnboardingExit` (Task 12), `tokenStoreProvider`, `Springs.enter`, `reduceMotion`.
- Produces:
  - `abstract class OnboardingStore { Future<bool> seen(); Future<void> markSeen(); }`.
  - `class SecureOnboardingStore implements OnboardingStore`: `FlutterSecureStorage` key `'vesmo.onboarded'`, value `'1'`.
  - `final onboardingStoreProvider = Provider<OnboardingStore>((ref) => SecureOnboardingStore());`.
  - `class OnboardingGate extends ConsumerStatefulWidget`: `const OnboardingGate({super.key, required GoRouter router, required Widget child})`.

- [ ] **Step 1: Write the failing tests** in `app/test/onboarding_gate_test.dart`. Use a helper that pumps `VesmoMaterialApp(router, builder: gate)` with the container.
  - `firstLaunchSignedOutShowsOnboarding`: unseen, no token. Expect page 1's title.
  - `seenSkipsOnboarding`: expect `'Who needs to text you?'`.
  - `signedInNeverSeesOnboarding`: unseen, but `MemoryTokenStore('r1')`. Expect home.
  - `storeErrorSkipsOnboarding`: `seen()` throws. Expect home.
  - `lookAroundMarksSeenAndShowsHome`: tap Skip, then `pumpAndSettle`. Expect home, and `store.value == true`.
  - `createAccountOpensRegister`: on page 3, tap Create an account. Expect `currentPath(router) == '/register'`. After `router.pop()`, it is `'/'`.
  - `iHaveAnAccountOpensSignIn`: expect `'/sign-in'`.
  - `systemBackGoesToPreviousPage`: Next to page 2, `await t.binding.handlePopRoute()`, `pumpAndSettle`. Expect page 1's title.

- [ ] **Step 2: Run `cd app && flutter test test/onboarding_gate_test.dart`**. Expected: FAIL.

- [ ] **Step 3: Implement the gate.**
  - **Deciding:** `show = !(await store.seen()) && (await tokenStore.read()) == null`. Any exception means `show = false`. While deciding, build a black `ColoredBox`.
  - **While showing:** build only `OnboardingScreen` (key `GlobalKey<OnboardingScreenState>`). The app child is not built yet, so home builds fresh and its entrance plays after.
  - **On exit:**
    - `store.markSeen()`, errors swallowed;
    - then a `Springs.enter` animation over a `Stack`: the app child at scale `.94 + .06p`, under the onboarding at opacity `1 − clamp(p × 1.5)` and scale `1 + .08p`;
    - when done, drop the onboarding; then `createAccount` → `router.push('/register')` and `signIn` → `router.push('/sign-in')`;
    - with reduce motion, switch instantly.
  - **System back:** the gate mixes in `WidgetsBindingObserver`. While showing, `didPopRoute` returns `key.currentState?.previousPage() ?? false`.

- [ ] **Step 4: Run `cd app && flutter test` and `flutter analyze`**. Expected: All tests passed! and No issues found!

- [ ] **Step 5: Commit**: `feat(app): onboarding gate, shown once`.

---

### Task 14: Phone check, decisions and README

**Files:**
- Create: `docs/onboarding-motion-decisions.md`
- Modify: `app/README.md` (a "Motion and onboarding" section)

- [ ] **Step 1: Build a profile APK** with `cd app && flutter build apk --profile --target-platform android-arm64 --dart-define=VESMO_API=http://127.0.0.1:8080 --dart-define=VESMO_PERF=true`. Expected: `Built build/app/outputs/flutter-apk/app-profile.apk`.

- [ ] **Step 2: Check on the phone.**
  - If `$LOCALAPPDATA/Android/Sdk/platform-tools/adb devices` lists the phone:
    - start the dev backend (`cd backend && source ~/.vesmo/dev.env && ./bin/vesmo.exe serve`, in the background);
    - run `adb reverse tcp:8080 tcp:8080`;
    - run `adb install -r` with the APK;
    - run `adb shell pm clear` on the app id from `android/app/build.gradle*`, to see onboarding as a new user.
  - Walk through:
    - onboarding swipes and every button;
    - push and edge-swipe back;
    - the confirm sheet (drag to close);
    - tabs;
    - pull to refresh;
    - the large titles.
  - With the performance overlay on, expect no sustained red bars.
  - Tune any spring that feels off in `springs.dart`, and ledger it.
  - If the phone isn't connected, ledger "phone check pending" and tell the owner.

- [ ] **Step 3: Write the docs.**
  - `docs/onboarding-motion-decisions.md`:
    - the owner's choices (A, the motion sample, B);
    - the calls from the spec;
    - every ledger ruling;
    - tuned spring values;
    - the gesture-navigation note;
    - how to see onboarding again (`adb shell pm clear` or clear the app's data);
    - `VESMO_PERF`.
  - `app/README.md`: a short "Motion and onboarding" section pointing at `lib/ui/motion`, `lib/ui/art`, `lib/ui/onboarding` and the two dart-defines.

- [ ] **Step 4: Run `cd app && flutter analyze && flutter test`**. Expected: No issues found! and All tests passed!

- [ ] **Step 5: Commit**: `docs: onboarding and motion decisions`.
