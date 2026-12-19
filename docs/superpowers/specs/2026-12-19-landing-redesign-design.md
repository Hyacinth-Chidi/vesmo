# Homepage redesign: the stage, silver objects and the logo pill

Date: 2026-12-19. Status: approved. The owner picked the mockup and said "go ahead and build it".
Mockup: `.superpowers/brainstorm/320-1797668782/content/landing-directions.html`, tab A. It is not tracked in git; open it in a browser to see the motion.

## Why

The owner thinks the homepage (`landing/`, route `/`) looks plain. They want it to look professional and futuristic, and to show at a glance what Vesmo does: an animated mockup of the app and the website doing the job, placed right under the hero.

The readers are first-time visitors deciding whether to trust Vesmo with a sign-up code, and Google: this page is the main search landing page.

## Goals

- The first screen says what Vesmo is and shows it working.
- Under the hero, a demo shows the mobile app and the website each doing the whole job: pick the app, pick the country, buy, get the number, the code arrives, copy it.
- The whole page uses the "silver objects on black" look the app already has.
- The page stays strong for search: one H1, the same text on phones and computers, real text in the static HTML, and no third-party scripts.
- The page stays fast:
  - no animation library, video or Lottie;
  - loops stop when off screen or when the tab is hidden;
  - visitors who ask for reduced motion get still frames.

## Non-goals

- Signed-in customers still get the shop (`HomeShell` → `AppFrame` + `NumbersView`). Only its header logo changes.
- The virtual-number pages and the legal pages keep their layouts. They only pick up the shared header and footer changes: the logo pill, and the Apps and Questions links.
- No pricing decisions. Packs still come live from the API.
- Android is still named only once the Play listing exists (`site.playUrl`). This is an existing rule.

## Anti-goals (a failure even if it works)

- A heavy or janky page: big JavaScript, video, layout shift, or loops burning the CPU off screen.
- Different text for phones and computers, or text that exists only inside the animation.
- Boxy card grids, a green success colour, or anything that overshoots sideways.

## Constraints

- **Stack:** Next.js 16.5 static export, React 19, and hand-written CSS in `app/globals.css`.
  - Read `node_modules/next/dist/docs/` before writing code (`landing/AGENTS.md`).
  - Tests use Vitest with Testing Library under jsdom.
- **SEO rules** from `2026-12-16-web-version-design.md`:
  - one H1, "Virtual numbers for SMS verification";
  - catalog figures come from the build;
  - the same text on phones and computers;
  - no third-party scripts on signed-out pages;
  - self-hosted fonts.
- **Shared classes.** The virtual-number pages use `.sec`, `.faq`, `.hl-list` and `.hl-link`, and every landing page uses `.sh`, `.brand` and `.foot`.
  - New homepage styles use an `lp-` prefix.
  - Shared styles change only where this design says so: the logo pill, the header links and the footer.
- **The owner's taste** (memory, 2026-12-11 to 2026-12-19):
  - silver objects on black with a soft glow;
  - iPhone-style springs;
  - no boxy containers;
  - no green;
  - no sideways overshoot or shaking;
  - one corner radius for elements in the same row;
  - skeleton loaders.
- **Breakpoint:** 900 px, the existing split between phones and computers.

## Approaches considered (how it is built)

1. **Plain CSS plus a small client timeline: chosen.**
   - The devices are real HTML and CSS components.
   - One small hook runs a 12-second timeline and sets a phase.
   - CSS does the motion, with a spring `linear()` easing and the iOS curve.
   - There are no new dependencies. Everything stays sharp at any size, the text stays real, and the JavaScript added is a few KB.
2. **A motion library such as `motion`.** Its orchestration API is nicer, but it adds roughly 30 to 60 KB to the signed-out page, and CSS can produce the same springs.
3. **Video or Lottie of the demo.** This is the quickest to author, but it is heavy, soft at some sizes, can't use the live catalog, and hurts first paint on phones.

The owner handed over the how ("go ahead and build it"), so this is my call: approach 1.

