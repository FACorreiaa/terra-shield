# Android Phase 2a: Live State Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** everything the live map knows and decides, tested without a screen: loading, patching, reconnecting, the selection and its detail, and an open cluster.

**Architecture:** three state holders in `feature:monitor`, `MapSession`, `LiveConnection` and `Selection`, all on the main thread, as iPhone's `LiveMapModel` is. `MonitorModel` owns the three, routes live changes between them, and publishes one immutable `MonitorState`. `core:model` gains the detail types and every sentence the detail shows. The screen does not change.

**Tech Stack:** Kotlin, coroutines, Hilt, Retrofit, JUnit 5, MockWebServer, kotlinx-coroutines-test.

**Spec:** `docs/superpowers/specs/2026-12-24-android-app-design.md`

**Needs:** Phase 1 and PR #210, merged. Phase 2 is three plans, each with its own branch and PR: this one, `2026-12-26-android-phase-2b-map.md`, `2026-12-26-android-phase-2c-sheet.md`.

## Global Constraints

- Behaviour comes from the Swift code: read the file before porting it, and port its tests with it. Every ported test keeps its meaning and its values.
- `core:model` is plain Kotlin and in explicit API mode. Sentences that `shield-core` builds are built there, in English. Every other word on screen is a string resource. The product is "Evenwatch", never "Shield".
- Time and chance come in as parameters: `now: () -> Instant`, `random: Random`. Waiting is `delay`, so `runTest` moves the clock. No test waits in real time.
- State is read and changed on the main thread only. What takes time (reading answers, marker layout) runs on `Dispatchers.Default`, and a stale result is dropped.
- A failed refresh keeps what is on screen.
- Tests never use a real key, a real feed or the production API: fakes, MockWebServer and `fixtures/api/` only.
- Libraries new here, all four at the versions Khepri's Android app uses: `androidx.lifecycle` 2.11.1 (`lifecycle-viewmodel`, `lifecycle-runtime-compose`), `androidx.hilt:hilt-lifecycle-viewmodel-compose` 1.4.0, and `kotlinx-coroutines-test` 1.11.0 (tests only). Nothing else.

**Left to its phase:** `FilterStore` and `Countries` except `Change` (3); conflicts, ash, bases, flights, historic, heat, front line, replay, and their parts of `EventFacts` (4). `MapSession` has one `query`, with no way to change it on screen until Phase 3.

## Review Focus

1. The server refuses our cursor (400), as after its database was replaced: the app forgets it, reloads and connects again, and never asks with it twice (Task 4).
2. A hotel's login page answers the stream with 200 and HTML: that is a failed connection, so the capsule never says "live" (Task 2).
3. A slow answer for the view the person has left arrives after the new one: the new one stays (Task 3).
4. The phone is put away for a minute and taken out again: the stream resumes from its cursor, and the map reloads without an empty moment (Task 6).
5. The open event is withdrawn, or its refresh fails: its last facts stay on screen, marked (Task 5).

---

### Task 1: Detail types and facts

**Files:**
- Create: `shield-android/core/model/src/main/kotlin/com/fernandocorreia/shield/core/model/{EventGeometry,EventDetail,Change,EventFacts,CycloneForecast}.kt`
- Test: `.../core/model/`, one file per source file
- Create: `fixtures/api/event-detail-dora.json`, from `CycloneFixture.swift`

**Interfaces:**
- Consumes: `HazardEvent`, `GeoBox`, `Coordinate`, `Freshness`, `Source`
- Produces, beside the straight ports (names as in Swift):

```kotlin
public sealed interface EventGeometry {
    public data class Point(val coordinate: Coordinate) : EventGeometry
    public data class Lines(val lines: List<List<Coordinate>>) : EventGeometry
    public data class Polygons(val polygons: List<List<List<Coordinate>>>) : EventGeometry
    public val hasShape: Boolean
    public fun frame(around: Coordinate, minimumSpan: Double = 2.0): GeoBox
    public companion object { public fun unwrapped(ring: List<Coordinate>, near: Double? = null): List<Coordinate> }
}
public data class EventDetail(val event: HazardEvent, val geometry: EventGeometry, val source: Source?, val revisions: List<EventRevision>, val related: List<RelatedEvent>) { public val timeline: List<EventRevision> }
public val HazardEvent.keyFigures: List<KeyFigure>
public fun HazardEvent.detailTimes(now: Instant): List<DetailTime>
public val HazardEvent.arrivalLine: String
public val HazardEvent.cycloneForecast: CycloneForecast?
```

