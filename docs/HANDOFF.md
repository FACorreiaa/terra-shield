# Handoff

> One section per piece of work. Edit only yours, in the same push as the work, and remove it when it is merged and nothing is left. For work on a branch, that branch has the newer copy. This repo is public: nothing private goes in here.

The work list is `docs/BACKLOG.md`. This file says only where a piece of work stopped and what the next session needs to know.

## Android

*Written 2026-12-30 on branch `android/phase-2b`, from `main` = `ea986cc`.*

**Goal:** the same behaviour as the iPhone app. `shield-android/docs/parity-checklist.md` lists it row by row, and phase A1 to A8 in `docs/BACKLOG.md` is the order.

**Where it stopped:** Phase 1 and part 2a are merged. Part 2b, the map, is in progress on `android/phase-2b`. Its tasks, as numbered in the plan:

- [x] 1. Glyphs and marker tokens
- [x] 2. Marker and cluster drawing
- [ ] 3. Markers, clusters, viewport and taps on the map
- [ ] 4. Areas, tracks and cones
- [ ] 5. What moves, and what TalkBack reads
- [ ] 6. The screen

Decided while building 2b, where the plan was silent or wrong:

- `MarkerArt` has a state (live, stale, resolved) in place of `muted`: iPhone and web put a clock on stale markers and a check on resolved ones.
- A marker's shadow is the `elevation.marker` token, as on the web, not the 0.45 written in `HazardMarker.swift`.
- The shares in a cluster's ring have no gaps between them, on iPhone or the web, so they add up to 360°.

**Next, in this order:**

- [ ] Part 2b, the map: `docs/superpowers/plans/2026-12-26-android-phase-2b-map.md`
- [ ] Part 2c, the sheet: `docs/superpowers/plans/2026-12-26-android-phase-2c-sheet.md`
- [ ] The small items left from the 1a and 2a reviews, listed under A1 and A2 in `docs/BACKLOG.md`
- [ ] Before the first Play build: take the location permissions that MapLibre adds out of the manifest

**Changed on iPhone since the checklist was written (2026-12-24).** Check that a row covers each:

- [ ] Conflict deaths in the layer key (#203), and whose losses they are (#208)

The new logo (#213, #214) is already in the Android app.

**Set up a laptop:** clone this repo, then follow `shield-android/README.md` (JDK 21, Android SDK, the local API and the device tests). Read the traps in `shield-android/CLAUDE.md` first.