## The page, top to bottom (signed out)

1. Header
2. Hero
3. Demo, called the stage (`#how`)
4. Buy a number (`#buy`)
5. Why Vesmo
6. What people use Vesmo for
7. Prices (`#prices`)
8. Popular apps and countries (`#apps`)
9. Android section, once the app is on Google Play
10. Questions (`#questions`)
11. Closing call to action, with the trust facts
12. Footer

`TrustStrip` stops being its own section. Its four facts move into the closing section. `HowItWorks` becomes the stage's steps.

### 1. Header (`SiteHeader`; every landing page)

- **Logo pill** (owner, 2026-12-19). A white pill holds the mark and an inner black pill with "Vesmo" in white.
  - The mark is drawn "ink": a black SIM body with a white chip frame and V. The paths are the same as `VesmoMark`.
  - Size: 40 px tall with a 20 px radius on computers, and 36 px tall with an 18 px radius on phones. This matches Sign in and Create account.
  - The inner pill is 32 px (30 px on phones), and its radius is the outer radius minus the padding.
  - One `BrandPill` component draws it for `SiteHeader`, `SiteFooter`, `SiteNav` and `SignedInHeader`, so the brand is the same everywhere. The link's accessible name stays "Vesmo home".
- **Computers:**
  - Links: How it works (`/#how`), Prices (`/#prices`), Apps (`/#apps`), Questions (`/#questions`).
  - Buttons: Sign in, an outlined pill; Create account, a white pill.
- **Phones:**
  - The pill, Sign in as a white pill, and a round menu button.
  - The menu holds How it works, Prices, Apps, Questions and Create account.
- **Signed in:** the existing "My numbers" behaviour is unchanged.

### 2. Hero (one section, one H1)

- **Computers (≥ 900 px; owner: "replace A's desktop hero with B's").** Two columns.
  - Left column:
    - the H1;
    - the lead, from `homeLead`;
    - "Get a number", a white pill linking to `#buy`;
    - the Google Play button: "Coming soon on Google Play" until `NEXT_PUBLIC_PLAY_URL` exists;
    - a row of facts: **140+** countries, **1,300+** apps and websites, No code, no charge.
  - Right column: a phone running the app demo, with silver objects floating around it.
    - The objects are app tiles for WhatsApp, Telegram, TikTok, Google and Instagram, flag coins, and V coins.
    - They bob up and down only. The far ones are smaller and blurred.
    - A soft white glow sits behind the phone.
- **Phones (< 900 px; owner: "don't change anything for mobile in A"):**
  - the H1, centred;
  - a giant silver code that rolls like an odometer to a new code every 3.4 s;
    - it cycles WhatsApp UK, Telegram US, TikTok ID, Google PH and Instagram CA;
    - a caption reads "{App} code for {number} {flag}";
    - concentric rings pulse once when each code lands;
  - the lead;
  - "Get a number", a full-width white pill;
  - the note "No code, no charge. Refunds are automatic."
- **Shared DOM.** The H1 and the lead are the same elements on both sizes; CSS arranges them. The CTAs, facts row and note follow the existing pattern: some are only for computers and some only for phones. The phone, the floating objects and the rolling code are `aria-hidden`.
- **Figures.** `homeFigures` keeps countries and apps. "Numbers in stock" is dropped: it read as "16B" and isn't in the design.

### 3. Demo stage (`#how`)

- **Heading.** A visually hidden H2, "How to receive SMS online", keeps the heading order and the keyword.
- **The switch.** "Mobile app" and "Website" sit on a dark capsule track, and a #2C2C2C capsule glides under the chosen one. The buttons use `aria-pressed`.
  - The label is "Mobile app", not "Android app" (owner, 2026-12-19).
