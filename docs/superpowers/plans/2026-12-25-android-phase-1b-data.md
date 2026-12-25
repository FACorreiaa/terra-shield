# Android Phase 1b: Data and Live Stream Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** everything under the screen that Phase 2 needs: events, sources and live changes from our API as typed Kotlin values, and the marker layout.

**Architecture:** `core:model` is a plain Kotlin port of the parts of `shield-core` that a map load needs. `core:api` is generated from our contract at build time. `core:network` runs calls and the stream over OkHttp. `core:data` maps answers to `core:model` types and is the only thing features will see. No screen changes.

**Tech Stack:** Kotlin, kotlinx.serialization, coroutines, Retrofit, OkHttp, OpenAPI Generator, Hilt, JUnit 5, MockWebServer.

**Spec:** `docs/superpowers/specs/2026-12-24-android-app-design.md`; spike results in `shield-android/docs/spikes/`

**Needs:** `2026-12-25-android-phase-1a-app.md`, merged. This plan has its own branch and PR.

## Global Constraints

- Behaviour comes from the Swift code: read the file before porting it, and port its tests with it. Every ported test keeps its meaning and its values.
- `core:model` has no Android, OkHttp or Retrofit. Its only library is `kotlinx-serialization-json`, for an event's free-form `attrs`.
- Sentences that `shield-core` builds in Swift are built in `core:model`, in English. User-facing texts say "Evenwatch", never "Shield".
- Kotlin files under `core/` use explicit API mode, except `core:api`, which is generated. Time comes in as a parameter (`now: Instant`), never read inside.
- Tests never use a real key, a real feed or the production API: MockWebServer and `fixtures/api/` only.
- Retrofit 3.0.0, OkHttp 5.5.1, OpenAPI Generator 7.27.0, kotlinx.serialization 1.13.0, coroutines 1.11.0. No new library.

**Ported here:** `HazardEvent`, `Taxonomy`, `MapTypes`, `Freshness` (with `stamp` and `utcDay` from `EventFacts.swift`), `Source`, `EventQuery` (in `HazardEventProvider.swift`), the filter words in `Filters.swift`, `ServerGrid` (in `ClusterArea.swift`), `LoadFailure`, `ServerSentEvents`, and from `shield-api` `Client+Shield`, `LiveStream`, and `Mapping` for events, clusters and sources.

**Left to its phase:** `EventDetail`, `ClusterArea`, `EventFacts`, `CycloneForecast` and `LiveMapModel` (2); `FilterStore`, `Countries` (3); layers, replay and `ConflictDeaths` (4); `Ask*` (6).

## Review Focus

1. The server sends an event type, severity, kind or status that this build doesn't know: the list still loads, and the event shows with the documented fallback (Tasks 2 and 4).
2. One event in a list is unreadable, such as a bad id: the other events still load (Task 4). Swift fails the whole list here; a map with one event missing beats an empty one. The same goes for a source with a bad address.
3. The phone is offline, or a hotel's login page answers 200 with HTML: the person reads "You’re offline." or "Something went wrong loading events.", never an exception's text (Task 3).
4. The stream is cut in the middle of a change: that change comes again after reconnecting (Task 5).
5. A single event beside a large server cluster below zoom 6: the marker is hidden, not drawn across the bubble (Task 1).

---

### Task 1: Core model

**Files:**
- Create: `shield-android/core/model/src/main/kotlin/com/fernandocorreia/shield/core/model/{Taxonomy,HazardEvent,MapTypes,Freshness,Source,EventQuery,Filters,ServerGrid,LoadFailure,LiveChange,MarkerLayout}.kt`
- Test: `shield-android/core/model/src/test/kotlin/com/fernandocorreia/shield/core/model/`, one file per source file
- The module exists since 1a, with `Coordinate` only.
- Uses: `shield-android/tools/check_api_level.py`, through `shield.core.jvm`

**Interfaces:**
- Produces, beside the straight ports (same names as in Swift; `Date` is `java.time.Instant`, `TimeInterval` is `kotlin.time.Duration`, `UUID` is `java.util.UUID`, `attrs` is `JsonObject`):

