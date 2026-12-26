# Evenwatch for Android: design

Status: approved by the owner, 2026-12-24. Phase plans are in `docs/superpowers/plans/`.

## Context

Evenwatch is live on the web, and iOS + macOS 1.0 are waiting for App Review. Android is Phase 4 in `docs/BACKLOG.md`, and the landing page already shows "Google Play: coming soon". The owner wants a native Kotlin app that mirrors the iPhone app 1:1, built the way North's Android app is (`apps/north/north-android-app`).

Outcome: Evenwatch on Google Play with the iPhone's features and behaviour, on the same API.

The approach was reviewed by Fable against both codebases. Its main corrections are marked **(F)**.

**Gate to keep in view:** `BACKLOG.md` S4.3 says 10 strangers before Phase 2+ polish, and Android is Phase 4. This plan goes ahead on the owner's request. The closed test (Phase 8) puts the app in front of at least 12 people.

## Decisions

Owner, 2026-12-24:

| Topic | Decision |
|---|---|
| Structure | North's stack, build setup and checks, but fewer modules: shared core plus three features |
| Place search | Added to our API; must be live before release. No Photon |
| Play account | None yet; the owner creates one |
| Tablets, unfolded foldables | iPad's sidebar layout in the first release |

My calls, open to correction:

- **Place data, instead of Photon:** GeoNames `cities500` (CC BY 4.0, about 185,000 places, 14 MB) in our own Postgres, with no new service. It finds cities and regions, not streets. If "skip Photon" meant no place search at all, drop B1 and search countries and events only, as the web does.
- **Place:** `shield-android/` in this repo, beside `shield-apple/`. It reads `backend/api/openapi.yaml` and `design/tokens.json` directly.
- **Application id:** `com.fernandocorreia.shield`, as on iOS. **Permanent once uploaded to Play.** Debug adds `.debug`.
- **Android versions:** minSdk 28, target/compile 37, as North. MapLibre itself allows 23.
- **Map:** MapLibre Native 13.8.1 in an `AndroidView`, in its **OpenGL** build (`android-sdk-opengl`). The default Vulkan build dies on a phone without a working Vulkan driver, and the app can't catch it (`shield-android/docs/spikes/S1-map.md`). The manifest will require OpenGL ES 3.0. `maplibre-compose` is 0.22, with an unstable API.
- **Basemap:** the web's OpenFreeMap style, so the map looks like the web's, not Apple's. The credit is always visible above the sheet.
- **Release:** public only at parity. Internal testing starts with the first live map.

### Deliberate differences from iPhone