- **Computers.** Both devices are on stage; the chosen one sits in front and bright, the other behind and dimmed.
  - **Browser window** (about 860 × 540, scaled to fit). It shows the website at vesmo.techfamz.com:
    - a header with the pill, the balance with Top up, and the avatar;
    - a left panel, "Buy a number", that slides to WhatsApp's countries;
    - a right panel, "Your numbers": a SIM card (empty → number → code) and a list of earlier numbers;
    - the toast drops from the top;
    - a cursor moves and clicks.
  - **Phone** (300 × 620). It shows the Android app's screens, in this order:
    - home: greeting, balance, actions and search;
    - WhatsApp's countries, pushed in iOS-style;
    - a "Buy for V 99" pill;
    - a sheet with the SIM card and a countdown;
    - the toast "Your code is 482 913";
    - the code rolls onto the card's page;
    - Copy, then a "Copied" toast.
- **Phones.** One device at a time, phone-sized: either the app, or a phone-sized browser with the vesmo.techfamz.com bar showing the website's phone layout.
- **Starting view.**
  - Computers start on Website, because the hero already plays the app. This is my call, and the owner saw it.
  - Phones start on Mobile app.
  - After each 12-second run the view flips. Tapping the switch picks a view and stops the automatic flip.
- **Steps.** These are `HowItWorks`'s current copy, so the keyword text is unchanged:
  1. Choose the app and a country
  2. Use your virtual number
  3. Read the SMS code here

  Each step has a bar that fills during its phase, and the active step's text brightens.
- **Timeline** (ms within a 12,000 ms loop):

  | Time | Event |
  |---|---|
  | 0 | home |
  | 900 | tap the app |
  | 1400 | countries |
  | 2400 | pick a country (the Buy pill appears) |
  | 3200 | tap Buy |
  | 3600 | the number (sheet or card) |
  | 7200 | the code arrives (toast and odometer roll) |
  | 9000 | copy ("Copied" toast) |
  | 10800 | fade |
  | 12000 | the loop starts again |

  Step 1 runs from 0 to 3600, step 2 from 3600 to 7200, and step 3 from 7200 to 12000.
- **When it runs.** Only while the stage is on screen (IntersectionObserver) and the tab is visible.
- **Reduced motion.** No loop. Each device shows the moment the code has arrived, all steps show as lit, and the switch still works.
- **The hero's phone** on computers uses the same phone component and the same kind of timeline. It runs on its own, also only while visible.

### 4. Buy a number (`#buy`)

- **Heading and sub:** "Get a virtual number for any app" and "Search the app you need to verify, then pick a country." These are the current copy, now visible on every size.
- **The panel.** The live `BuyPanel` is unchanged in behaviour. It goes full width in a soft dark panel: radius 26 px with an inset hairline. This is the one deliberate box, because it's an interactive tool.
  - On computers, the search sits on top and the apps and countries lists sit side by side, with the Apps/Countries switch hidden.
  - On phones, it behaves as today: the switch shows one list.
  - The panel's own "Buy a number" title is hidden on the homepage, so the section heading is the only visible title.
- **Other pages:** the virtual-number pages keep their current panel layout. All new rules are scoped under `.lp-buy`.

### 5. Why Vesmo

- **Computers:** two columns. On the left, a sticky heading, "Verify any app. Keep your own number.", with its sub. On the right, a 2 × 3 grid of the six reasons.
  - Each reason has a silver icon tile (46 px, radius 14, silver gradient, ink icon), a title and a line of text.
- **Phones:** one column, with the tile to the left of the text.
- **Copy:** the current `WhyVesmo` copy, including the Android rule.

### 6. What people use Vesmo for

- Four items in a row on computers, 2 × 2 on phones. Each item has an object:
  - a mini silver SIM card;
  - WhatsApp and Telegram tiles, overlapping;
  - the silver code "482 913";
  - a silver tile with a tag icon.
- **Copy:** unchanged.

### 7. Prices (`#prices`)

- **Heading:** "Top up once, spend on any app", with "Prices in {currency}" from the live data.
- **Packs.** Each live pack is a stack of silver coins seen at an angle.
  - Stack height grows with pack rank (2, 4, 6, 9 coins, capped at 9) so packs compare at a glance. The top coin shows a V.
  - Under each stack: the credits (Archivo), "vCredits", the price in local money, and "About N {app} numbers".
  - The pack with a badge ("Best value") gets a soft glow and a white badge above its stack.