```kotlin
public fun HazardType.Companion.fromWire(value: String): HazardType // unknown: Other
public fun List<HazardEvent>.sortedForDisplay(): List<HazardEvent>
public fun EventQuery.matches(event: HazardEvent, now: Instant): Boolean

public sealed interface LoadFailure {
    public val message: String
    public data object Offline : LoadFailure
    public data class Unreachable(override val message: String) : LoadFailure
    public data class RateLimited(val retryAfter: Duration?) : LoadFailure
}

public sealed interface Outcome<out T> {
    public data class Ok<T>(val value: T) : Outcome<T>
    public data class Failed(val failure: LoadFailure) : Outcome<Nothing>
}

public sealed interface LiveChange { /* Upsert(event), Created(event), Removed(id), Reset, Ready, as in Swift */ }

public data class LiveUpdate(val change: LiveChange?, val cursor: String?)

public class StreamUnavailable(public val status: Int, public val retryAfter: Duration?) : IOException("The stream answered $status")

/** The visible region, with Swift's rules: latitude clamped, longitude wrapped, 360° or more is the whole world. */
public fun MapViewport.Companion.of(center: Coordinate, latitudeSpan: Double, longitudeSpan: Double, mapLibreZoom: Double): MapViewport

/** Something already drawn that markers must keep clear of: a server cluster. [radius] in dp. */
public data class MapObstacle(val coordinate: Coordinate, val radius: Double)

/** Half a cluster bubble's width in dp: 18 for 2 events, up to 28 from 1,000. */
public fun clusterRadius(count: Int): Double

/** [zoom] is MapLibre's, not the API's ([MapViewport.zoom]). */
public fun layoutMarkers(
    points: List<MapPoint>,
    obstacles: List<MapObstacle>,
    zoom: Double,
    selectedId: UUID?,
    clusterDistance: Double = 40.0,
    markerRadius: Double = 14.0,
): MarkerLayout
```

- [ ] **Step 1: Port the tests first.**
  - `ShieldCoreTests`, with `SampleData.events` ported as a test fixture. Its three query tests and `includeResolvedShowsTheResolvedSample` go through `matches` on that fixture instead of a provider. Not ported: `DecodingTests`; Task 4's mapping tests take their place.
  - `MapTypesTests`: the region, box parameter and cluster share tests. Not ported: the zoom tests (Step 3 has ours), the provider test and the ring tests (Phase 2).
  - `TimeStyleTests`, without the three `ReplayWords` lines (Phase 4).
  - `SourcesTests`, without the two refresh tests.
  - `FiltersTests`: the default, label, window, removing, quick filter and resolved-window tests.
  - `ClusterAreaTests`: `aClusterHoldsTheEventsInItsCell`, with its `iberia` fixture.
- [ ] **Step 2: Run them.** `./gradlew :core:model:test`. Expected: FAIL, unresolved references.
- [ ] **Step 3: Port the code** until they pass. `MapViewport.of` differs from Swift in one thing: MapLibre gives a real zoom, so it is not worked out from the width: `zoom = (floor(mapLibreZoom) + 1).coerceIn(0, 22)`. Test: 4.99 gives 5, 5.0 gives 6, 0.0 gives 1, 25.0 gives 22.
- [ ] **Step 4: Marker layout.** Copy the spike's `MarkerLayout.kt` and its 13 tests, on the real `Severity` and `UUID`. Then write the failing tests for what the spike lacked:

```kotlin
@Test
fun `a marker under a server cluster is hidden`() {
    // At zoom 3 one degree of longitude is 11.4 dp at the equator: 2 degrees are 22.8 dp, 5 are 56.9 dp.
    val near = point(longitude = 2.0)
    val far = point(longitude = 5.0)
    val cluster = MapObstacle(Coordinate(0.0, 0.0), clusterRadius(1_000)) // 28 dp, so markers keep 42 dp away
    val layout = layoutMarkers(listOf(near, far), listOf(cluster), zoom = 3.0, selectedId = null)
    assertEquals(listOf(near), layout.hidden)
    assertEquals(listOf(far), layout.markers)
}

@Test
fun `a selected marker is never hidden by a server cluster`() {
    val selected = point(longitude = 2.0)
    val cluster = MapObstacle(Coordinate(0.0, 0.0), clusterRadius(1_000))
    assertEquals(listOf(selected), layoutMarkers(listOf(selected), listOf(cluster), 3.0, selected.id).markers)
}

@Test
fun `a bigger cluster keeps markers further away`() {
    assertEquals(18.0, clusterRadius(2), 0.01)
    assertEquals(28.0, clusterRadius(1_000), 0.01)
    assertEquals(28.0, clusterRadius(50_000), 0.01)
}
```

