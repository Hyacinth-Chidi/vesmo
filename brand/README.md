# Vesmo brand

The mark is **the SIM card with the V in its chip** (owner's pick, 2026-12-11,
option A): a tall brushed-silver SIM card with the clipped top-right corner,
whose chip frame holds the split V in black. It comes from the owner's SIM
card image, redrawn as clean vector art so it stays sharp down to 16 px. The
name is set in Hanken Grotesk ExtraBold, lowercase: **vesmo**.

| File | Use |
|---|---|
| `vesmo-mark.svg` | The mark: silver card, black chip frame and V (on dark backgrounds) |
| `vesmo-mark-mono.svg` | One-colour mark (`currentColor`, chip and V cut out) for print, stamps, light backgrounds |
| `vesmo-icon.svg` | App-icon tile: the mark on black, rounded (also the site/admin favicon) |
| `png/icon-1024.png` | Launcher icon source (black square, card at 80%, placed by its visual centre) |
| `png/icon-fg-1024.png` | Android adaptive-icon foreground (transparent, card at 62%, placed by its visual centre, well inside the round safe zone) |
| `png/splash-1152.png` | Launch-screen image (transparent, card at 76%, fits Android 12's circle) |
| `archive/split-v-*` | The previous mark (the split V on its own), kept in case it's wanted again |

Colours: silver gradient `#CFCFCF → #F4F4F4 → #BDBDBD → #E8E8E8` (top-left to
bottom-right), black `#000000`.

Where it's used: the app (launcher icon, launch screen, home header —
regenerate with `dart run flutter_launcher_icons` and
`dart run flutter_native_splash:create` in `app/`), the website and admin
panel (header and favicon `app/icon.svg`).

Don't stretch, rotate, outline or recolour the mark (apart from the mono
version), and keep clear space around it of at least a quarter of its width.