- [ ] **Step 1: Port the tests that fail first.** From `EventDetailCoreTests`: from `aSeverityChangeNamesBothLevels` to `aWarningThatHasNotBegunStarts`, and from `aPointGetsAFixedSpan` to the end. All of `CycloneForecastTests`. `theLineUsesTheLeadFigureWithoutAMagnitude` from `LiveStreamTests`.
- [ ] **Step 2: Run them.** `./gradlew :core:model:test`. Expected: FAIL, unresolved references.
- [ ] **Step 3: Port the code** from `EventDetail.swift`, `EventFacts.swift` (without its conflict and ash parts), `CycloneForecast.swift` and `Change` in `Countries.swift`.
- [ ] **Step 4: Run `./gradlew :core:model:check`.** Expected: PASS. **Commit** `android: event detail types and facts`.

### Task 2: Detail, and what the stream refuses

**Files:**
- Modify: `shield-android/core/network/src/main/kotlin/com/fernandocorreia/shield/core/network/{ApiCall,Clients,EventStream}.kt`, `shield-android/core/model/src/main/kotlin/com/fernandocorreia/shield/core/model/{LiveChange,EventStreamDecoder}.kt`
- Modify: `shield-android/core/data/src/main/kotlin/com/fernandocorreia/shield/core/data/{EventRepository,ApiEventRepository,EventMapping,LiveChanges}.kt`
- Test: the existing test files beside them, and `.../core/data/EventDetailTest.kt`

**Interfaces:**
- Produces:

```kotlin
// EventRepository
/** Null when the server doesn't have the event (404): it was withdrawn, or never existed. */
public suspend fun detail(id: UUID): Outcome<EventDetail?>

// core:model
/** The server doesn't know the cursor it was given: connect again without one, and reload. */
public class CursorRefused : IOException("The stream refused its cursor")
```

- [ ] **Step 1: Failing tests for the detail**, on `event-detail-cyclone.json`, `event-detail-revisions.json` and `event-detail-dora.json`, from `EventDetailTests.swift`: geometry, source, revisions newest last as sent, related reports. A 404 gives `Ok(null)`; a 500 gives `Failed`. A geometry that can't be read becomes a point at the centroid. A source, revision or related report that can't be read is left out, and the rest loads.
- [ ] **Step 2: Failing tests for the stream:**

| Answer | Collector sees |
|---|---|
| 400 to a request with `Last-Event-ID` | `CursorRefused` |
| 400 without one | `IOException` |
| 200 with `Content-Type: text/html` | `IOException`, and no update |
| 200 `text/event-stream; charset=utf-8` | updates |
| a line longer than 1 MiB | `IOException` |

- [ ] **Step 3: Failing tests for the mapping:** an unknown country relation leaves that country out (today it reads as "in"); an address that is not `http` or `https`, such as `javascript:` or `intent:`, is null; each record left out is reported to `log: (String) -> Unit` with its kind and id, never its content.
- [ ] **Step 4: Run, implement, run again.** `./gradlew :core:model:test :core:network:testDebugUnitTest :core:data:testDebugUnitTest`. Expected: FAIL, then PASS. `streamingClient` gets its own `Dispatcher()`; assert that it is not the default client's. `log` is `Log.w` in `DataModule`.
- [ ] **Step 5: Commit** `android: event detail, and a stream that refuses`.

### Task 3: MapSession

**Files:**
- Create: `shield-android/feature/monitor/src/main/kotlin/com/fernandocorreia/shield/feature/monitor/state/MapSession.kt`
- Test: `.../feature/monitor/state/{MapSessionTest,FakeEventRepository}.kt`
- Modify: `shield-android/gradle/libs.versions.toml`, `shield-android/feature/monitor/build.gradle.kts`

**Interfaces:**
- Consumes: `EventRepository`, `EventQuery.matches`, `MapViewport`, `LiveChange`
- Produces:

```kotlin
internal data class SessionState(
    val snapshot: MapSnapshot? = null,
    /** The zoom and the query the snapshot was asked with: they, not the camera's, say what a server cluster holds. */
    val snapshotZoom: Int = MapViewport.World.zoom,
    val snapshotQuery: EventQuery = EventQuery(),
    val sources: Map<String, Source> = emptyMap(),
    val loading: Boolean = false,
    val failure: LoadFailure? = null,
    val lastLoad: Instant? = null,
    val arrivals: Set<UUID> = emptySet(),
    val toast: HazardEvent? = null,
) {
    /** Its source is stale, as on iPhone. The age of the whole load is `MonitorState.dataIsStale`. */
    fun isStale(event: HazardEvent, now: Instant): Boolean
}

internal class MapSession(repository: EventRepository, scope: CoroutineScope, now: () -> Instant) {
    val state: StateFlow<SessionState>
    fun viewportChanged(viewport: MapViewport) // loads 350 ms after the last one
    fun reload()                               // at once; replaces a load still running
    fun apply(change: LiveChange, streamReady: Boolean)
    fun dismissToast()
}
```