- [ ] **Step 5: Implement.** Diameter: `36 + 20 * min(1, log10(max(count, 2) / 2.0) / log10(500.0))`, as `clusterArt.ts`; an `Int` division would round. A marker is hidden when its centre is nearer than the obstacle's radius plus `markerRadius`; between two markers the distance is `2 * markerRadius`, the spike's 28 dp. The app's own clusters use `clusterRadius(members.size)` the same way. Extreme and ash markers are never hidden, as in the spike's tests.
- [ ] **Step 6: Prove the API-level check.** Call `java.time.LocalDate.ofInstant(...)` in a scratch line. Expected: `:core:model:checkApiLevel` fails and names it. Undo.
- [ ] **Step 7: Run `./gradlew :core:model:check`.** Expected: PASS. **Commit** `android: core model`.

### Task 2: Generated API client

**Files:**
- Create: `shield-android/core/api/{build.gradle.kts,openapi-generator-ignore}`, `.../core/api/ApiJson.kt`
- Create: `fixtures/api/events-conflicts.json`, from `conflictDeathsComeWithTheLayer` in `MapProviderTests.swift`
- Modify: `shield-android/docs/parity-checklist.md` (a row for conflict deaths, ADR 46, Phase 4)
- Test: `.../core/api/{ContractTest,EnumToleranceTest,DatesTest}.kt`

**Interfaces:**
- Produces: DTOs in `com.fernandocorreia.shield.core.api.model` (suffix `Dto`), the nine Retrofit interfaces in `...core.api.endpoint`, and `ApiJson.tolerant`

- [ ] **Step 1: Move the spike's build and tests over** with the package renamed. The module uses `shield.kotlin.jvm`, not `shield.core.jvm`: generated classes fail explicit API mode. detekt excludes `/build/`, as in Khepri's `core/api/build.gradle.kts`. Expected: the 7 tests pass, with 17 fixtures decoding now.
- [ ] **Step 2: Count the special sites.** `normalizeSpec` also counts the `anyOf` unions, by kind, and the free-form objects it changed. Read today's numbers from a first run, write them down as expected values, and fail on any other with `normalizeSpec: <n> <what>, expected <m>`. Prove it with a wrong number, then undo.
- [ ] **Step 3: Write `EnumToleranceTest`.** Reflect over every generated enum used in a response: each has `UNKNOWN`, and decoding `"something_new"` gives it. Name the one exception, the query enum in `HistoricApi`, in the test. Also assert there are at least 15 enums, so an empty scan can't pass.
- [ ] **Step 4: Dates.** The Swift cases from `DateTranscoderTests`: no fraction, `.5`, nanoseconds, nanoseconds with `+01:00`, and garbage fails.
- [ ] **Step 5: Run `./gradlew :core:api:check`.** Expected: PASS. **Commit** `android: generated API client`.

### Task 3: Network

**Files:**
- Create: `shield-android/core/network/src/main/kotlin/com/fernandocorreia/shield/core/network/{ApiCall,ApiError,NetworkModule,EventStream}.kt`
- Test: `.../core/network/{ApiCallTest,ApiInterfacesTest,HttpCacheTest,EventStreamTest}.kt`

**Interfaces:**
- Consumes: `Outcome`, `LoadFailure`; `ApiJson`
- Produces: `suspend fun <T : Any, R> apiCall(map: (T) -> R, block: suspend () -> Response<T>): Outcome<R>`; `class EventStream` with `fun open(cursor: String?): Flow<StreamOutput>`; Hilt bindings for the nine interfaces, `@ApiBaseUrl String` (provided by `:app`), `@DefaultClient` and `@StreamingClient OkHttpClient`

