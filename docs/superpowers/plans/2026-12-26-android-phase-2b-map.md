# Android Phase 2b: Live Map Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** the map shows live events: markers, clusters, the selected event's area or track, arrivals and the status capsule, for people who see it and people who listen to it.

**Architecture:** marker drawing lives in `core:designsystem`, on Compose's `DrawScope`, so map bitmaps, list rows and screenshots share one drawing. `core:map` turns a `MapContent` value into MapLibre sources and layers, runs `layoutMarkers` when the camera rests or the content changes, and reports taps and the viewport. What moves or can be focused is a Compose overlay above the map. `MonitorScreen` joins this with 2a's `MonitorState`.

**Tech Stack:** Kotlin, Compose, MapLibre Native 13.8.1 (OpenGL), Roborazzi, Compose UI tests on devices.

**Spec:** `docs/superpowers/specs/2026-12-24-android-app-design.md`; spike results in `shield-android/docs/spikes/S1-map.md`

**Needs:** `2026-12-26-android-phase-2a-state.md`, merged. Own branch and PR.

## Global Constraints

- Behaviour comes from the Swift code; how to draw it with MapLibre, from `shield-app-web/apps/web/src/features/map`. Read both before porting.
- Colours, sizes, alphas and durations are tokens. A missing one is added to `design/tokens.json` and generated.
- Only `core:map` sees MapLibre. Its public types are ours.
- No layer animates inside MapLibre: a pulse there would redraw the whole map on every frame. With "Remove animations" on, the pulse is a still double ring and arrivals only fade.
- Two severities, never merged. Stale and resolved events are muted, never hidden without a word.
- Tests that aren't device tests use a flat map. Device tests run on Android 9 and 17, with `ANDROID_SERIAL` set.
- No new library.

**Measured on Android 9, 2026-12-26 (MapLibre 13.8.1, OpenGL):**

- `Projection.getVisibleCoordinateBounds` gives north, east, south, west, and does not wrap: around Fiji, east 189 and west 169. It covers the whole view, also under panels.
- A line from 175 to 185 is drawn on both sides of ±180°. From 175 to −175 it goes the long way round, so every shape is unwrapped first.
- At the smallest zoom a portrait phone shows about 174° of longitude, not the whole world.
- 900 px of bottom inset at zoom 6 moves the whole view's bounds from 42.6–34.6 to 41.1–32.8. The part left free is 41.1–36.3, inside the first.

## Review Focus

1. A storm's cone and track across ±180° are one shape on both sides of the line, on a device (Task 4).
2. The camera moves while a marker layout is being worked out: the old layout is never drawn over the new view (Task 3).
3. The person taps between two markers, or on a marker near a cluster: the nearest within 24 dp opens, and an empty spot closes the panel (Task 3).
4. TalkBack users get clusters and always the selected marker, and never a node that a panel covers (Task 5).
5. The phone is offline at the first start: the map and the capsule say so, and data load when the network returns (Task 6).

---

### Task 1: Glyphs and marker tokens

**Files:**
- Create: `shield-app-web/apps/web/tools/export-glyphs.ts`
- Generate: `shield-android/core/designsystem/src/main/kotlin/com/fernandocorreia/shield/core/designsystem/Glyphs.gen.kt`
- Create: `shield-android/core/designsystem/src/main/assets/licenses/lucide.txt`
- Modify: `scripts/generate-tokens.mjs`, `.github/workflows/ci-web.yml`, `shield-android/CLAUDE.md`
- Test: `shield-android/core/designsystem/src/test/kotlin/.../GlyphsTest.kt`

**Interfaces:**
- Produces:

```kotlin
public class Glyph(public val paths: List<String>) // 24 x 24, stroke 2, round caps and joins, as Lucide draws them
public object Glyphs { public val activity: Glyph /* … one per icon */ }
public val HazardType.glyph: Glyph       // from the token's webIcon
public val Severity.shape: SeverityShape // Circle, Diamond, Triangle, Octagon
public val Severity.markerScale: Float   // 0.8, 1.0, 1.15, 1.3
```

SF Symbols may not be used on Android, so the glyphs are the web's: Lucide, ISC licence, whose text ships with the app and is shown in Phase 7.

