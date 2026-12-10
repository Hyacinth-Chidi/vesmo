# Vesmo brand

The mark is **the split V**: a heavy V in brushed silver with a slot cut into
its centre and the SIM card's clipped corner on the right arm (owner's pick,
2026-12-10, option D1). The name is set in Hanken Grotesk ExtraBold, lowercase:
**vesmo**.

| File | Use |
|---|---|
| `vesmo-mark.svg` | The mark in silver (on dark backgrounds) |
| `vesmo-mark-mono.svg` | One-colour mark (`currentColor`) for print, stamps, light backgrounds |
| `vesmo-icon.svg` | App-icon tile: silver mark on black, rounded (also the site/admin favicon) |
| `png/icon-1024.png` | Launcher icon source (black square, mark at 64%) |
| `png/icon-fg-1024.png` | Android adaptive-icon foreground (transparent, mark at 46% = inside the safe zone) |
| `png/splash-1152.png` | Launch-screen image (transparent, mark at 58%, fits Android 12's circle) |

Colours: silver gradient `#CFCFCF → #F4F4F4 → #BDBDBD → #E8E8E8` (top-left to
bottom-right), black `#000000`.

Where it's used: the app (launcher icon, launch screen, home header —
regenerate with `dart run flutter_launcher_icons` and
`dart run flutter_native_splash:create` in `app/`), the website and admin
panel (header and favicon `app/icon.svg`).

Don't stretch, rotate, outline or recolour the mark (apart from the mono
version), and keep clear space around it of at least a quarter of its width.
