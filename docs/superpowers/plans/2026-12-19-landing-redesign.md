# Homepage Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rebuild the signed-out homepage (`landing/`, route `/`) into the approved design:
- the logo pill;
- B's split hero on computers and the rolling silver code on phones;
- the animated stage demo (mobile app and website);
- the buy panel in its own wide section;
- silver-object sections, ending in a new closing section and footer.

**Architecture:**
- Server components render all text into the static export.
- Small client components animate decorative device mockups by setting state classes from one 12-second timeline hook (`useDemoLoop`).
- CSS does every motion, with a spring `linear()` easing and the iOS curve.
- Homepage styles live in a new `app/home.css` with an `lp-` prefix. Shared styles (the pill, the header and the footer) stay in `app/globals.css`.

**Tech Stack:** Next.js 16.5 (static export), React 19, TypeScript, plain CSS, Vitest + Testing Library (jsdom).

**Spec:** `docs/superpowers/specs/2026-12-19-landing-redesign-design.md`.

**Visual reference:** `.superpowers/brainstorm/320-1797668782/content/landing-directions.html`, tab A. It is not tracked in git. Its JS builders (`phoneDevice`, `webFit`, `heroB`, `orbit`, `restA`, `stepsHTML`, `buySection`) and their CSS rules are the source for markup, sizes and colours. Port them to JSX and CSS, renaming classes to `lp-…`.

## Global Constraints

- One H1 on the page: "Virtual numbers for SMS verification". The H1 and the lead are the same elements on phones and computers.
- No new npm dependencies. No third-party scripts. No video, Lottie or images beyond `/flags/*.svg` and the API logos `AppLogo` already uses.
- No green UI colour (`test/noGreen.test.ts`). App brand logos keep their brand colours.
- Breakpoint: 900 px (`desk-only` and `phone-only` already exist in `globals.css`).
- Motion: spring `linear(0,.009,.035 2.1%,.141 4.4%,.723 12.9%,.938 16.7%,1.017 19.4%,1.043 21.8%,1.042 24.5%,1.017 30.1%,.996 37.4%,1.001 50%,1)`, and iOS `cubic-bezier(.32,.72,0,1)`.
  - Anything that moves sideways uses the iOS curve, never the spring.
  - Only `transform` and `opacity` animate.
- Reduced motion (`(prefers-reduced-motion: reduce)`): no loops, no rolling, no entrance. Final states only.
- Loops run only while their element is on screen (IntersectionObserver) and `document.visibilityState === "visible"`.
- The switch label is "Mobile app", not "Android app". Android is named only when `site.playUrl` is set.
- Commit as the repo's git user (Hyacinth-Chidi), with no Co-Authored-By trailer.

## Review Focus

1. **Reduced motion.** The stage, the hero code and the coin stacks must show still final states and never start timers. Tests in Tasks 2, 3, 5 and 8.
2. **No IntersectionObserver or matchMedia** (jsdom, old browsers). Nothing may crash. The demo stays still, and coins show without dropping. Tests in Tasks 2 and 8.
3. **Off screen or hidden tab.** The timeline must not advance. Test in Task 2.
4. **Signed-in visitor.** The landing tree unmounts, so every timer and observer is cleaned up. Test in Task 2.
5. **Packs slow or failing.** Skeleton stacks while loading. The heading and the note only on failure. Tests in Task 8.

---

## File map