Khepri's error envelope is not ours. Ours is `Error` in `openapi.yaml`: `{"error": true, "code", "reason", "requestId"?}`.

- [ ] **Step 1: Write the failing tests** for `apiCall`, one per row:

| Answer | Outcome |
|---|---|
| 200, valid | `Ok`, mapped |
| 200, HTML or a wrong shape | `Unreachable("Something went wrong loading events.")` |
| 400, `reason: "bad bbox"` | `Unreachable("Evenwatch couldn’t answer that request: bad bbox")` |
| 404, no readable reason | `Unreachable("Evenwatch couldn’t answer that request (404).")` |
| 429, `Retry-After: 7` | `RateLimited(7.seconds)`; message "Evenwatch is getting too many requests from this network. Try again in 7 s." |
| 429 without the header | `RateLimited(null)`; "… Try again shortly." |
| 500 | `Unreachable("Evenwatch’s server had a problem (500). Try again shortly.")` |
| 503 | `Unreachable("Evenwatch’s server is busy. Try again shortly.")` |
| unknown host | `Offline`; Android reports no network this way |
| the connection drops in the middle of an answer | `Offline`, as on iPhone |
| connection refused, or no answer in time | `Unreachable("Evenwatch’s server isn’t responding.")` |
| the coroutine is cancelled | the cancellation is thrown on |

- [ ] **Step 2: Run them, implement, run again.** `./gradlew :core:network:testDebugUnitTest`. Expected: FAIL (unresolved), then PASS.
- [ ] **Step 3: `ApiInterfacesTest`:** one call per generated interface against a stub that answers with its fixture. Assert the path and the query. For `listEvents` also assert: `since` is sent as `2026-11-15T14:20:00Z`, and the request has no `Accept` for `application/geo+json`, since the server then answers another shape.
- [ ] **Step 4: Cache.** `@DefaultClient` has a 64 MiB disk cache, and connect and read timeouts of 20 s: iPhone's limit is also on silence, not on the whole call. `HttpCacheTest`: an answer with `ETag` and `max-age=0` is asked for again with `If-None-Match`, and a 304 gives the first body. `@StreamingClient` has no cache, a 45 s read timeout and no call timeout; assert all three.
- [ ] **Step 5: Stream.** Move `EventStreamDecoder` (into `core:model`; `StreamUnavailable` is there already, because Phase 2's reconnecting reads `retryAfter` and features can't see `core:network`) and `EventStream` from the spike, with their 11 and 9 tests. `EventStream` takes `@StreamingClient`. The test that uses `okhttp-sse` comes along as test-only: it records why we have our own reader.
- [ ] **Step 6: Run `./gradlew :core:network:check :core:model:check`.** Expected: PASS. **Commit** `android: network and stream`.

### Task 4: Events and sources

**Files:**
- Create: `shield-android/core/data/src/main/kotlin/com/fernandocorreia/shield/core/data/{EventRepository,ApiEventRepository,EventMapping,DataModule}.kt`
- Test: `.../core/data/{EventMappingTest,ApiEventRepositoryTest}.kt`

**Interfaces:**
- Consumes: `apiCall`, `EventsApi`, `SourcesApi`
- Produces:

```kotlin
public interface EventRepository {
    public suspend fun snapshot(query: EventQuery, viewport: MapViewport): Outcome<MapSnapshot>
    public suspend fun sources(): Outcome<List<Source>>
    public fun changes(cursor: String?): Flow<LiveUpdate>
}
```