- [ ] **Step 1: Port the failing tests.** From `LiveMapModelTests`: `debouncesViewportChangesIntoOneRequest`, `aSlowOlderResponseNeverOverwritesANewerView`, `aFailureKeepsTheLastGoodDataAndSaysWhy`, `staleSourcesFadeTheirEventsAndOldDataIsStale`. From `LiveStreamTests`: from `fromZoomSixChangesArePatchedInPlace` to `aTruncatedSnapshotReloadsInsteadOfAddingWhatTheServerCut`, from `aShownEventThatStopsMatchingIsRemoved` to `aShownEventThatMovesOutOfViewIsRemoved`, and from `aSevereArrivalInViewIsAnimatedAndToasted` to `theViewConsumesArrivalsAndDismissesTheToast`.
- [ ] **Step 2: Add what they don't cover:**

```kotlin
@Test
fun `a burst becomes one reload`() = runTest {
    session.viewportChanged(lisbonAtZoom6); advanceTimeBy(351); runCurrent()
    repeat(51) { session.apply(LiveChange.Upsert(event(it)), streamReady = true) } // all in the same second
    advanceTimeBy(351); runCurrent()
    assertEquals(2, repository.snapshotCalls) // the first load, and one for the burst
}
```

  Also: an arrival is forgotten after 5 s and a toast after 6 s; an event last updated more than 24 h ago is no arrival; an answer that comes after `reload()` was called again changes nothing, even when the newer load fails.
- [ ] **Step 3: Run them.** `./gradlew :feature:monitor:testDebugUnitTest`. Expected: FAIL, unresolved references.
- [ ] **Step 4: Port the code** from `LiveMapModel.swift` (`viewportDidChange`, `reload`, `apply`, `isStale`). A new load cancels the one before; cancelling is enough, because both resume on the main thread.
- [ ] **Step 5: Run again.** Expected: PASS. **Commit** `android: map session`.

### Task 4: LiveConnection

**Files:**
- Create: `.../feature/monitor/state/LiveConnection.kt`
- Test: `.../feature/monitor/state/LiveConnectionTest.kt`

**Interfaces:**
- Consumes: `EventRepository.changes`, `StreamUnavailable`, `CursorRefused`
- Produces:

```kotlin
internal data class ConnectionState(val ready: Boolean = false, val lastActivity: Instant? = null) {
    /** Ready, and the server was heard from less than 45 s ago. */
    fun isLive(now: Instant): Boolean
}

internal class LiveConnection(repository: EventRepository, now: () -> Instant, random: Random) {
    val state: StateFlow<ConnectionState>
    /** Connects, and connects again, until it is cancelled. Keeps the cursor for the next call. */
    suspend fun follow(onChange: (LiveChange) -> Unit)
}
```

- [ ] **Step 1: Failing tests.** `readyMeansLiveAndReloadsSoNothingFallsBetween`, `silenceEndsLiveWithoutWaitingForTheSocketToFail`, `backsOffDoublingToAMinute` and `reconnectsWithTheLastCursorAndHonoursRetryAfter` from `LiveStreamTests`. New: after `CursorRefused` it passes on `LiveChange.Reset`, and the next connection has no cursor; a server that refuses every time is asked after 5, 10, 20, 40, 60, 60 s, not in a loop; any update, a heartbeat too, sets the wait back to 5 s; `follow` cancelled and called again uses the last cursor, and `ready` is false in between.
- [ ] **Step 2: Run, implement, run again.** Wait: `min(5 s · 2^(failures − 1), 60 s)` times a factor from 0.8 to 1.2; the server's `Retry-After` is used as given. A stream that ends without an error counts as a failure. Expected: FAIL, then PASS. **Commit** `android: live connection`.

### Task 5: Selection, detail and an open cluster

**Files:**
- Create: `.../feature/monitor/state/{Selection,ClusterArea}.kt`
- Test: `.../feature/monitor/state/{SelectionTest,ClusterAreaTest}.kt`

**Interfaces:**
- Consumes: `EventRepository.detail`, `EventRepository.snapshot`, `EventCluster.contains`
- Produces:

```kotlin
internal sealed interface DetailState {
    data class Loading(val event: HazardEvent?) : DetailState
    data class Loaded(val detail: EventDetail) : DetailState
    data class Gone(val last: HazardEvent, val related: List<RelatedEvent>) : DetailState
    data class Failed(val event: HazardEvent?, val failure: LoadFailure) : DetailState
}
internal data class RelatedOpening(val id: UUID, val outcome: Outcome) { enum class Outcome { Loading, Failed, Gone } }

/** What the panel shows. A sheet and a column can both show each of them. */
internal sealed interface Panel {
    data object Events : Panel
    data class Area(val area: ClusterAreaState) : Panel
    data class Detail(val id: UUID, val detail: DetailState, val opening: RelatedOpening?, val focusTitle: Boolean) : Panel
}
internal data class ClusterAreaState(val count: Int, val box: GeoBox, val events: List<HazardEvent>, val truncated: Boolean, val loading: Boolean, val failure: LoadFailure?) { val countryCodes: List<String> }

internal class Selection(repository: EventRepository, scope: CoroutineScope) {
    val panel: StateFlow<Panel>
    fun select(event: HazardEvent)
    fun open(related: RelatedEvent)            // in place of the one shown, once it has loaded
    fun openCluster(cluster: EventCluster, zoom: Int, query: EventQuery)
    fun openCluster(events: List<HazardEvent>) // ours: its events are known
    fun retry()
    fun apply(change: LiveChange)              // refreshes, or marks as gone
    fun titleFocused(id: UUID)
    fun close()                                // the detail first, then the area under it
}
```

- [ ] **Step 1: Port the failing tests:** from `EventDetailCoreTests`, `aLoadedDetailCarriesItsTimelineAndArea` to `anEventTheSourceRetractsStaysOpenAsGone`; from `LiveMapModelTests`, `selectingAnEventLoadsItsAreaAndDeselectingClearsIt` to `aPointHasNoShapeToDraw`; from `LiveStreamTests`, `removingTheSelectedEventKeepsItOpenAsGone`; all of `ClusterAreaTests` but its replay half.
- [ ] **Step 2: Add:** an event opened from a cluster's list goes back to that list on `close()`, and a second `close()` gives `Panel.Events`. On iPhone opening an event closes the list; the design's Back order (selection, then area) keeps it.
- [ ] **Step 3: Run, port, run again.** Expected: FAIL, then PASS. **Commit** `android: selection, detail and cluster list`.

### Task 6: MonitorModel, and the phone put away

**Files:**
- Create: `.../feature/monitor/state/{MonitorModel,MonitorState}.kt`, `.../feature/monitor/MonitorViewModel.kt`
- Test: `.../feature/monitor/state/MonitorModelTest.kt`; extend `shield-android/app/src/test/kotlin/com/fernandocorreia/shield/HiltGraphTest.kt`
- Modify: `shield-android/docs/parity-checklist.md`, `docs/BACKLOG.md`

**Interfaces:**
- Produces, for 2b and 2c:

```kotlin
internal data class MonitorState(val session: SessionState, val connection: ConnectionState, val panel: Panel) {
    /** The last load, or while live the last sign of the server: a heartbeat confirms the data too. */
    fun lastUpdate(now: Instant): Instant?
    fun dataIsStale(now: Instant): Boolean // older than three polls of 60 s
}

internal sealed interface MonitorAction {
    data class ViewportChanged(val viewport: MapViewport) : MonitorAction
    data class EventTapped(val id: UUID) : MonitorAction
    data class RelatedTapped(val event: RelatedEvent) : MonitorAction
    data class ServerClusterTapped(val cluster: EventCluster) : MonitorAction
    data class MapClusterTapped(val ids: List<UUID>) : MonitorAction
    data object EmptyMapTapped : MonitorAction
    data object ClosePanel : MonitorAction
    data object ReloadMap : MonitorAction
    data object RetryPanel : MonitorAction
    data object ToastDismissed : MonitorAction
    data class TitleFocused(val id: UUID) : MonitorAction
}

internal class MonitorModel(repository: EventRepository, scope: CoroutineScope, now: () -> Instant, random: Random) {
    val state: StateFlow<MonitorState>
    fun onAction(action: MonitorAction)
    fun setVisible(visible: Boolean)
}

@HiltViewModel internal class MonitorViewModel : ViewModel() // makes a MonitorModel on viewModelScope
```

- [ ] **Step 1: Failing tests:**
  - A change goes to the session and to the selection; `ready` and `reset` each cause one reload.
  - While visible, the events reload every 60 s, and the sources with them.
  - `setVisible(false)`: nothing stops for 5 s, then the stream closes and the polling ends. Visible again within 5 s: one connection throughout.
  - Visible again after a minute: the stream opens with the last cursor, the events reload, and `snapshot` is never null in between.
  - While live, a heartbeat moves `lastUpdate`; once the stream is silent, only loads do. After 181 s without either, `dataIsStale`.
  - `MapClusterTapped` whose events have all left the snapshot does nothing.
- [ ] **Step 2: Run, implement, run again.** Expected: FAIL, then PASS. `HiltGraphTest` also gets a `MonitorViewModel`.
- [ ] **Step 3: Documents.** Tick the state rows of the checklist that have a test now, and the stream and mapping items left from the 1b review.
- [ ] **Step 4: Run `./gradlew check`** and CI. **Commit** `android: monitor state`. Fable reviews the whole branch, then the PR leaves draft. The owner merges.