| File | Responsibility |
|---|---|
| `components/VesmoMark.tsx` (modify) | add `tone?: "silver" \| "ink"` |
| `components/BrandPill.tsx` (new) | the logo pill |
| `components/SiteHeader.tsx`, `SiteFooter.tsx`, `SiteNav.tsx`, `app/SignedInHeader.tsx` (modify) | use the pill; header links |
| `test/env.ts` (new) | `stubIntersection()`, `stubMatchMedia()` for tests |
| `components/landing/demo/timeline.ts` (new) | loop constants and pure `phaseAt`, `cursorAt`, `stepAt` |
| `components/landing/demo/useDemoLoop.ts` (new) | visibility-aware loop hook, `usePrefersReducedMotion` |
| `components/landing/demo/Odometer.tsx` (new) | rolling digits |
| `components/landing/demo/brands.tsx` (new) | `BrandTile` (inline Simple Icons paths), demo data |
| `components/landing/demo/DemoPhone.tsx` (new) | the app phone, plus the phone-browser variant |
| `components/landing/demo/DemoBrowser.tsx` (new) | the website window |
| `components/landing/RollingCode.tsx` (new) | the phone hero's silver code |
| `components/landing/Hero.tsx` (new; replaces `DeskHero.tsx`) | the hero |
| `components/landing/HeroArt.tsx` (new) | computer art: orbit and the looping phone |
| `components/landing/Stage.tsx` (new; absorbs `HowItWorks.tsx`) | the demo section `#how` |
| `components/landing/WhyVesmo.tsx`, `UseCases.tsx`, `PacksSection.tsx`, `PhoneLanding.tsx`, `Faq.tsx`, `ClosingCta.tsx`, `AndroidApp.tsx`, `icons.tsx` (modify) | restyled sections |
| `components/landing/TrustStrip.tsx`, `DeskHero.tsx`, `HowItWorks.tsx` (delete) | folded into new parts |
| `app/page.tsx` (modify) | composition and order |
| `app/home.css` (new) | every `lp-` homepage style |
| `app/globals.css` (modify) | pill, header, footer; remove old homepage rules |

---

### Task 1: The logo pill and the header links

**Files:**
- Modify: `components/VesmoMark.tsx`, `components/SiteHeader.tsx`, `components/SiteFooter.tsx`, `components/SiteNav.tsx`, `components/app/SignedInHeader.tsx`, `app/globals.css`
- Create: `components/BrandPill.tsx`
- Test: `app/home.test.tsx`, `components/app/frame.test.tsx`

**Interfaces:**
- Produces:
  - `VesmoMark({ size?: number; label?: string; tone?: "silver" | "ink" })`. With "ink", the body fills `#000`, the chip stroke is `#fff` and the V fills `#fff`, with the same paths.
  - `BrandPill({ small?: boolean }): JSX.Element`, rendering `<span class="bpill[ sm]"><VesmoMark tone="ink"/><span class="bpill-name">Vesmo</span></span>`.

- [ ] **Step 1: Write the failing tests** in `app/home.test.tsx`:

```tsx
it("the header offers How it works, Prices, Apps, Questions, Sign in and Create account", async () => {
  render(<SessionProvider><SiteHeader /></SessionProvider>);
  const nav = screen.getByRole("navigation", { name: "Main" });
  expect(within(nav).getAllByRole("link").map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
    ["How it works", "/#how"], ["Prices", "/#prices"], ["Apps", "/#apps"], ["Questions", "/#questions"],
  ]);
  const home = screen.getByRole("link", { name: "Vesmo home" });
  expect(home.querySelector(".bpill .bpill-name")).toHaveTextContent("Vesmo");
  expect(home.querySelector(".bpill svg path")).toHaveAttribute("fill", "#000");
});
it("the footer brand is the logo pill", async () => { /* render Home signed out; footer .bpill has text "Vesmo" */ });
```

Replace the old header test with this one. Keep its Sign in and Create account assertions.

- [ ] **Step 2: Run the tests and check they fail.** Run `npm test -- app/home.test.tsx`. Expected: FAIL (no Apps link, no `.bpill`).
- [ ] **Step 3: Implement.**
  - Add `tone` to `VesmoMark`. Create `BrandPill`.
  - Use the pill in `SiteHeader` (inside the "Vesmo home" link), `SiteNav`, `SignedInHeader` (inside the `af-brand` link) and `SiteFooter` (replacing `<span className="brand">`).
  - Add Apps (`/#apps`) and Questions (`/#questions`) to `sh-links`. Add Apps to the phone menu.
