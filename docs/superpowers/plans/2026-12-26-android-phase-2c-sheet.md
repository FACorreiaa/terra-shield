# Android Phase 2c: Sheet, List and Detail Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** the person reads what the map shows: a sheet with the list of events, the list of a cluster, and an event's full detail; and the app is ready for Play's internal testing.

**Architecture:** each value of 2a's `Panel` has one body that knows nothing of the sheet, so Phase 5 can put it in a column. `ThreeStopSheet` and the Back order live only in the phone layout. The detail's still map comes from MapLibre's `MapSnapshotter`, behind `MapSurface`.

**Tech Stack:** Kotlin, Compose (`AnchoredDraggable`), MapLibre Native 13.8.1, Roborazzi, Maestro.

**Spec:** `docs/superpowers/specs/2026-12-24-android-app-design.md`; spike results in `shield-android/docs/spikes/S1-map.md`

**Needs:** `2026-12-26-android-phase-2b-map.md`, merged. Own branch and PR.

## Global Constraints

- Behaviour and words come from `EventList.swift`, `ClusterAreaView.swift`, `EventDetailView.swift`, `MapSheet.swift` and `MapScreen.swift`: read the file before porting it. Words that `core:model` already builds are not written again.
- Two severities, ours and the source's, side by side and never merged. Every event shows its source and its age.
- Every panel body works at 320 dp wide, at font scale 2, and in a sheet or a column. Every target is at least 48 dp.
- The sheet is opaque. The map stays usable through the medium stop.
- Colours are tokens, words are string resources, dark and English only.
- No new library.

**Measured on Android 9, 2026-12-26:** `MapSnapshotter` draws our basemap in 1.2 s the first time and 0.1 to 0.2 s after that, also beside the live map. Its `Options` take dp: 900 × 440 with pixel ratio 2.6 gave 2,340 × 1,144 pixels.

**What the peek holds until Phase 3:** one line, "12 events in this view", which is also the list's header. Search and the stat strip take its place then.

## Review Focus

1. Font scale 2 on a small phone: the peek grows to fit its words, and medium and large still differ from it (Task 1).
2. The person pulls the sheet while the map still glides: both end where they were going, and the map's centre moves once (Task 1).
3. The source's address is missing, or not http(s): there is no button that leads nowhere (Task 4).
4. An event is withdrawn while its detail is open and scrolled: the text stays where it was, with the notice on top (Task 4).
5. Release code, shrunk by R8, still reads every answer: a class that R8 removed would show an empty map, not a crash (Task 5).

---

### Task 1: The sheet

**Files:**
- Create: `shield-android/feature/monitor/src/main/kotlin/com/fernandocorreia/shield/feature/monitor/phone/{ThreeStopSheet,PhoneLayout,SheetRules}.kt`
- Test: `.../feature/monitor/phone/{SheetRulesTest,ThreeStopSheetTest}.kt`; `shield-android/app/src/androidTest/kotlin/com/fernandocorreia/shield/SheetTest.kt`
- Uses: the spike's `ThreeStopSheet.kt` and the sheet tests in `SpikeTest.kt`

**Interfaces:**
- Consumes: `MonitorState`, `Panel`, `MapInsets`
- Produces:

```kotlin
internal enum class SheetStop { Peek, Medium, Large }
/** Where the sheet goes when the panel changes: a detail or an area lifts peek to medium; nothing lowers it. */
internal fun stopFor(current: SheetStop, before: Panel, after: Panel): SheetStop
/** What Back does, or null when it leaves the app. */
internal fun backStep(stop: SheetStop, panel: Panel): BackStep?
internal enum class BackStep { ClosePanel, LowerSheet }
```

- [ ] **Step 1: `SheetRulesTest`:** a selection lifts peek to medium and leaves medium and large alone; closing a panel moves nothing. Back: a detail opened from a cluster's list closes to the list, then the list closes, then large goes to medium, medium to peek, and at peek Back leaves the app.
- [ ] **Step 2: `ThreeStopSheetTest`,** with the spike's 5 behaviours: a flick of 400 dp/s goes to the next stop, a slower drag to the nearest; the list scrolls only once the sheet is at large, or when it is scrolled already; pulled down at the top of the list, the sheet moves; the peek measures its content. At font scale 2 on 320 × 568 dp the three stops are at least 80 dp apart; a peek taller than that would allow is cut and scrolls.
- [ ] **Step 3: Run, implement, run again.** Expected: FAIL, then PASS. The handle is a 48 dp target with the actions "Expand" and "Collapse" for TalkBack. When it comes to rest, the sheet's height becomes the map's bottom inset, up to medium; large leaves the inset of medium.
- [ ] **Step 4: Device test,** from the spike: a camera move of 4 s and a sheet pulled up in the middle of it; the camera ends where it was going, clear of the sheet. Both Androids.
- [ ] **Step 5: Commit** `android: three-stop sheet`.

### Task 2: The list of events

