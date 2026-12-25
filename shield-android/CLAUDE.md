# Evenwatch for Android

Kotlin + Jetpack Compose port of the iPhone app. Code folders and ids say `shield`; the product is **Evenwatch**.

**Status:** documents only. No app code yet; Phase 0 (spikes) comes first.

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
- Dark only and English only, as on iPhone. UI text still goes in string resources.
- Tests never use a real API key or a real feed.

## Traps

- **Heartbeat.** The stream's heartbeat is an `id`-only line. `okhttp-sse` reports nothing for it and does not advance the id. Use our own reader.
- **Zoom.** The API counts zoom in 256 px tiles and MapLibre in 512 px, so send `floor(zoom) + 1`.
- **Map insets.** Compare new insets with the last ones applied, never with `cameraPosition.padding`: that comes back rounded, and the map then corrects itself for ever.
- **MapLibre first.** `MapLibre.getInstance` runs before any MapLibre object is made. Use `android-sdk-opengl`; the default build needs Vulkan.
- **Device tests** run on every connected device. Set `ANDROID_SERIAL` to your own emulator. On Android 9 it needs `-gpu host -feature GLESDynamicVersion`.
- **Java methods.** `core:model` compiles against the full JDK, so a method that Android 9 lacks fails only on the phone.
- **Event type.** `type` is an open string (ADR 18). An unknown one becomes `other`, never an error.
- **Dates** from Go may carry nanoseconds or no fraction at all.
- **Application id** `com.fernandocorreia.shield` can never change once a build is on Play.
- **Stale iPhone copy.** Do not port error texts that say "Shield", or the cluster hint that says "Zooms in".