- [ ] **Step 4: Add the CSS** to `globals.css`.
  - The pill:
    - `.bpill`: `inline-flex`; `height: 40px`; `padding: 4px 4px 4px 10px`; `gap: 7px`; `border-radius: 20px`; `background: #fff`.
    - `.bpill svg`: 24 px.
    - `.bpill-name`: `height: 32px`; `padding: 0 14px`; `border-radius: 16px`; `background: #000`; `color: #fff`; weight 800; `16.5px`; `letter-spacing: -.4px`.
  - Phones (≤ 899 px): pill 36 / 3 3 3 9 / 18, svg 22, name 30 / 0 12 / 15 at `15px`.
  - `.bpill.sm`: 30 / 3 3 3 8 / 15, svg 18, name 24 / 0 9 / 12 at `12.5px`.
  - Remove the now-unused `.foot-brand .brand` rule.
- [ ] **Step 5: Run the tests and check they pass.** Run `npm test`. Expected: all green, including `frame.test.tsx` (the signed-in header still links home).
- [ ] **Step 6: Commit.** Message: "Landing: logo pill in every header and footer; Apps and Questions links".

### Task 2: The demo timeline and the loop hook

**Files:**
- Create: `components/landing/demo/timeline.ts`, `components/landing/demo/useDemoLoop.ts`, `test/env.ts`
- Test: `components/landing/demo/timeline.test.ts`, `components/landing/demo/useDemoLoop.test.tsx`

**Interfaces:**
- Produces:
  - `LOOP_MS = 12000`.
  - `EVENTS: readonly number[] = [0,150,900,1400,1750,2400,2750,3200,3600,3950,7200,8150,9000,9800,10800]`.
  - `type Phase = "home" | "tapApp" | "countries" | "pick" | "tapBuy" | "number" | "code" | "copy" | "fade"`.
  - `phaseAt(ms: number): Phase`, with starts at 0, 900, 1400, 2400, 3200, 3600, 7200, 9000 and 10800.
  - `type Cursor = "rest" | "app" | "row" | "buy" | "copy"`.
  - `cursorAt(ms: number): Cursor`: `app` from 150, `row` from 1750, `buy` from 2750, `rest` from 3950, `copy` from 8150, and `rest` from 9800.
  - `stepAt(ms: number): 0 | 1 | 2`, splitting at 3600 and 7200.
  - `STILL_AT = 7200`, the code-arrived moment shown when motion is reduced.
  - `usePrefersReducedMotion(): boolean`, built on `useSyncExternalStore` over `matchMedia`. It returns `false` on the server and when `matchMedia` is missing.
  - `useDemoLoop(ref: RefObject<Element | null>, opts?: { paused?: boolean }): { at: number; cycle: number; still: boolean }`.
    - `at` is the start of the current event.
    - `cycle` goes up by one each time the loop wraps.
    - With reduced motion, or with no IntersectionObserver, it returns `{ at: STILL_AT, cycle: 0, still: true }`.
  - `useOnScreen(ref: RefObject<Element | null>, threshold?: number): boolean`. It is true while the element is on screen and the tab is visible, and false when there is no IntersectionObserver. `useDemoLoop` uses it, and so does `RollingCode` (Task 3).
  - In `test/env.ts`:
    - `stubIntersection(visible?: boolean): { setVisible(v: boolean): void }`;
    - `stubMatchMedia(matches: Record<string, boolean>): void`.