**Files:**
- Create: `.../feature/monitor/list/{EventList,EventRow,ListWords,Notices}.kt`
- Test: `.../feature/monitor/list/{ListWordsTest,EventListTest}.kt`

**Interfaces:**
- Consumes: `HazardMarker`, `sortedForDisplay`, `Freshness`, `SessionState`
- Produces: `@Composable internal fun EventList(state: SessionState, now: Instant, onAction: (MonitorAction) -> Unit, onZoomOut: () -> Unit, modifier: Modifier)`; `@Composable internal fun EventRow(event: HazardEvent, stale: Boolean, now: Instant, onClick: () -> Unit)`

- [ ] **Step 1: `ListWordsTest`,** one case per row:

| State | The list says |
|---|---|
| nothing loaded yet | Loading events… |
| failed, nothing loaded | the failure's message, Retry (`ReloadMap`) |
| failed, with data | the message and Retry (`ReloadMap`) above the list, which stays |
| no event, no cluster | No active events in this view from covered sources. / Absence of data is not safety. Official warnings come from national services. / Zoom out |
| only clusters | 40 events are grouped on the map. Tap a circle to list them. |
| events and clusters | the rows, then: 40 events are also grouped on the map. Tap a circle to list them. |
| truncated | Showing the most severe events here. Zoom in to see them all. |

  For one event: "1 event is grouped on the map." and "1 event is also grouped on the map." "Reset filters" and its sentence come in Phase 3.
- [ ] **Step 2: `EventListTest`:** order is severity, then most recent; a tap sends `EventTapped`; a stale row is muted and says so; TalkBack reads a row as one sentence; screenshots of a full, an empty, a failed and a truncated list, at font scales 1 and 2. At peek, the empty and truncated notices float above the sheet instead.
- [ ] **Step 3: Run, implement, run again.** Expected: FAIL, then PASS. **Commit** `android: event list`.

### Task 3: The list of a cluster

**Files:**
- Create: `.../feature/monitor/list/{ClusterAreaPanel,Places}.kt`
- Test: `.../feature/monitor/list/{PlacesTest,ClusterAreaPanelTest}.kt`

- [ ] **Step 1: Failing tests:** "40 events here"; "Spain", "Spain and Portugal", "Spain, Portugal and France", "Spain, Portugal, France and 2 more", most events first, with the country's English name from `Locale`; "Showing the 100 most severe of 240. Zoom in for all." when it is cut; a failure with Retry (`RetryPanel`); "Zoom in here" frames the cluster's box, widened 1.4 times and at least 1°, and closes the list; the close button's label is "Close the list".
- [ ] **Step 2: Run, port `ClusterAreaView.swift`, run again.** Expected: FAIL, then PASS. **Commit** `android: cluster list`.

### Task 4: The detail

**Files:**
- Create: `.../feature/monitor/detail/{EventDetailPanel,SeverityBlock,KeyFigures,ForecastTrack,RelatedReports,Timeline,PlaceWords,DetailActions}.kt`
- Create: `shield-android/core/map/src/main/kotlin/com/fernandocorreia/shield/core/map/MapStill.kt`
- Create: `shield-android/feature/monitor/src/main/res/drawable/header_{precipitation,wildfire}.xml`, from the two SVG files in `shield-apple/Shield/Assets.xcassets`
- Modify, because they implement `MapSurface`: `FlatMap.kt`, `MainActivityTest.kt`
- Test: `.../feature/monitor/detail/{PlaceWordsTest,DetailActionsTest,EventDetailPanelTest}.kt`; device: `.../core/map/MapStillTest.kt`

**Interfaces:**
- Consumes: `Panel.Detail`, `EventDetail`, `keyFigures`, `detailTimes`, `cycloneForecast`, `timeline`
- Produces:

```kotlin
// MapSurface
/** A still map around [shape], for a panel. Hidden from TalkBack: the panel says where it is in words. */
@Composable public fun Still(center: Coordinate, shape: EventShape, modifier: Modifier)

internal sealed interface SourceLink {
    data class Event(val url: String) : SourceLink  // "Open official source"
    data class Home(val url: String) : SourceLink   // the source's own site
}
internal fun sourceLink(event: HazardEvent, source: Source?, gone: Boolean): SourceLink?
internal fun sharedAddress(event: HazardEvent, source: Source?): String? // null: no Share button
```

- [ ] **Step 1: `PlaceWordsTest` and `DetailActionsTest`:** "Portugal, Spain"; "Off the coast of Chile, 38 km"; no country and no note gives no line. The link is the event's address, else the source's, else null, and a withdrawn event's is always the source's. Share sends the event's address, else the source's, with the title as its subject; with neither there is no Share button, as on iPhone.
- [ ] **Step 2: `EventDetailPanelTest`,** with the four detail fixtures:
  - The order of the parts is that of `EventDetailView.swift`: header, notices, severity, state, times, summary, figures, forecast track, still map, "Show on map", source, "Also reported by", timeline, disclaimer, Share.
  - `Loading` shows what the list already knew. `Failed` keeps it, with Retry (`RetryPanel`) for the history.
  - `Gone` adds its notice on top without moving the scroll position. Stale likewise.
  - A related report shows its progress in its own row, opens in place, and moves TalkBack's focus to the new title once.
  - Screenshots: earthquake, Dora, an official warning, a withdrawn event; font scales 1 and 2.