- [ ] **Step 1: Write the failing mapping tests** on `events.json`, `events-clusters.json` and `sources.json`, with the values asserted in `mapsEventsOntoDomainTypes`, `unknownTypeBecomesOther`, `snapshotSendsViewportAndKeepsClusters`, `mapsSources` and `mapsWhatASourceCoversAndItsTerms`. As in `Mapping.swift`: an unknown type is `Other`; an unknown severity is left out of a cluster's split; a cluster without four numbers in `bbox` is dropped. New, because Swift fails the whole answer there: an unknown kind is `Observed`, status `Active` and severity `Minor`; an event with a bad id, or a source with a bad address, is left out and the rest load.
- [ ] **Step 2: Write the failing query tests**, from `sendsTheQueryAsFilters`, `includeResolvedAsksForBothStatuses` and `hazardsByDefaultConflictsOnlyWhenNamed`: with `now` 2026-11-16T14:20:00Z, severe and up, country PT, the query is exactly `severity=extreme,severe`, `kind=forecast,observed,warning`, `country=PT`, `since=2026-11-15T14:20:00Z`, plus `bbox` and `zoom`. `since` has whole seconds.
- [ ] **Step 3: Run them.** `./gradlew :core:data:testDebugUnitTest`. Expected: FAIL, unresolved references.
- [ ] **Step 4: Implement.** `ApiEventRepository(events: EventsApi, sources: SourcesApi, stream: EventStream, clock: java.time.Clock)`. Events are matched against the query again on the phone, as in Swift, so the time window is exact. Until Task 5, `changes` returns `emptyFlow()`.
- [ ] **Step 5: Run `./gradlew :core:data:check`.** Expected: PASS. **Commit** `android: events and sources`.

### Task 5: Live changes, wiring and a real run

**Files:**
- Create: `shield-android/core/data/src/main/kotlin/com/fernandocorreia/shield/core/data/LiveChanges.kt`
- Create: `shield-android/app/src/main/kotlin/com/fernandocorreia/shield/AppModule.kt`
- Test: `.../core/data/LiveChangesTest.kt`, `shield-android/app/src/test/kotlin/com/fernandocorreia/shield/HiltGraphTest.kt`, `shield-android/app/src/androidTest/kotlin/com/fernandocorreia/shield/LocalApiTest.kt`
- Modify: `shield-android/{CLAUDE.md,docs/parity-checklist.md}`, `docs/BACKLOG.md`

**Interfaces:**
- Consumes: `EventStream`; `LiveChange`, `LiveUpdate` and `StreamUnavailable` from Task 1
- Produces: `EventRepository.changes` for real; `StreamUnavailable` reaches the collector as an exception

- [ ] **Step 1: Write the failing tests**, from `LiveStreamAPITests`: every event name to its change; an unknown name or an unreadable payload gives `LiveUpdate(null, cursor)`, so the cursor still moves; a heartbeat gives a cursor only; the first connection sends no `Last-Event-ID`; 429 and 503 carry `Retry-After`. And across two connections: the first is cut in the middle of change 43, the second is opened with the last cursor received, 42, and delivers 43.
- [ ] **Step 2: Run, implement, run again.** Expected: FAIL (unresolved), then PASS.
- [ ] **Step 3: `HiltGraphTest`:** the app's graph gives an `EventRepository`. `AppModule` provides `@ApiBaseUrl` from `BuildConfig.API_BASE_URL` and `Clock.systemUTC()`.
- [ ] **Step 4: Run it for real, locally.** With a local API and its database (`backend/Makefile`; use your own port if 8080 is taken, and pass it as `SHIELD_API_PORT`), run `LocalApiTest` on `shield37`: load the world, load the sources, then follow the stream for 50 s and see `Ready` and two cursors. It takes the repository from the real `ShieldApplication` through an entry point, not from a test graph, and grants `ACCESS_LOCAL_NETWORK` first (`GrantPermissionRule`, from Android 17): without it every call times out. The test is skipped unless the runner argument `localApi=true` is given, so CI never needs a server. Expected: PASS. Run it on `shield28` too.
- [ ] **Step 5: Documents.** Split the checklist's stream row first: resuming and the 45 s limit are Phase 1, backoff is Phase 2 (`LiveConnection`). Tick what is done there and in `BACKLOG.md` (A1). Add to `BACKLOG.md` A2: check on `minified` that R8 keeps the API's classes, with the first screen that loads events. `CLAUDE.md`: status, and the module list as built.
- [ ] **Step 6: Run `./gradlew check`** and CI. **Commit** `android: live changes`. Fable reviews the whole branch, then the PR leaves draft. The owner merges.