- [ ] **Step 1: Write the failing tests.**
  - `timeline.test.ts`: `phaseAt(0)` is "home", `phaseAt(1399)` is "tapApp", `phaseAt(3600)` is "number", `phaseAt(7199)` is "number", `phaseAt(7200)` is "code" and `phaseAt(11999)` is "fade". `cursorAt(3000)` is "buy". `stepAt(3599)` is 0, `stepAt(3600)` is 1 and `stepAt(7200)` is 2.
  - `useDemoLoop.test.tsx`, with fake timers and a probe component that renders `at` and `cycle`:
    - "advances through the events while visible": after 1400 ms, `at` is 1400; after 12,000 ms, `cycle` is 1 and `at` is 0.
    - "stands still off screen": with `setVisible(false)`, advancing 5000 ms leaves `at` at 0.
    - "stands still when the tab is hidden": stub `document.visibilityState` as "hidden" and dispatch `visibilitychange`.
    - "reduced motion shows the code moment and starts no timer": `stubMatchMedia({"(prefers-reduced-motion: reduce)": true})` gives `at === 7200`, `still === true` and `vi.getTimerCount() === 0`.
    - "no IntersectionObserver: still, no crash".
    - "unmount clears timers": `vi.getTimerCount() === 0` after unmount.
- [ ] **Step 2: Run the tests and check they fail.** Run `npm test -- components/landing/demo`. Expected: FAIL (modules missing).
- [ ] **Step 3: Implement.**
  - The pure functions look `ms` up in the tables above.
  - The hook chains one `setTimeout` to the next event boundary.
  - It observes `ref` with IntersectionObserver at threshold 0.25, and listens to `visibilitychange`.
  - It restarts the loop at 0 when it becomes visible again.
- [ ] **Step 4: Run the tests and check they pass.**
- [ ] **Step 5: Commit.** Message: "Landing: the demo's timeline and a loop that only runs on screen".

### Task 3: Odometer and the phone hero's rolling code

**Files:**
- Create: `components/landing/demo/Odometer.tsx`, `components/landing/RollingCode.tsx`
- Test: `components/landing/RollingCode.test.tsx`

**Interfaces:**
- Consumes: `usePrefersReducedMotion` (Task 2).
- Produces:
  - `Odometer({ value, className }: { value: string; className?: string })`.
    - It renders `value.length` digit windows. A space in `value` renders a gap.
    - Each window is a strip of the digits 0–9 three times. It shows strip `10 + d`, rolls to `20 + d'` (`transform .9s` spring, delayed `i * 60ms`), then snaps back to `10 + d'` with no transition.
    - The text content of `.lp-odo` is the value's digits.
  - `CODES` (exported):
    - WhatsApp: 482 913, +44 7700 900412, gb.
    - Telegram: 552 108, +1 202 555 0143, us.
    - TikTok: 730 194, +62 812 5550 1975, id.
    - Google: 618 402, +63 917 555 0148, ph.
    - Instagram: 294 716, +1 416 555 0182, ca.
  - `RollingCode()`: an `aria-hidden` block with rings, the `Odometer` and the caption "{App} code for {number}" with a `BrandTile` and a flag. It moves to the next code every 3400 ms while on screen.

- [ ] **Step 1: Write the failing tests.**
  - "shows WhatsApp's code first, then Telegram's": with fake timers and `stubIntersection(true)`, the caption is "WhatsApp code for +44 7700 900412"; after 3400 ms it contains "Telegram code for".
  - "reduced motion: one still code, no timers".
  - "decorative: aria-hidden".
- [ ] **Step 2: Run the tests and check they fail.**
- [ ] **Step 3: Implement.**
  - `RollingCode` runs its own interval, gated by `useOnScreen` (Task 2).
  - Odometer CSS goes in `home.css` (`.lp-odo`, `.lp-odo-d`, `.lp-odo-strip`), ported from the mockup's `codeHTML` and `setCode`.
  - The rings and pulse are ported from `.ha-rings`. Port `.ring` as `.lp-ring` (`.ring` would collide).
- [ ] **Step 4: Run the tests and check they pass.**
- [ ] **Step 5: Commit.** Message: "Landing: the phone hero's rolling silver code".

### Task 4: The demo devices

**Files:**
- Create: `components/landing/demo/brands.tsx`, `components/landing/demo/DemoPhone.tsx`, `components/landing/demo/DemoBrowser.tsx`
- Test: `components/landing/demo/devices.test.tsx`

