# Brand assets

## Evenwatch (current, owner 2026-12-23)

| Path | What | Exported to |
|---|---|---|
| `evenwatch/icon.svg` | The mark on opaque `#080E1A` | `AppIcon.appiconset` (every size), the web's `favicon.png` and `apple-touch-icon.png` |
| `evenwatch/lockup.svg` | The mark above the word "Evenwatch", transparent | `BrandLockup.imageset`, the web's `brand/lockup*.webp` and `brand/og.png` |
| `evenwatch/mark.svg` | The mark alone, transparent | the web's `brand/mark.svg` (nav mark) |

The mark is redrawn by hand from a concept made with Gemini. The word is Figtree SemiBold turned into outlines; Figtree is
under the SIL Open Font License 1.1, which allows logos. Apple's SF fonts are not licensed for that. Export with
`rsvg-convert -w <px>`; app icons must have no alpha channel.

`owl.png` is the mascot, made with Gemini and chosen by the owner (2026-12-23). It was cut out of its dark background, and
the post under the log removed because the picture's edge cut through it; nothing else is changed. The apps use it as it
is (`Owl.imageset`); the web uses a 640 px tall WebP (`public/brand/owl.webp`).

## Aegis Terra (the name until 2026-12-23)

The logo and the Sentinel mascot are retired; the backgrounds stay in use.

These files were imported on 2026-11-16 from the owner's asset pack
(`~/Downloads/Aegis_Terra_Complete_Asset_Library`, manifest v1.1). The sha256 of every copied
file matches `source/MANIFEST.json`. Usage rules are in `DESIGN.md` §11–12. This file only lists
what is here.

| Path | What | Use |
|---|---|---|
| `logo/Aegis_Terra_Original_Logo_Transparent.png` | Full lockup: chrome shield, globe, orbit, "AEGIS TERRA" wordmark, 1254² transparent | Retired; not used anywhere |
| `mascot/…_Version_B_User_Reference.png` | Sentinel, canonical pose | Retired; not used anywhere |
| `mascot/…_Version_A.png` | Sentinel, alternate render | Retired; not used anywhere |
| `backgrounds/01_Orbital_Earth.{svg,png}` | Wireframe globe + orbit, starfield | Onboarding / About / landing hero |
| `backgrounds/02_Radar_Grid.{svg,png}` | Radar sweep grid | Loading, empty states |
| `backgrounds/03_Precipitation_Atmosphere.{svg,png}` | Rain streaks, isobars, magenta core | Storm / cyclone / rain / flood / wind detail header |
| `backgrounds/04_Wildfire_Contours.{svg,png}` | Contours with warm core | Wildfire / heat / drought / volcano detail header |
| `source/` | The pack's original UI brief, tokens, inspiration links and manifest | Reference only. `design/tokens.json` supersedes the tokens |

Use the SVG backgrounds in the apps (they are small and scale cleanly). The PNGs are for previews.

## Not in the repo

- **3D Sentinel GLB pack** (`06_3D_Production/`, ~12 MB) stays in the asset pack. It is a static
  **reference blockout** (no rig, no UVs, no animation), not a shippable model. A production
  model, plus a USDZ for Apple, is a separate future job with its own brief (the pack's PDF + `docs/`).
- **Third-party inspiration images** were never downloaded. Only links are kept
  (`source/Inspiration_Links_and_Credits.md`).

## Licence and clearance

The logo, mascot and backgrounds are AI-generated originals made for this project. Before the
App Store submission (BACKLOG M4):
- clear the "Evenwatch" name and mark in the target stores and markets.
- confirm the generation tool's terms allow commercial use of the art.