| Area | iPhone | Android |
|---|---|---|
| Basemap | Apple's muted map | Our web map style on OpenFreeMap. The most visible difference |
| Type icons | Apple's SF Symbols, which may not be used on Android | Lucide, as on the web |
| Place results | Apple's, may include streets | Cities and regions from GeoNames |
| Sheet background | Blurred material | iOS's opaque "Reduce Transparency" look (a GL surface can't be blurred) **(F)** |
| Back | None | Closes the selection, then area, country, search, lowers the sheet, then exits |
| Background | Only flights stop | Stream and all polling stop |
| Ask | No reporting | "Report this answer" (Play's AI policy likely applies) |
| Large phone in landscape | Split view | Phone layout; the sidebar needs at least 840 dp width and 480 dp height |

Not ported: the widget (Debug only on iOS), Mac-only parts, and stale copy ("Shield" in error texts, "Zooms in" on clusters).

## Approaches considered

- **North's stack with fewer modules (chosen by the owner).** Shared logic in core modules, three features. Less mapping code, and the live data that every part of the map shares stays in one place.
- **Exactly North's structure:** domain, data and ui modules for every feature. Same shape in both apps, but the shared live state would have to move to core anyway.
- Cross-platform toolkits were not considered: the owner asked for native Kotlin.

## Architecture

```
shield-android/
  app/  build-logic/  baselineprofile/  maestro/
  core/model         pure Kotlin port of shield-core; no Android
  core/api           generated DTOs + Retrofit interfaces (build output, not committed)
  core/network       OkHttp, apiCall/Outcome, event stream reader, HTTP cache
  core/data          repositories, mappers, DataStore preferences, front-line file cache
  core/map           the only module that sees MapLibre
  core/designsystem  generated tokens, type, markers     core/ui  shared components
  core/telemetry  core/testing  core/screenshot
  feature/monitor    map, sheet, sidebar, list, detail, country, filters, search, layers, replay
  feature/ask        feature/about (settings, sources, onboarding)
```

Enforced by a module-graph check: `core:model` is pure JVM, only `core:map` sees MapLibre, no feature sees `core:api` or `core:network`, and no feature depends on another.

**Reuse from North** (copy, rename the package): `build-logic/` plugins except the domain/data/ui ones, `gradle/libs.versions.toml` versions, detekt rules `UseAppClock`, `NoHardcodedUiText` and `NoNotNullAssertion`, `core/network/ApiCall.kt`, `ApiJson` and `DateSerializers`, the spec-normalising Gradle task in `core/api/build.gradle.kts`, `ScreenshotHarness`, `ReduceMotion.kt`, the CI shape, and the Maestro runner.

**Do not copy (F):** accounts, bearer, `AccountScope`, `SignOutCleaner`, `DataChangeBus`, Room, multipart, tabs/tour/`EntryInstaller`, `contract.sha` and `syncContract`, the four-language gate, light-theme goldens, `SseClient`.

### Parts that need care

1. **State.** `LiveMapModel.swift` (1,542 lines) becomes these holders on one single-threaded dispatcher, combined into one immutable UI state **(F)**:
   - `MapSession`: viewport, load, patching, replay, conflicts, ash, heat. Not split further, because they share one generation counter.
   - `LiveConnection`: cursor, backoff, liveness.
   - `Selection`: one of five kinds, plus detail and open area.
   - `FlightsLayer`, `BasesLayer`, `HistoricLayer`, `FrontLineModel`, `AskModel`.
2. **Live stream.** Our 20 s heartbeat is an `id`-only line. I checked OkHttp's SSE reader: it reports nothing for such lines and does not advance the id, so the 45 s watchdog and the cursor would both fail. Port `ServerSentEvents.swift` and `LiveStream.swift` over a raw OkHttp body with a 45 s read timeout **(F)**.
3. **Clustering from zoom 6.** Our own, in pure Kotlin, recomputed when the camera settles or data changes **(F)**.
   - MapLibre's clustering can't follow the iOS rules: hazards and conflicts apart; ash, resolved and selected events never join.
   - One pass yields clusters, member lists, collision losers and the visible set. It runs off the main thread, and a newer run replaces an older one: 5,000 points took 37 to 74 ms on an emulator.
   - Drawn with symbol layers and cached bitmaps. The server still clusters below zoom 6.
   - The API counts zoom in 256 px tiles, so send `floor(mapLibreZoom) + 1`, as the web does.
4. **Sheet.** Custom `AnchoredDraggable` over the map: measured peek, medium, large. The map stays usable through medium, and the sheet's height sets the map's bottom inset.
5. **TalkBack.** The map view is hidden from accessibility. Invisible labelled nodes sit over the visible markers, at most 50, most severe first. The list stays the main path.
6. **Contract.** `type` is `anyOf [enum, string]`, which North's generator never met: normalise it to a string and map unknown values to `other`. Every generated enum gets `UNKNOWN`.
7. **Screenshots.** Roborazzi can't draw a GL surface, so the map sits behind a `MapSurface` interface with a fake; a small emulator suite covers the real map **(F)**.
8. **Background.** On `ON_STOP`, after a few seconds, stop the stream and polling. On `ON_START`, reconnect with `Last-Event-ID`; `ready` or `reset` triggers the reload. A running Ask turn is not cut during the grace period.
9. **Two layouts, one app (F).** Phase 2 already builds what the sidebar needs, so Phase 5 is not a rewrite:
   - The activity handles fold, unfold and rotation itself, and the map sits above the layout switch, so one map view survives.
   - Map padding is four edge insets, not a sheet height.
   - What a panel shows is one sealed value in the UI state, and each panel body works in a sheet or a column. Sheet stops and the Back order live only in the phone layout.

Behaviour comes from the Swift code; read each file before porting it. The basemap style is exported from the web's `basemapStyle.ts` to a JSON asset with a stale check, never copied by hand; spike (a) loads that export. Other map drawing comes from `shield-app-web/apps/web/src/features/map/` (`markerArt.ts`, `clusterArt.ts`, `areaLayer.ts`, `detectionLayer.ts`).

## Backend work (separate PRs; deploy before the Android build that needs them)

**B1. Place search: `GET /v1/places?q=&limit=`**
- Migration: `places` (name, country, region, point, population) and `place_names` (place, name without accents, one row per alternate name, so "Lisboa" finds Lisbon). Loader in `internal/geo/places`, on the existing `geo/dataset` pin and checksum.
- A prefix index does the main search; `pg_trgm` only catches typos **(F)**. The migration creates the extension; checked: the production database role can.
- GeoNames rewrites its files daily, so pin a copy we host (a GitHub release asset; the repo is public, so the loader can fetch it).
- Ranking: prefix match, then population. Regions come from the admin-1 list, framed by the extent of their places.
- Returns name, region, country and a box to frame, sized by population for cities **(F)**.
- Add to `openapi.yaml`, regenerate the Swift and TypeScript clients, write an ADR, and credit GeoNames in `docs/sources-licensing.md` and on the Sources screens.
- The web can then close its open geocoder item. iPhone keeps Apple's search.

**B2. Report an AI answer: `POST /v1/agent/reports`**
- Play's policy asks for reporting "without needing to exit the app" where an AI chatbot is a central feature. Ask probably counts, and complying is cheap. Whether iPhone and web get it too is the owner's call.
- Body: conversation id, turn number, reason, optional note, and the answer text as shown on the device. The stream has no answer id, and conversations are deleted after 24 hours, so the text must come from the client **(F)**. Stored text is therefore marked as sent by the client, not verified.
- One report per turn, no IP stored, rate-limited in memory, and deleted after a fixed period by the job that already purges conversations.
- The owner approves the retention period and the new `/privacy` line.

Both follow the normal promotion: image pin in `platform/infra`, where merging deploys.

## Phases

Each phase is one or more PRs from a worktree under `.worktrees/`, gets its own task-level plan in `docs/superpowers/plans/`, and ends with a Fable review.

| # | Phase | Done when |
|---|---|---|
| 0 | **Documents and spikes.** Design doc in `docs/superpowers/specs/`, an ADR, `shield-android/CLAUDE.md`, a parity checklist from the iPhone inventory. Three spikes: (a) map + three-stop sheet + own clustering + TalkBack nodes, on Android 9 and 17, Vulkan vs OpenGL; (b) generated client from our spec; (c) stream reader against a local API | Each spike has a written result; any failure changes this plan before Phase 1 |
| 1 | **Foundation.** Build logic, modules, checks, `ci-android.yml`, Kotlin output in `scripts/generate-tokens.mjs`, network, stream, port of the core `shield-core` types | `./gradlew check` green in CI; app opens on the styled map |
| 2 | **Live map.** `MapSession`, `LiveConnection`, `Selection`, markers, clusters, status capsule, sheet, event list, detail, areas and cyclone tracks | Live events patch in place. The first build on Play internal testing follows when the owner's account and keys exist; Phase 3 does not wait for it |
| 3 | **Find things.** Filters, chips, country view, search with places (needs B1) | Same events and countries as iPhone for the same view and filters; places come from B1 |
| 4 | **Layers and time.** Heat, flights, conflicts, ash, bases, historic, front line, replay | Each layer checked side by side with iPhone |
| 5 | **Sidebar layout** for 840 dp and wider: sidebar (Monitor, Countries, Sources, Settings) and the detail/Ask side panel | Folding, unfolding and rotating keep the selection and map position |
| 6 | **Ask** (needs B2): consent, streaming, citations, map actions, off/resting/unreachable, report | Tests on a stub server only, never a real key |
| 7 | **Settings, sources, onboarding, telemetry.** Sentry crashes and PostHog open counts, same opt-out as iOS; Beta and Release builds only | Opt-out stops both; Debug sends nothing |
| 8 | **Hardening and release.** Parity sweep, TalkBack, large fonts, reduced motion, process death, R8, baseline profile, store listing, data-safety form, closed test, production | Checklist has no open rows beyond the table above; live on Play |

B1 and B2 can run alongside Phases 0–2. The 14-day closed test can start once Phase 3 is stable, so it overlaps later phases.

## Owner steps

1. **Now:** create the Play developer account. A new personal account needs at least 12 testers opted in for 14 days in a row before production access. Google's page names personal accounts only; an organisation account reportedly avoids this but needs a D-U-N-S number.
2. **Phase 1:** approve libraries North doesn't have: MapLibre Native, Sentry Android, PostHog Android.
3. **Phase 2:** an upload key, a Play service account for CI, and their GitHub secrets.
4. **B2:** approve the privacy wording and how long reports are kept.
5. **Phase 7:** a Sentry project for Android, the PostHog key, and the updated `/privacy` wording (telemetry is Apple-only today).
6. **Phase 8:** 12+ testers, store text and screenshots, declarations for the conflict and front-line content, then the store link in `StoreBadges.tsx`.

## Critical files

- **Port from:** `shield-core/Sources/ShieldCore/` (`LiveMapModel`, `ServerSentEvents`, `Filters`, `ClusterArea`, `Replay`, `Historic`, `FrontLineModel`, `AskModel`), `shield-api/Sources/ShieldAPI/` (`Mapping`, `LiveStream`, `APIAskService`), `shield-apple/Shield/Map/` (`MapScreen`, `HazardMapView`, `MapAnnotations`, `MapSheet`, `Sidebar`), `shield-apple/Shield/Ask/`
- **Change:** `scripts/generate-tokens.mjs`, `backend/api/openapi.yaml`, `backend/internal/geo/`, `backend/internal/features/{places,agent}`, `docs/{DECISIONS,BACKLOG,sources-licensing}.md`, `VIEWS.md`, `README.md` (its `android/` row)
- **New:** `shield-android/`, `.github/workflows/ci-android.yml`, `fixtures/api/`

## Verification

- **Every PR:** `./gradlew check` (format, detekt, Lint, module graph, unit tests, screenshots), and `node scripts/generate-tokens.mjs --check`.
- **Logic:** port the `shield-core` tests with each file. API payloads inside the Swift tests are copied to JSON files in `fixtures/api/` for Kotlin; the Swift tests stay as they are (a Swift package can't bundle files from outside its folder). Marker shapes are compared with the web's output.
- **Stream:** a fake server covers heartbeats, 45 s of silence, reconnect with `Last-Event-ID`, `reset`, and bursts.
- **On device:** run the API locally (`make db-up migrate run worker`), use emulators on Android 9 and 17, and run Maestro flows for each phase's main path. Then a real Pixel and one other make before release.
- **Parity:** a checklist row closes only with a Maestro flow, a test, or a recorded side-by-side check against the iPhone app.
- **Backend:** `make test` with recorded fixtures; check `/v1/places` for "Lisbon", "Lisboa", accents, and a region name.