**Interfaces:**
- Consumes: `phaseAt`, `cursorAt`, `Phase` (Task 2); `Odometer` (Task 3); `BrandPill` (Task 1).
- Produces:
  - `BrandTile({ app, size }: { app: "whatsapp" | "telegram" | "tiktok" | "google" | "instagram"; size: number })`. It uses inline Simple Icons paths (copy them from `vesmo-app/assets/brands/*.svg`) and the colours below.

    | App | Background | Foreground |
    |---|---|---|
    | WhatsApp | `#0e2a1a` | `#25D366` |
    | Telegram | `#0b2235` | `#2AABEE` |
    | TikTok | `#1f1f1f` | `#fff` |
    | Google | `#0e1a30` | `#4285F4` |
    | Instagram | `#2a0b18` | `#E1306C` |

  - `DemoPhone({ at, web }: { at: number; web?: boolean })`.
  - `DemoBrowser({ at }: { at: number })`.
  - Both are `aria-hidden`. Phase classes go on the root: `lp-on-ctry`, `lp-on-pick`, `lp-on-num`, `lp-on-code`, `lp-on-copy`, `lp-tshow` and `lp-fade`.
  - Content comes from the mockup's `phoneDevice(web)` and `webFit()`.
  - The countdown ticks down once a second from 19:59 during "number". With `at === STILL_AT` and no timers running, it shows 19:58.

- [ ] **Step 1: Write the failing tests.**
  - "the phone shows home, then WhatsApp's countries, then the number, then the code": render `DemoPhone` at 0, 1400, 3600 and 7200 and check for the texts "Who needs to text you?", "Pick a country. Cheapest first.", "+44 7700 900412" and "Your code is 482 913".
  - "the website on a phone has the address bar": `DemoPhone web` contains "vesmo.techfamz.com".
  - "the browser's card goes empty → waiting → code": "No active number" at 0, then "Code arrived" with "482 913" at 7200.
  - "devices are decorative": the root has `aria-hidden="true"`.
- [ ] **Step 2: Run the tests and check they fail.**
- [ ] **Step 3: Implement** both devices as presentational components. Port the CSS (`.pd*`, `.ps*`, `.pn*`, `.toast`, `.bd*`, `.bw*`, `.wcard*`, `.cursor`) into `home.css` under `lp-` names.
- [ ] **Step 4: Run the tests and check they pass.**
- [ ] **Step 5: Commit.** Message: "Landing: demo phone and browser mockups".

### Task 5: The stage section (`#how`)

**Files:**
- Create: `components/landing/Stage.tsx`
- Delete: `components/landing/HowItWorks.tsx`
- Modify: `app/page.tsx`, `app/home.css`
- Test: `components/landing/Stage.test.tsx`

**Interfaces:**
- Consumes: `useDemoLoop`, `stepAt` (Task 2); `DemoPhone`, `DemoBrowser` (Task 4).
- Produces: `Stage()`, a client component. It renders `<section id="how" className="lp-stage" aria-labelledby="lp-how-title">`, containing:
  - an `sr-only` H2, "How to receive SMS online";
  - the switch, `role="group" aria-label="Show the demo for"`, with the buttons "Mobile app" and "Website" (`aria-pressed`);
  - the devices, with `data-view="app" | "web"` on the section;
  - three `<li>` steps, each with an H3 and a `<p>`, using `HowItWorks`'s current copy word for word.
- Behaviour:
  - The view starts as "app". After mount, if `matchMedia("(min-width: 900px)")` matches, it becomes "web".
  - Each time `cycle` goes up while the switch hasn't been touched, the view flips.
  - Clicking a button sets the view and stops the automatic flip.
  - On phones, `.lp-webphone` (`DemoPhone web`) replaces the scaled browser.
  - The browser scales to fit its column with a `ResizeObserver` and a CSS variable `--fit`. It is skipped when `ResizeObserver` is missing.