- [ ] **Step 3: Run, port, run again.** Expected: FAIL, then PASS. "Show on map" takes the sheet to medium and frames `geometry.frame(around = centroid)` once it rests.
- [ ] **Step 4: `MapStillTest`** on both Androids: the picture of Dora's cone has the area's colour on both sides of ±180°; leaving the panel before it is ready cancels it; without a network the panel shows the canvas colour and the marker, and no error. The marker is drawn by Compose over the centre, and `MapCredit` in the picture's corner: at large, the sheet covers the map's own credit.
- [ ] **Step 5: Links** open with `ACTION_VIEW`. With no app to open them, a short message says so.
- [ ] **Step 6: Commit** `android: event detail`.

### Task 5: Ready for internal testing

**Files:**
- Modify: `shield-android/app/build.gradle.kts`, `shield-android/app/src/main/AndroidManifest.xml`, `ModuleGraph.kt` and its test, `shield-android/config/detekt/detekt.yml`, `.github/workflows/ci-android.yml`
- Create: `shield-android/app/src/androidTest/kotlin/com/fernandocorreia/shield/ShrunkAnswersTest.kt`, `shield-android/docs/release.md`

- [ ] **Step 1: Location.** `ACCESS_FINE_LOCATION` and `ACCESS_COARSE_LOCATION` leave the merged manifest (`tools:node="remove"`), and `verifyReleaseManifest` fails when either is there. See it fail first.
- [ ] **Step 2: Every release build is checked.** `assembleRelease` and `bundleRelease` depend on `verifyReleaseManifest`, not only `check`.
- [ ] **Step 3: The module graph** also reads `api` edges, and refuses `:core:screenshot` outside test configurations. Add a failing case for each to its test. A rule of our own misspelt in `detekt.yml` fails the build.
- [ ] **Step 4: R8.** `ShrunkAnswersTest` runs against `minified` (`-PtestBuildType=minified`). A MockWebServer on the device serves `fixtures/api/`: events, clusters, sources and a detail load through the real `EventRepository`, with the same counts as on the JVM. We have no keep rules of our own; the libraries bring theirs. Prove the test can fail: ignore kotlinx.serialization's (`optimization.keepRules.ignoreFrom`), see it fail, undo. If it passes all the same, write that down in the test.
- [ ] **Step 5: CI** builds `minified` beside `release`.
- [ ] **Step 6: `./gradlew :app:bundleRelease`** gives an unsigned bundle. `docs/release.md` says how it will be signed and uploaded, and which four things the owner provides.
- [ ] **Step 7: Commit** `android: ready for internal testing`.

### Task 6: The whole phase, on devices

**Files:**
- Create: `shield-android/maestro/live-map.yaml`
- Delete: `shield-android/spikes/`
- Modify: `shield-android/{README.md,CLAUDE.md,docs/parity-checklist.md,docs/spikes/S1-map.md}`, `docs/BACKLOG.md`

- [ ] **Step 1: The main path** as a Maestro flow against the local API: open, tap a cluster, open an event from its list, "Show on map", Back three times. Both Androids.
- [ ] **Step 2: Live, for real.** With the local API and worker, open the app at zoom 6 and change an event in the local database. The marker changes without a reload, and the open detail follows.
- [ ] **Step 3: Side by side** with the iPhone simulator on the same API: list, cluster list, and the detail of an earthquake, a storm, a warning and a wildfire. What differs is fixed, or goes into the design's table.
- [ ] **Step 4: What only a real phone shows** is left open in the checklist, by name: frames in a release build, a fling with a sheet pull, and listening with TalkBack. The owner has the phone.
- [ ] **Step 5: Delete `spikes/`** once nothing refers to its code. The written results in `docs/spikes/` stay, and say that the code is in the history before this commit.
- [ ] **Step 6: Run `./gradlew check`** and CI. **Commit** `android: sheet, list and detail`. Fable reviews the whole branch, then the PR leaves draft. The owner merges.

### Task 7: The first build on Play (waits for the owner)

This is the rest of the design's "done when" for Phase 2. It needs the Play developer account, an upload key, a service account for CI, and their GitHub secrets. Nothing before it does, and Phase 3 can start without it.

- [ ] **Step 1:** The owner confirms the application id, `com.fernandocorreia.shield`: it can never change after the first upload.
- [ ] **Step 2:** Sign the bundle in CI from secrets, never from a file in the repository, and upload it to internal testing on a manual run.
- [ ] **Step 3:** Install it from Play on a phone, and follow the flow of Task 6 against the live API.