- [ ] **Step 1: Write the exporter**, as `export-basemap.ts` is, with `--check`. It exports the icons that `hazardType.*.webIcon` names and those the screens use: `x`, `chevron-left`, `chevron-right`, `share-2`, `external-link`, `rotate-cw`, `map`, `zoom-in`, `wifi-off`, `clock`. `circle`, `line`, `rect`, `polyline` and `ellipse` become path data. An unknown element fails the export.
- [ ] **Step 2: Extend the token generator** with shape, scale and glyph name. An icon in the tokens that the exporter doesn't know fails the Kotlin build.
- [ ] **Step 3: `GlyphsTest`:** every `HazardType` has a glyph with at least one path, and `PathParser` reads each one to a shape inside 0–24.
- [ ] **Step 4: CI.** `ci-web.yml` runs the exporter with `--check` beside the basemap's, and starts on changes to the generated file. Prove it: change one character, see it fail, undo.
- [ ] **Step 5: Run** `node scripts/generate-tokens.mjs --check` and `./gradlew :core:designsystem:check`. Expected: PASS. **Commit** `android: hazard glyphs and marker tokens`.

### Task 2: Marker and cluster drawing

**Files:**
- Create: `shield-android/core/designsystem/src/main/kotlin/com/fernandocorreia/shield/core/designsystem/marker/{MarkerArt,ClusterArt,MarkerPaths,HazardMarker,ClusterMarker}.kt`
- Test: `.../designsystem/marker/{MarkerPathsTest,MarkerScreenshotTest}.kt`
- Modify: `ModuleGraph.kt` only if the check asks for it: `core:designsystem` may already depend on `core:model`

**Interfaces:**
- Produces:

```kotlin
public data class MarkerArt(val type: HazardType, val severity: Severity, val kind: EventKind, val muted: Boolean, val selected: Boolean = false, val stillPulse: Boolean = false)
public data class ClusterArt(val count: Int, val shares: List<SeverityShare>)
public fun DrawScope.drawMarker(art: MarkerArt)
public fun DrawScope.drawCluster(art: ClusterArt, text: TextMeasurer)
public fun MarkerArt.size(): Dp // 28 dp times the severity's scale, 1.15 more when selected, and room for ring and shadow
@Composable public fun HazardMarker(art: MarkerArt, modifier: Modifier = Modifier)
@Composable public fun ClusterMarker(art: ClusterArt, modifier: Modifier = Modifier)
```

- [ ] **Step 1: `MarkerPathsTest`:** the corner points of each shape in a 28-unit box equal those of `markerArt.ts`; copy its test's numbers. The cluster's ring shares add up to 360° less the gaps, as `clusterArt.test.ts` has it.
- [ ] **Step 2: Run, port, run again.** The numbers come from `MarkerShape.swift`, `HazardMarker.swift` and `ClusterMarker.swift`. Expected: FAIL, then PASS.
- [ ] **Step 3: Screenshots:** one sheet with every severity by every kind, muted and selected; one with all types; one with clusters of 2, 40, 1,000 and 50,000 and one, two and four severities. Compare each with the web's and look at them before committing.
- [ ] **Step 4: Run `./gradlew :core:designsystem:check`.** Expected: PASS. **Commit** `android: marker drawing`.

### Task 3: Markers, clusters, viewport and taps on the map

**Files:**
- Modify: `shield-android/core/map/src/main/kotlin/com/fernandocorreia/shield/core/map/{MapSurface,MapHost}.kt`
- Create: `.../core/map/{MapContent,MarkerLayer,MarkerImages,PlacedMarkers}.kt`
- Test: `.../core/map/{PlacedMarkersTest,ViewportTest}.kt`; device: `.../core/map/{MapHostTest,MarkerLayerTest}.kt`
- Modify, because they implement `MapSurface`: `FlatMap.kt` in `feature:monitor`'s tests, `MainActivityTest.kt` in `:app`
- Uses: the spike's `MapHost.kt` and `MarkerBitmaps.kt`

**Interfaces:**
- Consumes: `layoutMarkers`, `MarkerLayout`, `MarkerArt`, `ClusterArt`
- Produces:

```kotlin
/** [label] is what TalkBack says, built by the screen. */
public data class EventMarker(val event: HazardEvent, val muted: Boolean, val label: String)
public data class ServerCluster(val cluster: EventCluster, val label: String)
public data class MapContent(
    val events: List<EventMarker> = emptyList(),
    val clusters: List<ServerCluster> = emptyList(),
    val selectedId: UUID? = null,
    val shape: EventShape? = null, // Task 4
    val arrivals: Set<UUID> = emptySet(),
)

public sealed interface MapEvent {
    public data class ViewportChanged(val viewport: MapViewport) : MapEvent
    public data class EventTapped(val id: UUID) : MapEvent
    public data class ServerClusterTapped(val cluster: EventCluster) : MapEvent
    public data class ClusterTapped(val ids: List<UUID>) : MapEvent
    public data object EmptyTapped : MapEvent
}

public interface MapSurface {
    @Composable public fun Content(content: MapContent, insets: MapInsets, onEvent: (MapEvent) -> Unit, modifier: Modifier)
    /** Moves the camera so that [box] fits what the panels leave free, at least [minimumSpan] degrees high and wide. */
    public fun frame(box: GeoBox, minimumSpan: Double = 0.5)
}
```