- **Motion.** The coins drop in once, staggered, with a spring, the first time the section scrolls into view. With reduced motion they are static.
- **Below the packs:** "Create account to top up" and the payment note.
- **States.** While packs load, quiet skeleton stacks show. If the API fails, the heading and note show with no packs, as today.

### 8. Popular apps and countries (`#apps`)

- **Computers:** two columns.
  - "Virtual numbers for popular apps": 12 apps, each with a 40 px `AppLogo`, the name, "from V x in N countries", and a chevron.
  - "Virtual phone numbers by country": 12 countries, each with a flag in a silver ring, the name, "from V x", and a chevron.
- **Hover:** a soft background, and the chevron moves 3 px right on the iOS curve, with no overshoot.
- **Phones:** the two lists stack.
- **Deviation from the mockup:** the mockup's "View all" links are left out. There is no all-apps page for them to open.

### 9. Android section

The logic is unchanged: it shows only with a Play URL. It's restyled to match the page and placed after the link lists.

### 10. Questions (`#questions`)

- **Computers:** two columns. On the left, a sticky H2, "Questions about virtual SMS", with "Still stuck? Email support@techfamz.com." On the right, the `<details>` items with hairlines between them.
- **The items.**
  - Each summary row has a round button whose + turns 45° into × with a spring.
  - The answer expands smoothly where the browser can animate `<details>` (`::details-content` with `interpolate-size`), and instantly elsewhere.
  - The first item is open.
- **Phones:** heading and items stack.
- **Copy:** `HOME_FAQ` is unchanged.

### 11. Closing call to action

- The big silver mark: `VesmoMark`, 190 px on computers and 140 px on phones, with a deep shadow and a soft glow.
- H2: "Get your first virtual number".
- Buttons: "Create account" (white pill) and "See prices" (outlined pill, linking to `#prices`).
- The trust facts, each with a small dark icon tile: Payments by Korapay; No code, no charge; Prices in your currency; and support@techfamz.com as a mailto link.

### 12. Footer (`SiteFooter`; every landing page)

The columns and links stay the same. The brand becomes the pill, and the spacing and colours follow the mockup.

## Motion rules

- **Spring** (`linear()` easing): presses, pops, toasts and coin drops.
- **iOS curve** (`cubic-bezier(.32,.72,0,1)`): pushes and sheets, and anything that moves sideways.
- **On load, one orchestrated moment:** the hero's parts rise in with a short stagger. Sections lower down don't fade in on scroll. The only scroll-triggered motion is the coin drop, once.
- **Properties:** only `transform` and `opacity` animate (plus the stage's step bars, which scale on X).
- **Reduced motion:** no loops, no rolling, no entrance; final states only.

## Accessibility

- The devices, the floating objects and the rolling code are decorative and `aria-hidden`.
- The stage switch is a real group of buttons with `aria-pressed`, labelled "Show the demo for".
- Focus rings stay visible. Muted text stays at or above 4.5:1 contrast.

## Testing

- **Update `app/home.test.tsx`:**
  - the section order and headings;
  - the header links (How it works, Prices, Apps, Questions);
  - the trust facts, now in the closing section;
  - the two hero figures;
  - the logo pill.
- **New tests:**
  - the hero code cycles, and stays still with reduced motion;
  - the stage switch changes the view and stops the automatic flip;
  - with reduced motion, the stage shows the code-arrived state;
  - the coin-stack sizes for the packs;
  - the pill's accessible name.
- **Gates:** `npm test`, `npm run typecheck`, `npm run lint` and `npm run build` all pass.
- **Visual check:** captures in a real browser, taken in real time, at 1440 × 900 and 390 × 844, for the hero, both demo views, prices, questions and the footer.

## What's left to the builder

- Exact pixel values, within the mockup's system.
- Component boundaries and file names.
- How the phone component is shared between the hero and the stage.
- How the timeline hook is written.