- [ ] **Step 1: Write the failing tests.**
  - "keeps the keyword heading and the three steps": the H2 is "How to receive SMS online", and the H3s are "Choose the app and a country", "Use your virtual number" and "Read the SMS code here".
  - "computers start on the website": `stubMatchMedia({"(min-width: 900px)": true})` gives `data-view="web"` after mount, and the "Website" button has `aria-pressed="true"`.
  - "phones start on the app".
  - "flips after a run, until someone picks": with fake timers and `stubIntersection(true)`, after 12,000 ms the view has flipped. Clicking "Mobile app" sets "app", and after another 12,000 ms it is still "app".
  - "reduced motion: the code moment, steps all lit": every `.lp-stp` has class `done`.
- [ ] **Step 2: Run the tests and check they fail.**
- [ ] **Step 3: Implement.**
  - Write `Stage`. In `page.tsx`, replace `<HowItWorks />` with `<Stage />`, placed right after the hero.
  - Port the CSS: `.stage`, `.sw`, `.sw-cap`, `.st-dev`, `.st-web`, `.st-phone`, `.st-webphone`, `.st-steps` and `.stp`, renamed to `lp-`.
    - The inactive device sits at opacity .42.
    - The capsule glides on the iOS curve.
- [ ] **Step 4: Run the tests and check they pass.** Run `npm test`, then update `app/home.test.tsx`: the steps are now inside `#how`.
- [ ] **Step 5: Commit.** Message: "Landing: the stage demo with the mobile app and the website".

### Task 6: The hero

**Files:**
- Create: `components/landing/Hero.tsx`, `components/landing/HeroArt.tsx`
- Delete: `components/landing/DeskHero.tsx`
- Modify: `components/landing/copy.ts`, `app/page.tsx`, `app/home.css`
- Test: `app/home.test.tsx`

