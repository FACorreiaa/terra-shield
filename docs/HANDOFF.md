# Handoff

> One section per piece of work. Edit only yours, in the same push as the work, and remove it when it is merged and nothing is left. For work on a branch, that branch has the newer copy. This repo is public: nothing private goes in here.

The work list is `docs/BACKLOG.md`. This file says only where a piece of work stopped and what the next session needs to know.

## Android

*Written 2026-12-29 at `main` = `d217033`.*

**Goal:** the same behaviour as the iPhone app. `shield-android/docs/parity-checklist.md` lists it row by row, and phase A1 to A8 in `docs/BACKLOG.md` is the order.

**Where it stopped:** Phase 1 and part 2a are merged. The app opens on the map, and the live state is built and tested, but no screen uses it yet.

**Next, in this order:**

- [ ] Part 2b, the map: `docs/superpowers/plans/2026-12-26-android-phase-2b-map.md`
- [ ] Part 2c, the sheet: `docs/superpowers/plans/2026-12-26-android-phase-2c-sheet.md`
- [ ] The small items left from the 1a and 2a reviews, listed under A1 and A2 in `docs/BACKLOG.md`
- [ ] Before the first Play build: take the location permissions that MapLibre adds out of the manifest

**Changed on iPhone since the checklist was written (2026-12-24).** Check that a row covers each:

- [ ] Conflict deaths in the layer key (#203), and whose losses they are (#208)

The new logo (#213, #214) is already in the Android app.

**Set up a laptop:** clone this repo, then follow `shield-android/README.md` (JDK 21, Android SDK, the local API and the device tests). Read the traps in `shield-android/CLAUDE.md` first.