- [ ] **Step 1: `ViewportTest`** on a pure function from MapLibre's four edges and zoom to `MapViewport`: Fiji (north 3.4, east 189, south −35.4, west 169, zoom 4) gives a box from 169 to −171 at zoom 5; the smallest zoom (85.1, 87.2, −85.1, −87.2, 0.9) gives −87.2 to 87.2 at zoom 1; 400° of longitude give the whole world.
- [ ] **Step 2: `PlacedMarkersTest`** on the pure step from `MapContent` and zoom to features: below zoom 6 server clusters are obstacles; draw order is clusters, then resolved, then severity, the selected one last; a cluster of ours contains the ids that `layoutMarkers` gave it; an arrival is left out while the overlay draws it.
- [ ] **Step 3: Run, implement, run again.** `./gradlew :core:map:testDebugUnitTest`. Expected: FAIL, then PASS. The layout runs on `Dispatchers.Default` in one job that a newer camera rest or content cancels. Images are made on demand and kept by `MarkerArt` or `ClusterArt`. After a rest that only the insets caused, the viewport is sent when the free part (`getVisibleRegion(false)`) is not inside the box last sent; otherwise each selection that lifts the sheet would load again.
- [ ] **Step 4: Device tests** in `MarkerLayerTest`, on both Androids:

| Case | Expected |
|---|---|
| tap 20 dp beside a lone marker | `EventTapped` |
| tap between two markers, 10 and 18 dp away | the nearer one |
| tap 60 dp from anything | `EmptyTapped` |
| tap a server cluster, and one of ours | the cluster; its ids |
| 500 events replaced while the camera moves | after rest, only the new ones; no image is missing |
| the insets grow | no `ViewportChanged`: what is left free was loaded already |
| the map is moved under a tall sheet, then the insets shrink | one `ViewportChanged` |

- [ ] **Step 5: `frame`:** on a device, a box across ±180° ends centred on 180 in the free part, not on 0. It waits for a gesture to end, as the insets do.
- [ ] **Step 6: The opening view.** The map opens at its smallest zoom, centred on longitude 10 as `worldRegion` is on iPhone (today it is longitude 0, zoom 1). `frame(GeoBox.World)` goes back there; 2c's "Zoom out" uses it. Device test: after a pan to Fiji, it is centred on 10 again.
- [ ] **Step 7: Memory.** `MapHost` passes `onTrimMemory` and `onLowMemory` on to `MapView.onLowMemory` through `ComponentCallbacks2`, and unregisters in `onDestroy`.
- [ ] **Step 8: Run `./gradlew :core:map:check`** and the device tests. Expected: PASS. **Commit** `android: live markers`.

### Task 4: Areas, tracks and cones

**Files:**
- Create: `shield-android/core/map/src/main/kotlin/com/fernandocorreia/shield/core/map/{EventShape,ShapeLayers}.kt`
- Test: `.../core/map/EventShapeTest.kt`; device: `.../core/map/ShapeLayersTest.kt`

**Interfaces:**
- Produces: `public data class EventShape(val geometry: EventGeometry, val kind: EventKind, val severity: Severity, val muted: Boolean, val track: List<Coordinate>)`

- [ ] **Step 1: `EventShapeTest`:** Dora's cone (`event-detail-dora.json`) gives rings with no step longer than 180° between neighbours; the track's longitudes are near the cone's; a point gives no feature; a polygon keeps its holes.
- [ ] **Step 2: Implement** with `EventGeometry.unwrapped`. Layers, from the bottom: fill, outline, track, track dots, then Task 3's markers.

| Kind | Fill | Outline |
|---|---|---|
| observed | 0.18 | 1.5 dp |
| warning | 0.10 | 2 dp |
| forecast | none | 1.5 dp, dashed 6 and 4 dp |

  The track is 2 dp, its dots have a 3.5 dp radius and a 1.5 dp dark ring at 60 % black. Muted shapes use the muted colour.
- [ ] **Step 3: Device test:** Dora's cone with the camera at 179 and at −179: `queryRenderedFeatures` finds the fill on both sides of the line each time, and not at longitude 0.
- [ ] **Step 4: Run both.** Expected: PASS. **Commit** `android: event areas and tracks`.

### Task 5: What moves, and what TalkBack reads

**Files:**
- Create: `.../core/map/{MarkerOverlay,OverlayNodes}.kt`
- Test: `.../core/map/{OverlayNodesTest,MarkerOverlayTest}.kt`; device: `.../core/map/MarkerSemanticsTest.kt`
- Uses: the spike's `MarkerSemantics.kt`

