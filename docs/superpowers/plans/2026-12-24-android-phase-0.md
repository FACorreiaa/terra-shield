# Android Phase 0: Spikes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** prove the three things the Android app depends on (map with sheet and clusters, generated client, live stream) before any product code is written.

**Architecture:** one throwaway Gradle build in `shield-android/spikes/`. `:logic` is plain Kotlin (clustering, stream decoder), `:client` is the generated API client, and `:map` is a small app with one screen. The build is never part of the product; `:logic` files that pass are moved into `core:model` and `core:network` in Phase 1 with their tests.

**Tech Stack:** Kotlin, Jetpack Compose, MapLibre Native Android, OkHttp, OpenAPI Generator, kotlinx.serialization, JUnit 5, MockWebServer.

**Spec:** `docs/superpowers/specs/2026-12-24-android-app-design.md`

## Global Constraints

- Start from the versions in `apps/north/north-android-app/gradle/libs.versions.toml` (Kotlin 2.4.21, AGP 9.5.2, OkHttp 5.5.1, OpenAPI Generator 7.27.0). MapLibre Native is 13.8.1. No other new library.
- minSdk 28, targetSdk and compileSdk 37.
- Package root `com.fernandocorreia.shield`; spike app id `com.fernandocorreia.shield.spike`.
- `:logic` has no Android and no OkHttp dependency.
- Tests never call a real feed, the production API or a real AI provider.
- `JAVA_HOME` (JDK 21), `ANDROID_HOME`, `ANDROID_AVD_HOME` and `GRADLE_USER_HOME` come from the shell profile and point at the external drive. Keep them there; the internal disk is small.
- Create our own emulators, `shield28` and `shield37`, from the installed images. The `khepri*` and `loci*` ones belong to other sessions; never start, wipe or stop them.
- No secrets, and no private paths in committed code.

## Review Focus

1. Two events at the same point, one selected: the selected one stands alone and is never hidden (Task 2).
2. Events on both sides of ±180°: neighbours on screen cluster together (Task 2).
3. The stream is cut in the middle of a line or a multi-byte character: no broken event, and the cursor stays at the last complete block (Task 4).
4. An event type or enum value this build doesn't know: the list still loads (Task 3).
5. The sheet is dragged while the map is still moving: the map keeps its gesture, and its bottom inset ends equal to the sheet's resting height (Task 5).

---

### Task 1: Spike build and basemap export

**Files:**
- Create: `shield-android/spikes/{settings.gradle.kts,build.gradle.kts,gradle.properties,gradlew,gradle/}` (wrapper and catalog copied from North, trimmed to what is used)
- Create: `shield-android/spikes/{logic,client,map}/build.gradle.kts`
- Create: `shield-app-web/apps/web/tools/export-basemap.ts`
- Create: `shield-android/spikes/map/src/main/assets/basemap.json` (generated)

**Interfaces:**
- Produces: `vpx ./tools/export-basemap.ts <out> [--check]`, run in `shield-app-web/apps/web`. It writes `basemapStyle("mercator")` as JSON without the `sky` and `projection` keys, which MapLibre Native 13.8.1 does not use. `--check` exits 1 when the file differs.

- [ ] **Step 1:** Write `export-basemap.ts`: import `basemapStyle`, drop the two keys, sort nothing, indent 2, end with a newline.
- [ ] **Step 2:** Run it twice, the second time with `--check`. Expected: exit 0. Change one character of the output and run `--check`. Expected: exit 1. Regenerate.
- [ ] **Step 3:** Create the Gradle build with the three modules. Run `./gradlew projects`. Expected: `:client`, `:logic`, `:map`.
- [ ] **Step 4:** Run `vp check` in `shield-app-web`. Expected: no findings.
- [ ] **Step 5:** Commit: `android: spike build and basemap export`.

### Task 2: Clustering in plain Kotlin

**Files:**
- Create: `shield-android/spikes/logic/src/main/kotlin/com/fernandocorreia/shield/spike/cluster/MarkerLayout.kt`
- Test: `shield-android/spikes/logic/src/test/kotlin/com/fernandocorreia/shield/spike/cluster/MarkerLayoutTest.kt`

**Interfaces:**
- Produces:

```kotlin
enum class Severity { Minor, Moderate, Severe, Extreme }
enum class Group { Hazard, Conflict, Ash }
data class MapPoint(val id: String, val latitude: Double, val longitude: Double, val severity: Severity, val group: Group, val resolved: Boolean = false)
data class MarkerCluster(val latitude: Double, val longitude: Double, val group: Group, val members: List<MapPoint>)
data class MarkerLayout(val clusters: List<MarkerCluster>, val markers: List<MapPoint>, val hidden: List<MapPoint>)
/** [zoom] is MapLibre's (512 px tiles). Distances are in dp. */
fun layoutMarkers(points: List<MapPoint>, zoom: Double, selectedId: String?, clusterRadius: Double = 40.0, collisionRadius: Double = 28.0): MarkerLayout
```

Rules, from `MapAnnotations.swift:163-176` and `:240-248`:
- Below **API zoom 6**, which is MapLibre zoom 5, nothing is clustered here; the server does it.
- Hazards cluster with hazards and conflicts with conflicts. Ash, resolved and selected points never join.
- Greedy: take seeds by severity (highest first), then id. A seed collects the free points of its group within `clusterRadius`. Two or more make a cluster, placed at the mean of its members' projected positions.
- Collision priority, high to low: selected, extreme and ash (never hidden); severe hazards; moderate; minor; conflicts by severity; resolved. A lower one within `collisionRadius` of a higher one goes to `hidden`. Ash hides nothing.

- [ ] **Step 1: Write the failing tests**, each one a direct `layoutMarkers` call:
  - `points far apart stay markers`: Lisbon and Tokyo, zoom 6 → 0 clusters, 2 markers.
  - `near hazards become one cluster`: three points within 0.01° at zoom 6 → 1 cluster of 3, 0 markers.
  - `hazards and conflicts cluster apart`: two of each at one place → 2 clusters, one per group.
  - `ash and resolved never join`: two hazards, one ash and one resolved at one place → cluster of 2; ash is in `markers`; the resolved one is in `hidden`.
  - `the selected twin stands alone`: two hazards at the same point, one selected → 0 clusters; the selected one is in `markers` and the other in `hidden`.
  - `clusters form across the date line`: longitudes 179.999 and -179.999 at zoom 6 → 1 cluster whose longitude has an absolute value above 179.9.
  - `extreme is never hidden`: extreme and selected minor at the same point → both in `markers`.
  - `below zoom 5 nothing clusters`: three near points at zoom 4.9 → 0 clusters.
  - `every point is accounted for`: 1,000 seeded random points → members + markers + hidden = 1,000 with no repeated id.
  - `order of input does not matter`: the same 1,000 shuffled → equal layouts, compared as sets.
- [ ] **Step 2:** Run `./gradlew :logic:test`. Expected: compilation fails, `layoutMarkers` is unresolved.
- [ ] **Step 3:** Implement with a grid of `clusterRadius` cells in world pixels, `512 * 2^zoom` wide, wrapping horizontally.
- [ ] **Step 4:** Run `./gradlew :logic:test`. Expected: PASS.
- [ ] **Step 5:** Add a test that lays out 5,000 points and prints the time. Record it in the result file; the target is under 16 ms on the JVM after warm-up. Do not assert on time.
- [ ] **Step 6:** Commit: `android: spike marker layout`.

### Task 3: Generated client

**Files:**
- Create: `shield-android/spikes/client/build.gradle.kts` (`normalizeSpec`, `generateClient`), from `apps/north/north-android-app/core/api/build.gradle.kts:60-240`
- Create: `fixtures/api/events.json`, `fixtures/api/sources.json` (the two payloads in `shield-api/Tests/ShieldAPITests/APIEventProviderTests.swift:10-59`), plus one JSON file per route from the other test files in that folder that hold a success response
- Test: `shield-android/spikes/client/src/test/kotlin/com/fernandocorreia/shield/spike/client/ContractTest.kt`

**Interfaces:**
- Consumes: `backend/api/openapi.yaml`, read in place.
- Produces: DTOs suffixed `Dto` and Retrofit interfaces; a JSON instance named `ApiJson.tolerant`.

`normalizeSpec` differs from North's in three ways:
- An `anyOf` of an enum and `type: string` becomes a plain `type: string`. There are four: `OpenEventType`, `OpenCategory`, and the `kind` of historic sites and of bases.
- An `anyOf` of two object schemas becomes a free-form object, which the mapper reads by the collection's `aggregation`. There are two: the `properties` of fires and of historic sites (single item or grid cell). `normalizeSpec` fails on any other `anyOf`.
- `streamEvents` and `askAgent` (event streams), and `getMetrics`, `getOpenAPI`, `getLive` and `getReady` are removed. That leaves 15 operations.

