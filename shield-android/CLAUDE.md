# Evenwatch for Android

Kotlin + Jetpack Compose port of the iPhone app. Code folders and ids say `shield`; the product is **Evenwatch**.

**Status:** Phase 1, part 2a and the first half of 2b are done; paused since 2026-12-30 (`../docs/HANDOFF.md`). The app opens on an empty map. `:core:map` can draw markers and clusters and answer taps. `MonitorModel` (`feature/monitor/.../state`) loads the events, follows the stream and holds the selection; no screen uses it yet. `spikes/` is Phase 0's throwaway code: Phase 2 takes the sheet and the markers from it, then deletes it.

## Commands

- `./gradlew check`: format, detekt, Lint, module graph, unused dependencies, unit tests, screenshots. CI runs it with `:app:assembleRelease`.
- `./gradlew spotlessApply` before each commit; `recordRoborazziDebug` after a change you can see.
- `node ../scripts/generate-tokens.mjs` after a change to `../design/tokens.json`. Never edit `Tokens.gen.kt`.
- Device tests and the local API: `README.md`.

## Modules

`:app`, `:core:model` (plain Kotlin), `:core:api` (generated from `openapi.yaml` in each build), `:core:network` (OkHttp, errors, the event stream), `:core:data` (repositories: the only way to our API for a feature), `:core:designsystem` (tokens, theme), `:core:map` (MapLibre behind `MapSurface`), `:core:screenshot` (tests only), `:feature:monitor`. What may depend on what: `build-logic/convention/src/main/kotlin/com/fernandocorreia/shield/buildlogic/ModuleGraph.kt`.

## Sources of truth

- Design: `../docs/superpowers/specs/2026-12-24-android-app-design.md`. Decision: ADR 45 in `../docs/DECISIONS.md`.
- Behaviour: the Swift code in `../shield-core`, `../shield-api` and `../shield-apple/Shield`. Read the file before porting it.
- Map drawing: `../shield-app-web/apps/web/src/features/map`, which already solves most of it for MapLibre.
- Look: `../DESIGN.md` and `../design/tokens.json`. Never put a colour in a view; add a token.
- Contract: `../backend/api/openapi.yaml`. No copy is kept here.
- What is left: `docs/parity-checklist.md`.
- Build setup, checks and code style: `apps/north/north-android-app` (`CLAUDE.md`, `docs/quality.md`), except what the design says not to copy.

## Rules

- `core:model` is plain Kotlin. Only `core:map` sees MapLibre. No feature sees `core:api` or `core:network`, and no feature depends on another.
- One immutable UI state. A failed refresh keeps what is on screen.
- Two severities, never merged. Every record shows its source and its age. A FIRMS detection is never called a wildfire.
- Dark only and English only, as on iPhone.
- Sentences that `shield-core` builds in Swift are built in `core:model`, in English, with their tests ported. Every other word on screen is a string resource.
- Tests never use a real API key or a real feed.

## Traps

- **Heartbeat.** The stream's heartbeat is an `id`-only line. `okhttp-sse` reports nothing for it and does not advance the id. Use our own reader.
- **Basemap.** `core/map/src/main/assets/basemap.json` is generated from the web's `basemapStyle.ts` (`tools/export-basemap.ts` there); CI web fails when it is stale. Never edit it.
- **Icons.** `Glyphs.gen.kt` is Lucide's path data, written by the web's `tools/export-glyphs.ts`; CI web fails when it is stale. To use another icon, add its name there. Apple's symbols may not be used on Android.
- **Zoom.** The API counts zoom in 256 px tiles and MapLibre in 512 px, so send `floor(zoom) + 1`.
- **Map insets.** Compare new insets with the last ones applied, never with `cameraPosition.padding`: that comes back rounded, and the map then corrects itself for ever.
- **MapLibre first.** `MapLibre.getInstance` runs before any MapLibre object is made. Use `android-sdk-opengl`; the default build needs Vulkan. Its native library can't load on the JVM, so tests that aren't device tests put a flat colour behind `MapSurface`.
- **Pale start.** MapLibre covers the map with beige until it has drawn. `foregroundLoadColor` sets our own colour.
- **Device tests** run on every connected device. Set `ANDROID_SERIAL` to your own emulator. On Android 9 it needs `-gpu host -feature GLESDynamicVersion`.
- **Java methods.** `core:model` compiles against the full JDK, which has methods that Android 9 lacks. Lint doesn't read that module; `checkApiLevel`, part of `check`, does.
- **Event type.** `type` is an open string (ADR 18). An unknown one becomes `other`, never an error.
- **Generated client.** The generator can't read some of `openapi.yaml`, so `core/api/build.gradle.kts` rewrites those places first and counts them. When a count is wrong, look at what changed in the contract before you change the number.
- **No Accept header for `application/geo+json`** on `/v1/events`: the server then answers another shape.
- **Dates** from Go may carry nanoseconds or no fraction at all.
- **Application id** `com.fernandocorreia.shield` can never change once a build is on Play.
- **Stale iPhone copy.** Do not port error texts that say "Shield", or the cluster hint that says "Zooms in".