**Interfaces:**
- Consumes: the placed markers of Task 3, as pixel positions while the camera rests
- Produces: `internal fun overlayNodes(placed: List<Placed>, free: Rect, selectedId: UUID?): List<Node>`

- [ ] **Step 1: `OverlayNodesTest`:** at most 50 nodes, the most severe first; clusters count by their highest severity; the selected marker is always among them; a marker whose centre is under a panel gives none; the order read aloud is severity, then top to bottom.
- [ ] **Step 2: `MarkerOverlayTest`** with a paused Compose clock: an arrival goes from scale 0.6 and alpha 0 to 1 in 400 ms, and the map's own marker takes over at the end; an extreme marker's ring goes from scale 1 to 1.9 and alpha 0.45 to 0 in 1.8 s and starts again; with animations off nothing scales, and the still double ring is drawn. The overlay is empty while the camera moves, and an arrival cut short by a move is shown whole.
- [ ] **Step 3: Implement.** Nodes are 48 dp, clickable, and carry the content's label. The map view itself stays hidden from TalkBack.
- [ ] **Step 4: Device test:** the accessibility tree of the real window has the marker's label, and its click action sends `EventTapped`.
- [ ] **Step 5: Run both.** Expected: PASS. **Commit** `android: marker motion and TalkBack`.

### Task 6: The screen

**Files:**
- Modify: `shield-android/feature/monitor/src/main/kotlin/com/fernandocorreia/shield/feature/monitor/MonitorScreen.kt`, its `res/values/strings.xml`, `MainActivity.kt`
- Create: `.../feature/monitor/{MonitorRoute,StatusCapsule,CapsuleState,EventToast,MapWords}.kt`
- Test: `.../feature/monitor/{CapsuleStateTest,MapWordsTest,MonitorScreenTest}.kt`; `shield-android/app/src/androidTest/kotlin/com/fernandocorreia/shield/LiveMapTest.kt`
- Modify: `shield-android/{README.md,CLAUDE.md,docs/parity-checklist.md}`, `docs/BACKLOG.md`

**Interfaces:**
- Consumes: `MonitorState`, `MonitorAction`, `MonitorViewModel` (2a); `MapSurface`. Markers fade by `SessionState.isStale`, which looks only at the event's source; the capsule shows the age of the whole load by `MonitorState.dataIsStale`
- Produces: `@Composable fun MonitorRoute(map: MapSurface)`, which `:app` calls; `internal fun MonitorScreen(state: MonitorState, onAction: (MonitorAction) -> Unit, map: MapSurface, now: Instant)`; `internal fun capsuleState(state: MonitorState, now: Instant): CapsuleState`

- [ ] **Step 1: `CapsuleStateTest`,** one case per row, words as in `MapScreen.swift`:

| State | Words after "EVENWATCH" | Dot |
|---|---|---|
| first load | Loading events… | ring, ok |
| live | Updated 12 s ago | filled, ok; read aloud as "Live" |
| polling, fresh | Updated 40 s ago | ring, ok |
| no answer for three polls | Last update 4 min ago | ring, warning |
| offline with data | Offline · showing data from 14:20 UTC | ring, muted; Retry (`ReloadMap`) |
| offline without data | Offline | ring, muted; Retry (`ReloadMap`) |
| another failure with data | Updated 2 min ago | ring, danger |
| another failure without data | No data yet | ring, danger |

  Write the ages with `Freshness.relative` and the clock with `Freshness.clock`, whatever they give. A thin line runs along the bottom while loading.
- [ ] **Step 2: `MapWordsTest`,** from `MapAnnotations.swift`: "Severe earthquake, observed, M 6.1 - 38 km W of Coquimbo, Chile, updated 12 min ago", with ", stale" when it is; "Cluster, 40 events, highest severity severe".
- [ ] **Step 3: `MonitorScreenTest`** with the flat map: the toast is announced and goes after 6 s; tapping it opens its event; the capsule's age moves every 10 s without another load; screenshots of live, loading, offline and toast, at font scale 1 and 2.
- [ ] **Step 4: Implement.** `MonitorRoute` collects with `collectAsStateWithLifecycle` and calls `setVisible` with the lifecycle's start and stop.
- [ ] **Step 5: A real run, locally.** `LiveMapTest`, skipped without `localApi=true` like `LocalApiTest`: the app shows at least one marker node from the local API; with the network off, "Offline"; with it on again, data without a tap. Both Androids. Then compare with the iPhone simulator on the same local API: the same events at world zoom, at 6 and at 9; note the cluster and collision radii in `S1-map.md`, and change them if the iPhone groups differently.
- [ ] **Step 6: Documents and checks.** Tick the map rows of the checklist. `./gradlew check` and CI. **Commit** `android: live map`. Fable reviews the whole branch, then the PR leaves draft. The owner merges.