- [ ] **Step 1: Write the failing tests:**
  - `every fixture decodes`: each file in `fixtures/api/` has an entry in a name-to-serializer map, and decodes.
  - `nanoseconds survive`: the first event's `updatedAt` equals `Instant.parse("2026-11-16T13:34:00.123456789Z")`.
  - `an unknown event type is kept`: `events.json` with `"earthquake"` replaced by `"landslide"` decodes, and `type == "landslide"`.
  - `an unknown severity is UNKNOWN`: the same with `"severe"` replaced by `"apocalyptic"` decodes to the enum's `UNKNOWN`.
  - `an unknown field is ignored`: an extra `"future": 1` on an event decodes.
  - `a grid cell and a single fire both decode`: one fixture of each, read by `aggregation`.
  - `attrs keep nested values`: `attrs.nested.a[1]` is `"b"`.
  - `fifteen operations are generated`: `normalizeSpec` fails the build when the count is not 15.
- [ ] **Step 2:** Run `./gradlew :client:test`. Expected: FAIL, no generated client.
- [ ] **Step 3:** Write the two Gradle tasks and `ApiJson` (`ignoreUnknownKeys = true`, `explicitNulls = false`), with North's Instant serializer.
- [ ] **Step 4:** Run `./gradlew :client:test`. Expected: PASS.
- [ ] **Step 5:** Commit: `android: spike generated client`.

### Task 4: Live stream reader

**Files:**
- Create: `shield-android/spikes/logic/src/main/kotlin/com/fernandocorreia/shield/spike/stream/EventStreamDecoder.kt`
- Create: `shield-android/spikes/client/src/main/kotlin/com/fernandocorreia/shield/spike/stream/EventStream.kt`
- Test: `EventStreamDecoderTest.kt` in `:logic`, `EventStreamTest.kt` in `:client`

**Interfaces:**
- Produces:

```kotlin
sealed interface StreamOutput {
    data class Message(val id: String?, val event: String, val data: String) : StreamOutput
    data class Cursor(val id: String) : StreamOutput
}
class EventStreamDecoder(lastEventId: String? = null) {
    val lastEventId: String?
    fun feed(byte: Byte): StreamOutput?
}
class StreamUnavailable(val status: Int, val retryAfter: Duration?) : IOException()
/** Cold: one connection per collection. Completes when the server closes it. */
class EventStream(client: OkHttpClient, baseUrl: HttpUrl) { fun open(cursor: String?): Flow<StreamOutput> }
```

Port `shield-core/Sources/ShieldCore/ServerSentEvents.swift:22-145` and `shield-api/Sources/ShieldAPI/LiveStream.swift:71-117`. The client has a 45 s read timeout, no call timeout and no cache. Requests send `Accept: text/event-stream`, `Cache-Control: no-cache`, and `Last-Event-ID` when there is a cursor.

- [ ] **Step 1: Write the failing decoder tests:**
  - `id only block is a cursor`: `id: 42\n\n` → `Cursor("42")`.
  - `a repeated heartbeat is reported again`: the same block twice → two cursors.
  - `message carries the last id`: `id: 7\nevent: event.updated\ndata: {}\n\n` → `Message("7", "event.updated", "{}")`.
  - `crlf, cr and lf all end lines`: the same message in each form gives the same output.
  - `several data lines join with a newline`: `data: a\ndata: b\n\n` → data `"a\nb"`, event `"message"`.
  - `comments and unknown fields are skipped`: `: hi\nfoo: bar\n\n` → nothing.
  - `split characters survive`: a message with `São Tomé`, fed byte by byte, is intact.
  - `an unfinished block is dropped`: `event: x\ndata: half` with no blank line → nothing.
- [ ] **Step 2:** Run `./gradlew :logic:test`. Expected: compilation fails.
- [ ] **Step 3:** Implement the decoder. Run again. Expected: PASS.
- [ ] **Step 4: Write the failing connection tests** with MockWebServer:
  - `the cursor is sent`: `open("99")` → the request has `Last-Event-ID: 99`.
  - `no cursor, no header`: `open(null)` → the header is absent.
  - `429 carries Retry-After`: status 429 with `Retry-After: 7` → `StreamUnavailable(429, 7.seconds)`.
  - `silence ends the stream`: with the read timeout set to 200 ms and a stalled body → the flow fails with `IOException`.
  - `heartbeats keep it open`: timeout 200 ms and a heartbeat every 100 ms for 1 s → no failure, at least 8 cursors.
  - `cancelling closes the connection`: cancel the collector → the call is cancelled within 1 s.
