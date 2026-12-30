# Handoff

> One section per piece of work. Edit only yours, in the same push as the work, and remove it when it is merged and nothing is left. For work on a branch, that branch has the newer copy. This repo is public: nothing private goes in here.

The work list is `docs/BACKLOG.md`. This file says only where a piece of work stopped and what the next session needs to know.

## Android

*Written 2026-12-30. **Paused by the owner on that day**, with the first half of part 2b merged (#216).*

**Goal:** the same behaviour as the iPhone app. `shield-android/docs/parity-checklist.md` lists it row by row, and phase A1 to A8 in `docs/BACKLOG.md` is the order.

**Where it stopped:** Phase 1 and part 2a are merged. Of part 2b, the map, tasks 1 to 3 of 6 are merged (#216). The map module can draw markers and clusters, answer taps and move its camera, but the app still opens on an empty map: task 6 connects them to the live events. The tasks, as numbered in the plan:

- [x] 1. Glyphs and marker tokens
- [x] 2. Marker and cluster drawing
- [x] 3. Markers, clusters, viewport and taps on the map
- [ ] 4. Areas, tracks and cones (drafted, see below)
- [ ] 5. What moves, and what TalkBack reads (drafted, see below)
- [ ] 6. The screen

**Not checked yet, do this first:**

- Device tests of task 3. On Android 9 all 8 of `MarkerLayerTest` and all 6 of `MapHostTest` passed. On Android 17 the run was stopped after 4 of 8, all passing; `MapHostTest` has not run there since the change, nor `MainActivityDeviceTest` on either.
- Nobody has looked at the new markers on the real map, or beside the iPhone.
- The review of the whole branch by a second model, which the plan asks for at the end of 2b.

**Drafts:** branch `android/phase-2b-drafts` holds the code and tests drafted for tasks 4 and 5. It has never been compiled or run. Take the files from it; don't merge it. Still missing there: `drawPulse` and `pulses` in `MarkerArt.kt`, the use of `Arrivals`, `MarkerOverlay` and `ShapeLayers` in `MapHost` and `MarkerLayer`, `shape` and `arrivals` in `MapContent`, the fixture folder as test resources of `:core:map`, and both device tests.

Decided while building 2b, where the plan was silent or wrong:

- `MarkerArt` has a state (live, stale, resolved) in place of `muted`: iPhone and web put a clock on stale markers and a check on resolved ones.
- A marker's shadow is the `elevation.marker` token, as on the web, not the 0.45 written in `HazardMarker.swift`.
- `EventMarker` has `stale` in place of `muted`, and `MapContent` has one `clusterLabel` for the server's clusters and the map's own, so that TalkBack has words for both.
- A tap is matched against the placed markers, not with `queryRenderedFeatures`: the same rule, but testable on the JVM. All of a big cluster counts, even past 24 dp.
- The free part of the map and the camera for a frame are worked out in Web Mercator in `Viewport.kt`. If the map may ever tilt, both need MapLibre's own functions.
- A selected forecast gets the selection ring too. `HazardMarker.swift` leaves it out for forecasts only, which looks like an oversight.
- The dashed rings of conflicts and their clusters wait for A4, with the layer they belong to.
- The shares in a cluster's ring have no gaps between them, on iPhone or the web, so they add up to 360°.

**Next, in this order:**

- [ ] The rest of part 2b, the map: `docs/superpowers/plans/2026-12-26-android-phase-2b-map.md`
- [ ] Part 2c, the sheet: `docs/superpowers/plans/2026-12-26-android-phase-2c-sheet.md`
- [ ] The small items left from the 1a and 2a reviews, listed under A1 and A2 in `docs/BACKLOG.md`
- [ ] Before the first Play build: take the location permissions that MapLibre adds out of the manifest

**Changed on iPhone since the checklist was written (2026-12-24).** Check that a row covers each:

- [ ] Conflict deaths in the layer key (#203), and whose losses they are (#208)

The new logo (#213, #214) is already in the Android app.

**Set up a laptop:** clone this repo, then follow `shield-android/README.md` (JDK 21, Android SDK, the local API and the device tests). Read the traps in `shield-android/CLAUDE.md` first.