**Interfaces:**
- Consumes: `RollingCode` (Task 3); `DemoPhone`, `BrandTile` (Task 4); `useDemoLoop` (Task 2); `PlayButton`.
- Produces:
  - `Hero({ totals }: { totals: Totals })`, a server component: `<section className="lp-hero" aria-labelledby="lp-hero-title">`.
  - `HeroArt()`, a client component: the glow, the orbit (ten objects from the mockup's `orbit()` table, which bob up and down only) and `DemoPhone` driven by its own `useDemoLoop`.
  - `homeFigures(t)` now returns two figures: countries and "apps and websites".
- Markup order:
  - H1 `#lp-hero-title`
  - `.lp-hero-code phone-only` (`RollingCode`)
  - `p.lp-lead` (`homeLead`)
  - `.lp-hero-cta`: an `<a href="#buy" class="pill">Get a number</a>`, then `<PlayButton/>` inside a `desk-only` wrapper
  - `ul.lp-facts desk-only`: the two figures, then "No code, no charge"
  - `p.lp-note phone-only`: "No code, no charge. Refunds are automatic."
  - `HeroArt` inside a `desk-only` wrapper
- Layout: computers use a CSS grid with the text column and the art column. Phones centre the content and make the CTA full width.

- [ ] **Step 1: Update the failing tests.**
  - "one H1": unchanged.
  - The lead and figures tests: `homeFigures` returns exactly `[{value:"140+",label:"countries"},{value:"1,300+",label:"apps and websites"}]` for the full-catalog fixture used today.
  - The "Get a number" link has href `#buy`.
  - Inside the hero, "No code, no charge. Refunds are automatic." is present.
- [ ] **Step 2: Run the tests and check they fail.**
- [ ] **Step 3: Implement** `Hero` and `HeroArt`. Update `copy.ts`. In `page.tsx`, swap in `<Hero totals={index.totals} />` and remove the `.home` grid wrapper: `<main className="lp">`.
  - **Entrance**, the page's one on-load moment: the hero's children carry `.lp-rise` with `style={{"--i": n}}`. They rise 18 px from a 6 px blur to sharp over .9s on the iOS curve, delayed `n * 90ms`. CSS only. Under reduced motion, nothing moves.
- [ ] **Step 4: Run the tests and check they pass.**
- [ ] **Step 5: Commit.** Message: "Landing: B's hero on computers, the rolling code on phones".

### Task 7: The buy section, why Vesmo and uses

**Files:**
- Modify: `app/page.tsx`, `components/landing/WhyVesmo.tsx`, `components/landing/UseCases.tsx`, `components/landing/icons.tsx`, `app/home.css`
- Test: `app/home.test.tsx`

**Interfaces:**
- Consumes: `BrandTile` (Task 4).
- Produces: an `icons.tsx` `tag` icon.
- Buy section:
  - `<section id="buy" className="lp-buy">`, with a visible H2 "Get a virtual number for any app", the sub, and `.lp-buy-panel` wrapping `BuyPanel`.
  - CSS, scoped under `.lp-buy` only:
    - computers: the panel's apps and countries lists side by side; `.bp-switch` hidden;
    - every size: `.bp > .bp-title` hidden.
- Why Vesmo:
  - Classes `lp-why`, `lp-why-head` (sticky on computers), `lp-why-list` and `lp-tile` (46 px silver icon tile).
  - Copy and the Android rule unchanged.
- Uses: each item gets an `aria-hidden` `.lp-use-obj`, in this order:
  1. a mini SIM;
  2. WhatsApp and Telegram tiles;
  3. a silver "482 913";
  4. a silver tile with the tag icon.

- [ ] **Step 1: Write the failing test.** "the buy section's heading is visible and the panel's own title is not duplicated": the section `#buy` has the H2 "Get a virtual number for any app", and BuyPanel's "Buy a number" heading carries the `bp-title` class (CSS hides it). The existing "six benefits" and "four uses" tests stay.
- [ ] **Step 2: Run the tests and check they fail** (no `lp-buy` section yet).
- [ ] **Step 3: Implement** the markup and the CSS.
- [ ] **Step 4: Run the tests and check they pass.** Run `npm test`, including `BuyPanel.test.tsx`, which must not change.
- [ ] **Step 5: Commit.** Message: "Landing: wide buy section, silver tiles for why Vesmo and uses".

### Task 8: Prices as coin stacks

**Files:**
- Modify: `components/landing/PacksSection.tsx`, `app/home.css`
- Test: `components/landing/PacksSection.test.tsx`

**Interfaces:**
- Consumes: `stubIntersection` (Task 2).
- Produces: `coinCount(rank: number): number`, exported. It returns `[2,4,6,9][Math.min(rank, 3)]`. Packs are ranked by credits, ascending.
- Markup:
  - Each pack: `li.lp-pack[.best]`, containing a `div.lp-stk` with `--n` (`aria-hidden`) and N `<i style="--k:k">` coins. If there is a badge, `span.lp-badge` shows it inside the stack.
  - Under the stack: `b.lp-pv.num` (the credits), "vCredits", `.lp-pp.num` (the price), and `.lp-pa` "About N {app} numbers".
  - While loading: three skeleton stacks (`.lp-pack.sk`).
  - The section gets the class `seen` the first time it's 20 % on screen, or immediately when there is no IntersectionObserver.

- [ ] **Step 1: Write the failing tests.**
  - "stacks grow with the pack: 2, 4, 6, 9 coins": four packs (credits 500, 1200, 2500 and 5000) give coin counts `[2,4,6,9]`, read from `.lp-stk i` per pack.
  - "loading shows skeleton stacks".
  - "no IntersectionObserver: coins show without waiting", meaning the section has `seen`.
  - The existing tests (currency name, "About N WhatsApp numbers", quiet when the API fails) stay green.
- [ ] **Step 2: Run the tests and check they fail.**
- [ ] **Step 3: Implement.** Port the CSS from the mockup's `.packs`, `.stk` and `coin-drop` rules. Under reduced motion, the coins show without animating.
- [ ] **Step 4: Run the tests and check they pass.**
- [ ] **Step 5: Commit.** Message: "Landing: prices as silver coin stacks that drop in once".

### Task 9: Popular apps and countries, questions, closing section and footer

**Files:**
- Modify: `components/landing/PhoneLanding.tsx`, `components/landing/Faq.tsx`, `components/landing/ClosingCta.tsx`, `components/landing/AndroidApp.tsx`, `components/SiteFooter.tsx`, `app/page.tsx`, `app/home.css`, `app/globals.css`
- Delete: `components/landing/TrustStrip.tsx`
- Test: `app/home.test.tsx`

**Interfaces:**
- Links:
  - `page.tsx` wraps `<AppLinks/>` and `<CountryLinks/>` in `<div id="apps" className="lp-links wrap">`. Each list keeps its `<section>` and H2.
  - The rows use `lp-ln` classes and a chevron. Hrefs and the "from V x" text are unchanged.
  - `.hl-*` stays for the SEO pages.
- Questions:
  - `Faq` uses `section.lp-faq`, containing `.lp-faq-head` (H2 and "Still stuck?…") and `.lp-faq-list`.
  - Each item is a `<details>`, and the first is `open`. Its `<summary>` holds the question and a `span.lp-fq-x[aria-hidden]` plus icon.
  - Smooth opening uses `details::details-content` with `interpolate-size: allow-keywords` on `.lp-faq`.
- Closing: `ClosingCta` renders:
  - `VesmoMark size={190}` in `.lp-close-mark` (`aria-hidden`);
  - the H2;
  - "Create account" (a `SheetButton` with the `pill` class) and "See prices" (`a.pill.ghost`, linking to `#prices`);
  - `ul.lp-trust` with the four facts, each in a dark icon tile: Payments by Korapay; No code, no charge; Prices in your currency; the support mailto.
- `AndroidApp`: same logic, restyled so its points use `lp-tile`.
- Footer: CSS only, following the mockup's `.foot2`/`.f-*` values, mapped onto the existing `.foot` classes in `globals.css`.

- [ ] **Step 1: Update the failing tests.**
  - The trust-strip test becomes "the closing section lists Korapay, refunds, local prices and the support email", scoped `within` the closing section's region.
  - "the first question is open, the rest closed".
  - The order test's list stays as it is today, except that "How to receive SMS online" now comes before "Get a virtual number for any app".
- [ ] **Step 2: Run the tests and check they fail.**
- [ ] **Step 3: Implement.** Delete `TrustStrip`, and remove it from `page.tsx`.
- [ ] **Step 4: Run the tests and check they pass.**
- [ ] **Step 5: Commit.** Message: "Landing: link lists, questions, closing section and footer in the new look".

### Task 10: Cleanup and full verification

**Files:**
- Modify: `app/globals.css`, `app/page.tsx`, `app/home.test.tsx`

- [ ] **Step 1: Remove the dead homepage rules** from `globals.css`: `.home*`, `.hh*`, `.hs*`, `.hw*`, `.lb*`, `.lu*`, `.lt*`, `.lc*` and `.hq-more`, plus their rules inside the 899 px block. Keep `.l-ic` only if `AndroidApp` still uses it.
- [ ] **Step 2: Check that nothing references the removed classes.** Search for each removed class prefix in `components` and `app`. Expected: no hits outside `globals.css`.
- [ ] **Step 3: Run the gates.**
  - `npm test`: all pass.
  - `npm run typecheck`: no errors.
  - `npm run lint`: no errors.
  - `npm run build`: the export succeeds, and `out/index.html` contains "Virtual numbers for SMS verification", "How to receive SMS online" and "Questions about virtual SMS".
- [ ] **Step 4: Check the page visually.**
  - Serve `out/` and capture in real time over CDP (the `cdp-shots.cjs` approach) at 1440 × 900 and 390 × 844, at 4.8 s and 16.5 s:
    - the hero;
    - the stage in both views;
    - prices after the coin drop;
    - the questions;
    - the footer.
  - Compare against the mockup. Also check that at 320 px wide the rolling code and the pill don't overflow.
- [ ] **Step 5: Commit.** Message: "Landing: remove the old homepage styles".