- [ ] **Step 5:** Implement `EventStream`. Run `./gradlew :client:test`. Expected: PASS.
- [ ] **Step 6:** Add a test, `okhttp sse misses the heartbeat`, that feeds `id: 42\n\n` through `EventSources` and asserts no callback. It documents why we have our own reader. `okhttp-sse` is a test-only dependency.
- [ ] **Step 7:** Run the local API (`cd backend && make db-up migrate run`), open the stream from a small `main`, and leave it for 2 minutes. Expected: `ready`, then a cursor about every 20 s. Save the log lines for the result file. Stop only the server you started.
- [ ] **Step 8:** Commit: `android: spike live stream reader`.

### Task 5: Map, sheet, clusters and TalkBack on a device

**Files:**
- Create: `shield-android/spikes/map/src/main/kotlin/com/fernandocorreia/shield/spike/map/{SpikeActivity,MapHost,MarkerBitmaps,ThreeStopSheet,MarkerSemantics}.kt`
- Test: `shield-android/spikes/map/src/androidTest/kotlin/com/fernandocorreia/shield/spike/map/SpikeTest.kt`

**Interfaces:**
- Consumes: `layoutMarkers`, `MapPoint` and `MarkerLayout` (Task 2); `basemap.json` (Task 1); 500 fixed sample points generated from a seed.
- Produces: findings, not code to keep. The names Phase 1 will reuse are `MapHost` (owns the one `MapView`) and `ThreeStopSheet` (`Peek`, `Medium`, `Large`).

What the screen does:
- Full-screen map with `basemap.json`, rotation and pitch off, and the credit visible above the sheet.
- Markers and clusters from `layoutMarkers`, drawn as symbol layers from cached bitmaps, recomputed on camera idle. Tapping a marker selects it; tapping a cluster lists its members in the sheet.
- A sheet with three stops: peek at its content's measured height, medium at half, large under the status bar. The list scrolls only at large, or when it is not at its top. The map takes touches above the sheet and is inert at large. The sheet's resting height is the map's bottom inset.
- Up to 50 invisible, labelled, clickable nodes over the visible markers, most severe first. The map view itself is hidden from TalkBack.
- At 840 dp wide and 480 dp high, a side panel replaces the sheet, with the same `MapView`. The activity handles `screenSize|smallestScreenSize|screenLayout|orientation` itself.

- [ ] **Step 1:** Create the emulators `shield28` and `shield37` with `avdmanager`.
- [ ] **Step 2:** Build the screen in this order, installing after each: map, markers, sheet, nodes, side panel.
- [ ] **Step 3: Write the device tests:**
  - `basemap loads without style errors`: no `MapLibre` error in the listener within 20 s.
  - `the inset follows the sheet`: drag to medium during a fling → after both settle, the map's bottom padding equals the sheet's height within 1 px.
  - `a marker can be activated by its node`: find the first node by its label, click it → it is the selected one.
  - `one map view survives a size change`: resize to 900×600 dp → same `MapView` instance, same centre within 0.01°, same selection.
- [ ] **Step 4:** Run `./gradlew :map:connectedDebugAndroidTest` on both emulators. Expected: PASS on both.
- [ ] **Step 5:** Repeat with the OpenGL artifact (`org.maplibre.gl:android-sdk-opengl`). Record for each backend and emulator: does it draw, crashes, frame times while panning (`dumpsys gfxinfo`), APK size.
- [ ] **Step 6:** Take screenshots of peek, medium, large and the side panel, and one of the web map at the same place, for the basemap comparison.
- [ ] **Step 7:** Commit: `android: spike map, sheet and markers`.

### Task 6: Results

**Files:**
- Create: `shield-android/docs/spikes/{S1-map,S2-client,S3-stream}.md`, in the shape of North's `docs/spikes/TEMPLATE.md` (question, what was tried, result, decision, follow-ups)
- Modify: the design doc, ADR 45 and `docs/BACKLOG.md` (tick A0), where a result changes them

- [ ] **Step 1:** Write the three results with evidence: test output, log lines, measurements, screenshots. Say plainly what was only checked on an emulator; a real phone is still to come.
- [ ] **Step 2:** Decide Vulkan or OpenGL, the final cluster and collision radii, and whether minSdk 28 stands.
- [ ] **Step 3:** Ask Fable to review the results against the design.
- [ ] **Step 4:** Commit: `docs: Android spike results`, and open the PR. Phase 1's plan is written after it.
