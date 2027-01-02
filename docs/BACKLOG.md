# Shield — MVP Backlog

## 8. MVP backlog

### M0 — Foundations
- [x] S0.1 Step 0 housekeeping (CLAUDE.md, memory)
- [x] S0.2 `git init` ✓, GitHub `FACorreiaa/terra-shield` ✓, README ✓, decisions doc ✓, `.gitignore` + `backend/.dockerignore` ✓, `docs/sources-licensing.md` ✓ (terms verified per source) pending
- [x] S0.3 Backend skeleton: Echo v5, config, slog, shutdown, `/health/live` `/health/ready` `/metrics` `/openapi.yaml`, `routes` subcommand, routes ⊆ spec test, `/v1/sources`
- [x] S0.4 Goose + River migrations, schema 00001, `migrate` subcommand
- [x] S0.5 sqlc setup + `testutil` template-DB harness
- [x] S0.6 `seed-countries` + auto-seed in `migrate` (Natural Earth 1:50m v5.1.2, SHA-256 pinned, ISO 3166 overrides; 237 countries, all valid)
- [x] S0.7 Dockerfile, Makefile, `ci-backend.yml` (PostGIS service, `sqlc diff`, `-race`, golangci-lint v2). `image.yml` moved to S3.9a.
- S0.8 Infra → **moved to S3.9a**. Development is local until then (see "Local-first" below).

### M1 — Ingestion
- [x] S1.1 `Source` interface + River periodic harness (unique per source) + `internal/fetch` (adapted from feeds: conditional GET, same-validator-on-200 = not modified, body cap, per-host gap, `Retry-After` → `river.JobSnooze`, capped at 1 h)
- [x] S1.2 USGS GeoJSON: `2.5_day` every 60 s (one feed instead of `all_hour` + reconcile: the day window carries every revision for 24 h, M2.5+ drops micro-quake noise). USGS ignores conditional GET, so `internal/fetch` compares `Last-Modified` itself. Quarry blasts dropped, `status=deleted` removed. A quake the window no longer lists is resolved at that poll (owner, 2026-11-19): active for its first day, then retained 90 days; an empty feed resolves nothing. Verified live 2026-11-16: 35 events, 21 within / 13 nearby / 1 none.
- [x] S1.3 GDACS: `xml/rss.xml` every 5 min with conditional GET (304 when unchanged). The JSON API is out: it caps pages at 100 and wildfires crowd out Orange/Red. TC/FL/DR/WF/VO as points; `iscurrent=false` → resolved; GDACS's country list kept in `attrs.countries`. **EQ skipped** (USGS owns earthquakes, ADR 5). Verified live 2026-11-16: 243 events.
- [x] S1.3b GDACS footprints for active Orange/Red events (`polygons/getgeometry`: TC 60 km/h whole-track buffer, FL `Poly_Affected`, DR/WF `Poly_area`), cached per episode; a failed fetch keeps the point. Verified live: the Orange South-America drought now covers 11 countries instead of 1.
- [x] S1.4 NASA EONET v3: `status=all&days=30` every 10 min (closings arrive; the open list alone has 7k never-closed records). Same-origin duplicates dropped per ADR 5 (GDACS-sourced events, earthquakes, JTWC storms); sea ice, water color, man-made skipped. Wildfire severity from burned area (provisional bands, `docs/severity.md`). Verified live: 30 IRWIN wildfires.
- [x] S1.5 Meteoalarm CAP warnings (EU), 37 member feeds every 10 min (ADR 21). Areas come from MeteoAlarm's own geocodes file and alias list (CC BY 4.0, no token; pinned commit + SHA-256), simplified to 0.001° on load and reloaded by `migrate` when the pin or processing changes (`seed-warning-areas` by hand). A warning's shape is its inline CAP polygons, else its EMMA_IDs, else NUTS/FIPS aliases, dissolved in PostGIS and cached by area set; a warning with an area we cannot draw is skipped, never drawn smaller, and counted in `shield_source_skipped_total{reason}`. Country: issuer plus neighbors holding ≥5% (ADR 4 amendment, owner 2026-11-19). One transaction per country; 8 min poll bound (`ingest.SlowSource`). Live 2026-11-19: 4,225 records, 2,422 green (level 1, dropped by design), 1,838 stored; first load 1 min 28 s, warm poll 1 min 21 s, publish latency ≤ 2.5 s. Bursts (Germany's first load was 283 changes, over a stream client's 256-change queue) are replayed in place from the change log, no reconnect (S2.6). Each country's feed is treated as a full snapshot: an active warning it no longer lists is resolved (kept in history, owner 2026-11-19), as a safety net under References, and a replaced warning it still lists is not stored again. An empty feed removes nothing, since an outage can look like one. Warnings past `attrs.expiresAt` are resolved every poll (S1.11's shared sweep), so a failing feed no longer keeps them. Later: MQTT push (`warnings-<CC>` topics) replaces polling (ADR 16); the MeteoGate API route is dropped (its token never authenticated).
- [x] S1.6 NASA FIRMS VIIRS NRT: public global 24 h CSVs (NOAA-20, NOAA-21, Suomi NPP; no MAP_KEY) every 15 min; HEAD + ETag skips unchanged 6–7 MB files; `COPY` → staging → insert new rows only, country assigned on insert; hourly purge > 48 h (ingest `Housekeeper`). Verified live: 155k detections first load in ~84 s, 99% with a country.
- [x] S1.7 Normalizer: `ST_Intersects` country assignment + 250 km `nearby` offshore fallback (migration 00002), change-only upsert (unchanged re-poll = 0 writes), revisions (S2.3), and change notification: every real change takes the next `event_change_seq` cursor + `change_op`, deletions leave tombstones, writers hold an advisory xact lock so cursor order = commit order, `pg_notify(shield_events)` fires at commit (migration 00005, ADR 20).
- [x] S1.8 `internal/severity` + `docs/severity.md`: USGS, GDACS, EONET wildfires, Meteoalarm (FIRMS has none: detections)
- [x] S1.9 Source health in DB + `/v1/sources` (S2.1), metrics: `shield_source_last_success_timestamp_seconds`, `shield_source_poll_interval_seconds` (both seeded at worker start, so a source failing since boot still goes stale), `shield_source_lag_seconds` (feed `Last-Modified` for USGS and GDACS, FIRMS newest file; none for EONET or Meteoalarm, which have no feed timestamp) and `shield_event_publish_seconds` (write → fan-out, in the hub). Alert rules (stale at 3× interval, NoData alerting for a dead worker, silent source > 6 h, publish p95 > 10 s) are written in `docs/alerts.md`, to be added to infra `platform_rules.py` at S3.9a. ADR 16 amended: lag alerts against an absolute bound, not 3× our interval.
- [x] S1.10 Fixtures + stubs for every adapter: USGS, GDACS (+ geometry), EONET, FIRMS, Meteoalarm
- [x] S1.12 Retention (ADR 26, owner 2026-11-19): resolved events deleted 90 days after they end (hourly task, batches of 200, tombstones for the stream), tombstones after 7 days behind a stream floor (migration 00008), re-listed old events not re-inserted. `shield_retention_deleted_total{kind}`. USGS quakes resolve when they leave the day window (S1.2), so they purge too.
- [x] S1.11 Tsunami warnings (ADR 25, owner 2026-11-19): NOAA PTWC + NTWC, `previous.js` every 60 s, each message's CAP (+ bulletin text for PTWC threat forecasts). US Warning/Advisory/Watch drawn from NWS zones (`z_16ap26`, 4,080 zones, pinned; `seed-nws-zones`); PTWC threat forecasts as guidance at the epicenter with listed countries (`CountryRule.Listed`). One event per product and alert level (NTWC messages mix segments); each message is a snapshot that ends the levels it drops; unknown wording fails closed. Fixtures: Kamchatka 2025 (Hawaii Watch → Warning → Advisory → Cancellation, Guam Advisory → Cancellation, PTWC threat forecasts, NTWC West Coast/Alaska segments → Cancellation), Panama 2026 (final message), Vanuatu 2026 (information statement). NTWC incident ids are base36 of the origin time (epoch seconds), which is how the 2025 archive was found. Replayed into the local DB against real zones: valid MultiPolygons, US/GU/CA tagged. Shared expiry sweep (`ResolveExpired`) now also runs for MeteoAlarm.

### M2 — API
- [x] S2.1 `openapi.yaml` v1 (1.0.0-draft): events list (filters, bbox, zoom clusters, GeoJSON negotiation, ETag/304), event detail (geometry, sourceInfo, revisions), countries + summary (type×severity counts, coverage, recent changes), fires (grid cells < zoom 6, points ≥ 6), SSE stream (`event.created|updated|resolved`, `Last-Event-ID`, `reset`). `severityProvisional` top-level. `docs/attrs.md` documents attrs per source. Guards: routes ⊆ spec, every `$ref` resolves, Event fields pinned to shield-core; Redocly lint valid.
- [x] S2.2 `/v1/events`: filters (type, severity, kind, status, source, country incl. nearby, since/until, limit ≤ 2000), bbox incl. antimeridian (planar, `events_geom_box_idx` migration 00003), pixel-grid clustering below zoom 6, GeoJSON via `Accept: application/geo+json` with half-pixel simplification, ETag/304 (generatedAt excluded), `max-age=15`, `Vary: Accept`, 400 naming the bad parameter. Verified live on 267 events: world view z2 = 12 events + 23 clusters, 4.4 KB gzipped, 13 ms.
- [x] S2.3 `/v1/events/{id}`: event + exact geometry + `sourceInfo` (same shape as `/v1/sources`) + newest 50 revisions; ETag/304, 400 bad UUID, 404 unknown. Verified live: Orange drought footprint (MultiPolygon, 11 countries) 27.5 KB gzipped, 21 ms.
- [x] S2.4 `/v1/countries` (237 countries: activeEvents incl. offshore nearby, maxSeverity, bbox) + `/v1/countries/{iso2}/summary` (type×severity counts, coverage, ≤100 active events, 24 h changes; one read-only snapshot). Coverage (ADR 7): `SourceInfo.Coverage`/`OfficialWarnings` → `source_coverage` + `sources.official_warnings` (migration 00004, with the `country_stats` view); officialWarnings is false everywhere until Meteoalarm is live. Verified live: list 9.2 KB gzipped; view 33 ms plan + 45 ms exec (bbox over full borders); if S2.7 flags it, store bbox columns at seed time.
- [x] S2.5 `/v1/fires` (grid below zoom 6 or without zoom: cells of 360/2^(zoom+5)° with count/maxFrp/latestAt; points from zoom 6, bbox required, ≤25k newest first + `truncated`; `since` default 24 h, clamped to 48 h; max-age 60) and `/v1/sources` (done in S2.1). Shared bbox/zoom/time parsing in `features/params`. Verified live on 103k detections: world grid 2.4 KB gzipped, zoom 3 29 KB, zoom 5 world 99 KB; Iberia points 46 in 16 ms; grid query 50 ms (acq_at index).
- [x] S2.6 `/v1/stream` SSE (ADR 20): `internal/realtime` hub per pod (one LISTEN connection, one cursor read per wake + 30 s safety poll, bounded per-client queues, a client whose queue overflows replays the gap from the change log in place and is closed only beyond 1,000 changes (`shield_stream_lagged_total`)), filters as `/v1/events` (bbox on the event box), `Last-Event-ID` / `?lastEventId=` catch-up of up to 1,000 coalesced changes else `reset`, `ready` cursor, `event.removed`, id-only heartbeat every 20 s, 2,000 clients/pod (503 + Retry-After), gzip skipped, closed on shutdown. Verified live: worker poll → 7 messages on an open stream; resume replayed 3; shutdown with open streams 0.16 s.
- [x] S2.7 Rate limit (20 req/s per IP, burst 40, JSON 429 + `Retry-After`; client IP trusted via Traefik `externalTrafficPolicy: Local`), 10 s request timeout except the stream (503), 8 streams per IP, CORS for `ALLOWED_ORIGINS` (ETag/Retry-After exposed, If-None-Match/Last-Event-ID allowed, no credentials), q-value Accept negotiation (JSON wins ties: generated clients list both types), gzip (already on, stream exempt). Budget `make budget` (p95 ≤ 200 ms, ≤ 300 KB gzipped, 16 map-facing requests): passes with worst p95 30 ms (country summary) and largest 38.6 KB (world GeoJSON), measured at load average ~495, so pessimistic.
- [x] S2.8 "Near me": `/v1/events?near=lon,lat&radiusKm=` (1–1000 km, default 100), `ST_DWithin` on geography (ellipsoid metres, GiST on `geom`, no antimeridian edge), nearest first, each event with `distanceKm` (0 inside an area). Not with `zoom` < 6 (clusters carry no distance; 400). The stream has no `near`: clients derive a bbox from point and radius. Clients round the point to 2 decimals (~1 km), since query strings reach proxy logs.
- [x] S2.9 Menus (ADR 27 amended, owner 2026-11-19): `category` on every event and a `category=` filter (quakes, weather, floods, fires, volcanoes, conflicts, other; one grouping in `domain.Category`, documented on the `Category` schema). New type `conflict` (migration 00009), opt-in on every surface: with neither `type` nor `category`, lists, clusters, the stream and country counts/summaries/changes are hazards only. `type` and `category` together match the types in both; none in common is a 400.

### M3 — Apple app

**iOS and macOS from the first commit** (owner, 2026-11-16): one multiplatform target, and every M3 item is done only when it builds and runs on both. S3.8 is the macOS-specific layout polish, not the start of macOS support.

- [~] S3.1 Xcode project (Aaru pattern) ✓, `shield-core` (domain types, sample provider, 16 tests) ✓, tokens pipeline (`scripts/generate-tokens.mjs`, `ci-apple.yml`) ✓, core components on sample data ✓ — `shield-api` + `generate-api-client.sh` after S2.1
- [x] S3.2 Map: MKMapView clustering, severity colour + SF Symbol per type, FIRMS layer toggle
- [x] S3.3 Filter sheet (type, severity, kind, time window), persisted locally; "include resolved" toggle sends `status=active,resolved` (#22 via #21). Clusters split by status (`statuses`, `activeSeverities`), and the window matches a resolved event by its end (backend, 2026-11-19), and every active event matches any window (ADR 36, 2026-12-02).
- [x] S3.4 Country picker → summary (counts, coverage notice, list) (#21)
- [x] S3.5 Event detail: source badge, source vs derived severity, freshness, timeline, "Open official source". One `EventDetailView` (iPhone sheet from medium, scrolls at large; Mac/iPad `.inspector`, 320–380 pt), header with every country (each opens its overview) over the type's §12 art, the source value verbatim beside the badge, "Rated by wind speed · 241 km/h" / "Rated by burned area · 48,484 ha" / "Prescribed burn" (no "Provisional" on a prescribed burn), kind + status + times ("Starts" ahead of onset, date once over a day), key figures from `attrs` only, a still map snippet of the area (10.3 item 5) and Show on map, source block with the source's last poll ("Checked") and the accent "Open official source" (⌘L), revision timeline, disclaimer + Share, stale / resolved / gone states, tsunami attrs (#26). On iPad, Show on map frames the area clear of the inspector. Owner verdicts 2026-11-19: inspector kept; the S3.5 deviations in VIEWS.md accepted. Checked: Mac by pressing the controls (Show on map, ⌘L, Esc); iOS through `SHIELD_DETAIL_ACTION=map|country`, which calls the same closures (Xcode 27.2 ships no Simulator.app to tap in).
- [x] S3.6 Live updates via SSE (`URLSession.bytes`): changes applied in place, reconnect with `Last-Event-ID` on foreground, polling only as fallback; "updated N min ago" on every event. Data path ✓ (stream client, reconnect, burst fold: >50 changes/s become one reload, #13). `event.created` once live (not the reconnect backlog) fades the marker in (`arrive`: 0.4 s, from 0.6; a fade under Reduce Motion), and a severe+ arrival in view and in the filters gets `NewEventToast` ("New · Severe earthquake · M6.1 · Chile"; tap opens it, 6 s, VoiceOver announces it). DEBUG: `SHIELD_FAKE_ARRIVAL=1`
- [x] S3.7 Sources & attribution screen + safety disclaimer. Done: `SourcesView` (iPhone: the sheet header's Sources button; iPad/Mac: the sidebar's bottom row) with the disclaimer on top and a `SourceRow` per active source (name, status line + health dot, "Checked every N" or "Monthly release · checked every 6 h", licence, attribution, Terms/Website links), refreshed on open and on pull, keeping the last list when a refresh fails; `DisclaimerBanner` is the one copy of the disclaimer (detail footer too). Health: an error counts only when newer than the last success (`warning`), the server's stale verdict is `danger`. Rows show `coverage`, `cadence` and the terms link from `/v1/sources` (#38); USGS and MeteoAlarm have no verified terms page, so they link their home page. Part 2: onboarding (3 cards, first run, skippable; `SHIELD_ONBOARDING=1|2|3` forces a card, any other `SHIELD_*` launch skips it) and the Sentinel `EmptyState` (empty list, country with no active events). Brand art in the catalog: lockup and Sentinel scaled to 768 px as-is, Orbital Earth as SVG (Radar Grid comes with the loading skeleton)
- [x] S3.8 macOS layout: `NavigationSplitView` sidebar + map, keyboard shortcuts. Done 2026-11-25: sidebar sections (Monitor, Countries with active counts, Sources with the overall health dot; Saved and Alerts wait for Phase 3), Go menu ⌘1/⌘2/⌘5, iPad shares it. Window bug: it opened 1121 pt tall (over a 1084 pt screen) because AppKit sized the window's minimum from the sidebar at almost no width; the column now takes the height it is given, so it opens at 1200 × 800. The 4647 pt width no longer reproduces from a clean state. Toolbar done 2026-12-16: layers menu, Share, ⌥⌘I inspector toggle; no time-window menu (owner). Open from the phase review (Fable, 2026-12-16): a layer whose source loaded once but has gone stale (FIRMS down, rows expired) read "none in this view"; done 2026-12-17: an empty layer whose source is stale (the server's `stale`, else three poll intervals without a success) now reads "no current data" ("Satellite heat detections · No current data"), after "no data yet" and before "none in this view", for heat, conflicts, ash, bases and historic, in words agreed with the web session (VIEWS.md); "no data yet" can show beside real rows if a multi-part Wikidata import stored rows without recording a success (checked 2026-12-16: it cannot; both Wikidata layers are replaced whole in one transaction after every part has answered, and a part that fails stores nothing). (The equal-minute `recordedSince` case is now tested.) Heat detections moved from ⌥⌘H (the system's Hide Others) to ⌥⌘E (2026-11-26).
- [x] Local time by default, UTC in a minimal Settings (owner, 2026-12-16; web first). Apple: a gear beside Sources in the sheet's header (iPhone), a sidebar row (iPad), ⌘, (Mac). See VIEWS build order 8.
- [x] S3.9a **Go-live of the API**, live since 2026-12-13 at `https://shield-api.facorreia.com`; the four `shield` alerts were provisioned 2026-12-16. Left: the `INFRA_TOKEN` secret is unset, so `image.yml` pushes the image but its promote job fails, and each promote PR is opened by hand. As planned: pick the hostname, Cloudflare DNS A record, `image.yml` (ghcr push + promote PR into LuminaVaultInfra, `INFRA_TOKEN`), and in `platform/infra`: node dir `/data/pg-shield`, data app (PostGIS + backup CronJob), DB role, sealed secrets (`horus`), api/worker values, network policy, ingress + TLS Also add the `shield` alert group from `docs/alerts.md` to infra `observability/alerts/platform_rules.py`.
- [~] S3.9 Fastlane (§7) + workflows; internal TestFlight (iOS + macOS) against the live API. Signing: Khepri's match repo and secrets (ADR 24); `ASC_*` and `REVIEW_*` are team-level and also reused from Khepri
    - 2026-12-16: App IDs `com.fernandocorreia.shield` and `.shield.beta` (universal) and the App Store Connect records "Aegis Terra" (6848247139, SKU `shield`) and "Aegis Terra Beta" (6848247302, SKU `shield-beta`), iOS + macOS, en-GB. `shield-apple/fastlane` (Aaru's lanes: `beta`, `release`, `hotfix`, `seed_signing`; no Sentry until S3.10, no demo account), `release-apple.yml` (beta after a green "CI apple" on main) and `seed-signing.yml`. The widget extension stays Debug-only and unsigned in archives.
    - 2026-12-19: all repo secrets set (`seed_signing` ran 2026-12-16, 4 profiles). First beta: Aegis Terra Beta 0.1.0 (2), iOS and macOS, uploaded by `release-apple.yml` from main and installed by the owner through TestFlight. Internal group "Internal" (access to all builds), so every green main push reaches it.
    - Left: the `app-store` environment does not exist on GitHub yet (checked 2026-12-23); create it with a required reviewer. The `release` lane is untested until the first App Store submission (S4).
- [ ] S3.10 Sentry + PostHog: **new Shield projects** in the existing organisations, with their own DSN and key (ADR 24), never Khepri's
    - 2026-12-19: owner chose both, knowing the privacy page's "no tracking" must change. PostHog: a new organisation "Aegis Terra" (owner's choice; the free plan allows one project per organisation), project "Aegis Terra", EU region, IP addresses dropped. Sentry: project `aegis-terra-apple` in `fernando-lda`. Keys reach only Beta and Release builds, from the repo secrets `POSTHOG_PROJECT_TOKEN` and `SENTRY_DSN` through fastlane (`shield-telemetry`); Debug, tests and pull requests send nothing.
    - Apple only for now: crash reports, and PostHog's app lifecycle events (installed, opened, backgrounded) to count the installs that use the app. No screen views, taps, searches, Ask text or places.
    - Owner approved the privacy wording (2026-12-19) and a Settings switch, on by default: "Send crash reports and app-open counts" stops both at once and links to /privacy.
    - 2026-12-19 done: #174 (both, with the Settings switch) and web #175 (/privacy) merged. Sentry project `aegis-terra-apple` made with the Sentry CLI (owner's handoff); a test error from a local Beta build arrived and was resolved. Secrets `SENTRY_DSN` and `SENTRY_AUTH_TOKEN` (org token "Aegis Terra CI", `org:ci`): the release lanes upload each build's dSYMs. Sentry's session counts are off, as the page promises crash reports only.
    - Left: the App Store privacy label, drafted 2026-12-23 in `docs/app-store.md` (S4.1). It adds Ask's questions, app hangs and the device details sent with both to crash data, product interaction and device ID; none linked to the person, none used to track.

### M4 — Ship to strangers
- [ ] S4.1 Store metadata, privacy label (no account; crash data and usage counts not linked to the person, S3.10), screenshots
    - 2026-12-23: text drafted in `shield-apple/fastlane/metadata`, label and age rating answers in `docs/app-store.md`, for the owner to review.
    - Left, listed there: the support page live in production, name and art clearance, screenshots. Done 2026-12-23: Ask's permission step before a question goes to Anthropic (guideline 5.1.2(i)), the privacy manifest, a support link in Settings.
    - 2026-12-23: the owner renamed the product **Evenwatch**, with a new icon and logo (DESIGN §11). The web address and the owl mascot followed the same day.
- [ ] S4.2 External TestFlight → App Store (universal purchase)
- [ ] S4.3 Strangers-count tracked in demand-hour. **Gate: 10 strangers before Phase 2+ polish.**

### Later phases
- **Phase 2 — Web, now first to launch (ADR 22, owner 2026-11-19):** React + TypeScript (Vite+) + MapLibre GL JS 6 in `shield-app-web/`, on the same API (ADR 19). It launches before the App Store and gates S3.9a. Hosted on **Cloudflare** (Worker via `wrangler`, Aaru's `web-deploy.yml` pattern; secrets `CLOUDFLARE_API_TOKEN`, `CLOUDFLARE_ACCOUNT_ID`). API hostname chosen by the owner when the web app is done.
- **Phase 3 — Personal monitoring:** follow countries/regions, saved filters, APNs push (reuse `norviq-backend-v2/internal/platform/push/`), "what changed in 24h", optional sign-in with **Apple + Google + Email** (norviq `internal/auth` pattern; map, countries and detail keep working signed out per App Store 5.1.1(v); Apple ships with Google per 4.8; `DELETE /v1/me` for account deletion). Owner confirmed 2026-11-16: no accounts in the MVP.
- **Phase 4 — Android (started 2026-12-24, ADR 45; paused by the owner 2026-12-30, see `docs/HANDOFF.md`):** Kotlin + Compose + MapLibre Native in `shield-android/`, mirroring the iPhone app. Design: `docs/superpowers/specs/2026-12-24-android-app-design.md`. What is left: `shield-android/docs/parity-checklist.md`.
  - [x] A0 Documents and spikes (`docs/superpowers/plans/2026-12-24-android-phase-0.md`; results in `shield-android/docs/spikes/`)
  - [ ] A1 Foundation
    - [x] App, checks and map (`docs/superpowers/plans/2026-12-25-android-phase-1a-app.md`)
    - [x] Data and live stream (`docs/superpowers/plans/2026-12-25-android-phase-1b-data.md`)
    - [ ] Left from the 1a review: module graph also checks `api` edges and keeps `:core:screenshot` out of `:app`; `verifyReleaseManifest` before every release build, not only in `check`; CI builds `minified`; detekt reports a misspelt rule of our own
    - [x] Left from the 1b review, done in 2a: a refused cursor (400) must not be retried for ever; an answer on the stream that isn't an event stream is a failure; a limit on the length of a line; the stream gets its own OkHttp dispatcher; log what can't be read, as iPhone does; open only http and https links; an unknown country relation should not read as "in"
    - [ ] Before the first build on Play: take `ACCESS_FINE_LOCATION` and `ACCESS_COARSE_LOCATION`, which MapLibre adds, out of the manifest, and let `verifyReleaseManifest` check it
    - [x] iPhone and Android: `since` is sent only with resolved events, so the 60 s poll can get a 304
  - [ ] A2 Live map, first build on Play internal testing. Plans: `superpowers/plans/2026-12-26-android-phase-2{a,b,c}-*.md`. With the first screen that loads events, check on `minified` that R8 keeps the API's classes
    - [x] 2a: the live state, without a screen
    - [ ] 2b: the map. Tasks 1 to 3 of 6 are merged (#216): icons, marker and cluster drawing, and markers, clusters, taps and camera in `:core:map`. Left: areas and tracks, motion and TalkBack, and the screen that shows live events
    - [ ] 2c: the sheet, with the list and the detail
    - [ ] Left from the 2a review, all small: nothing is asked before the map says what it shows (today `ready` can ask for the whole world first), and coming back after a failed first load reloads at once; one published value when a cluster replaces an open event; connect again at once after a refused cursor; a link with an unencoded space is dropped
    - [ ] iPhone: without a stream, an open event that is withdrawn is never marked (Android asks for it once it leaves the list)
  - [ ] A3 Filters, countries, search (needs B1)
  - [ ] A4 Layers and replay
  - [ ] A5 Sidebar layout
  - [ ] A6 Ask (needs B2)
  - [ ] A7 Settings, sources, onboarding, telemetry
  - [ ] A8 Hardening and release (new personal Play accounts: 12 testers for 14 days first)
  - [ ] B1 `GET /v1/places` from GeoNames
  - [ ] B2 `POST /v1/agent/reports`; the owner approves the privacy wording and retention
- **AI agent (ADR 23, owner 2026-11-19), after the MVP backlog is done:** an Anthropic adapter in the backend on the official Go SDK, then the API surface, web and Apple UI for an AI agent as a first-class part of the app. Read `platform/infra/docs/llm-haiku-trial.md` first.
- **Backend queue (owner, 2026-11-26), in order.** Everything here needs no account, key or infrastructure until it says so. Each item: licence checked first, ADR, tests on recorded fixtures, Fable review before merge.
  1. [ ] **Official cyclone forecasts:** [x] NHC (Atlantic and East Pacific, with CPHC for the Central Pacific) forecast tracks and cones (ADR 32; Apple draws the track from `attrs.forecast` over the cone and lists it in the detail, JMA typhoons too since 2026-12-03; the web still to do). [x] JMA (RSMC Tokyo) for the western North Pacific (ADR 37, 2026-12-02): cone from JMA's 70% forecast circles, track in NHC's shape, severity on 1-minute-converted winds (owner); built on JMA's official samples, confirm on the first live typhoon. Clients: nothing new to read (same `tropical_cyclone` forecast shape as NHC, track in `attrs.forecast`), but winds are 10-minute means (`windAveraging`), `radiusKm` is the 70% circle per point, `estimate` points have no circle, and a final report can be a Point. JTWC parked (403 to automated clients; "intended for U.S. government agencies"). [ ] Indian Ocean and Southern Hemisphere from their regional centres: licences checked 2026-12-02, none usable without permission (BoM: paid Registered User Services; Météo-France La Réunion and RSMC Nadi: written permission; IMD: permission and a stable feed; MetService Wellington: written confirmation, +24 h only). Details in `sources-licensing.md`. Owner to ask, La Réunion and Nadi first; GDACS covers these basins meanwhile. Kind `forecast`, type `tropical_cyclone`, beside GDACS's impact events. Also Phase 5's "storm tracks".
  2. [x] **"What changed in 24h"** (ADR 33, `GET /v1/changes`; clients still to show it): one endpoint over `event_revisions` (new, escalated, ended, by country and type). Part of Phase 3, but needs no sign-in.
  3. [x] **EMSC earthquakes** for Europe and the Mediterranean (ADR 34): M2+, where USGS lists only from about M4; USGS keeps the quakes it lists.
  4. [ ] **Volcano advisories:** Smithsonian GVP weekly reports and the aviation ash centres (VAACs). Licence check first.
     - [x] Open eruptions on the map (2026-11-26): EONET's 30-day window had dropped every continuing eruption (all 32 open, Fuego's since 2002); they now come from EONET's open list and resolve when they leave it. GVP read directly is not used: its terms forbid commercial use without permission (owner's to request; `sources-licensing.md`).
     - [x] USGS volcano alert levels (2026-11-26, ADR 35): every US volcano above normal as an official warning, rated by its ground alert level, ended only when USGS names it back at normal; unknown levels end nothing. Source `usgs-volcano`; public domain.
     - [x] Volcanic ash: **on since 2026-12-12, by the owner's call** (off 2026-12-03 to 12-12 pending NOAA's written terms, which are still unconfirmed; `sources-licensing.md`). 2026-12-02, ADR 38: Washington VAAC advisories as type `volcanic_ash`, category `ash`, an opt-in layer like conflicts (owner); one event per volcano by GVP number; fixed provisional severity. Drawn by the web (W11, #125) and the Apple app (2026-12-13). Other VAACs (Anchorage, Montreal, Buenos Aires, ...) or the worldwide ash SIGMETs later.
  5. [ ] **Phase 5 extras:** (owner, 2026-12-02: replay with current shapes; merging = related links, no merge; vector tiles: gate not met, world z2 is 7.1 KB, ADR 36)
     - [x] **Replay (ADR 39, 2026-12-02):** `GET /v1/replay?at=` with the filters of `/v1/events` (same opt-in rule: conflict and volcanic_ash only when named), its list shape plus `asOf` and `geometryCurrent: true`, keeping `truncated`. Status, severity, sourceSeverity, title and endedAt rebuilt from `event_revisions`; shapes are today's. `at` rounded down to the minute, 90 days back (`replay_too_old`), a minute of skew (`replay_future`). `events.ParseReplayQuery(url.Values, now)` is exported for the agent. Never feeds alerts or the stream. Web: VIEWS W10, part 3. Apple app 2026-12-13: the same bar and words, under the status on an iPhone and along the map's bottom on the Mac and iPad.
     - [x] **Related links, volcanoes (ADR 41, 2026-12-03):** `related` on the event detail, by GVP number (EONET, USGS volcano, VAAC ash); linked, never merged; counts unchanged. Shown on the web (W10) and in the Apple app.
     - [ ] **Related links, storms** (GDACS, NHC, JMA): by name and season with a distance guard, unnamed storms never. Waits for a storm two sources report, recorded as fixtures, to prove the names line up (GDACS `XAVIER-26`, NHC and JMA names); none of today's fixtures overlap.
  6. [ ] **Small items:** clip GeoJSON shapes to the view at zoom 10+ (dense coast is 337–378 KB): waits for a client that reads the GeoJSON list, since web and Apple read the JSON list and each event's detail (ADR 31 note, rechecked 2026-12-12); NWS known limits (latest segment per zone decides; a shrink guard), if seen live (ADR 31).
  7. [ ] **Ask, the AI agent** (ADR 23, ADR 40; contract in `docs/agent.md`; planned 2026-12-02). The last feature before release and infra.
     - [x] Plan and contract: ADR 40, `docs/agent.md`.
     - [x] Backend core: the provider port with a scripted fake provider; the tool registry (data and client-action tools); the loop and SSE stream; `GET /v1/agent`, `POST /v1/agent/messages` and `DELETE /v1/agent/conversations/{id}` in `openapi.yaml`; the conversation and usage tables (next free migration); per-IP and daily-spend limits; the 24-hour purge.
     - [x] Anthropic adapter (`messages`, `anthropic-sdk-go`, Haiku 5.5, house trial rules). Live check passed (2026-12-03, 2026-12-09).
     - [x] Clients, done: Apple #121, #135 (2026-12-12), web #127, #130, #133, #138 (2026-12-12 and 13; its key is `6`, since `5` is Sources). As planned, Apple first: the Ask panel, the stream reader, the client actions, citations as taps, the provider picker, Stop, the disclaimer. Apple placement is the owner's call (no Apple UI session answered). Web: an "Ask" sidebar section (key `5`) and a mobile sheet.
     - [x] Gemini (`generatecontent`, paid tier only) and OpenAI (`chatcompletions`) adapters, plus failover (#119, #126, #129). The owner chose no live check for either (2026-12-12): each goes on, untested, when its key is set.
     - [x] MCP server (phase 2): read-only `POST /v1/mcp` for Claude, ChatGPT, Gemini CLI, Hermes Agent and OpenClaw (#118, #120).
- **More sources (owner, 2026-11-19).** Tsunami warnings done (S1.11). After the MVP, each with its licence checked first:
  - [x] **US official warnings (backend done, ADR 31, 2026-11-26):** National Weather Service alerts (`api.weather.gov`, public domain, no key), source `nws`, every minute. One event per VTEC hazard event across its alerts, drawn from forecast zones, fire-weather zones, counties or the storm polygon; ends only when NWS stops listing it in force. First live poll: 160 events. Official-warning coverage now Europe and the US with its territories (ADR 7). Left out, changeable: marine-only alerts, alerts with no VTEC (Special Weather Statements, Air Quality, Avalanche), tsunami products (the tsunami source owns them). Map shapes now drop sub-pixel parts (ADR 9 note). Clients: nothing new to build; the US gains warnings and the country view's coverage notice changes.
    - **Apple check (2026-11-26, iPhone simulator):** the largest live shape that day, a Flood Watch round Chesapeake Bay, is 18,479 points in 1,082 polygons, 429 KB (133 KB gzipped). Decoding takes about 175 ms on an M-series Mac, release or debug, off the main thread (`APIEventProvider` is a plain struct); a phone will be slower and is unmeasured. It draws, the marker first and the area once the detail loads. Not changed, for the owner: the coast's ~1,000 small island and marsh polygons each get the 2 px warning stroke, so at state zoom the shoreline reads as a thick band.
  - **EMSC:** European-Mediterranean earthquakes below USGS's M2.5 cut.
  - **IPMA earthquakes** (Portugal, Azores, Madeira) below M2.5; its weather warnings already arrive through MeteoAlarm. API licence not found yet.
  - **Official cyclone forecasts:** NHC and JMA tracks and cones (ADR 32, 37), then the other regional centres; JTWC parked (ADR 37); GDACS gives impact only.
  - **Volcano advisories** (Smithsonian weekly reports, aviation ash centres) and **flood forecasts** (Copernicus GloFAS).
- **Live flights and armed conflicts (ADR 27, owner 2026-11-19).** Two layers beside hazards; Shield takes over Skyvisor's flight idea. **No riots or protests layer** (owner). Licences re-checked on the live terms pages before any code; no key or account until the owner says (product first).
  - [x] **L1 Live flights (backend):** `GET /v1/aircraft?bbox=` from **adsb.lol** (data ODbL 1.0: attribution "© adsb.lol contributors"), no key (owner, 2026-11-19), ADR 28. `internal/sources/adsblol` reads `/v2/point` (radius in nautical miles, measured; capped at 250); `internal/aircraft` caches fixed 5° cells. Nothing persisted; no history, no per-aircraft pages. OpenSky, ADS-B Exchange, airplanes.live and adsb.fi are non-commercial only.
    - Quota, checked 2026-11-19: no key 500 requests/day per IP. Free keys: adhoc 1,000/day; feeder 7,200/day plus a whole-world snapshot twice a minute (needs a receiver feeding adsb.lol; the snapshot answers only from the feeding IP). Paid €20/€50/€99 a month; whole-world queries only from €499.
    - [ ] **At web launch (owner, 2026-11-19: free key):** a feeder key if a receiver feeds adsb.lol, else the adhoc key. Plumbed 2026-12-12: `AIRCRAFT_FEED_KEY` (env + sealed secret, sent as `x-api-key`, never to another host on a redirect) and `AIRCRAFT_FEED_PER_DAY` (default 450). Still to do with the key: seal it, set the pace to fit the tier (about 900 for adhoc), and re-run `TestSteadyState` sizing. Opted-out aircraft (LADD, PIA) stay hidden (owner).
    - Military aircraft are shown as the feed gives them (`military`); LADD and privacy-address aircraft are dropped.
    - Clients (web + Apple, owner 2026-11-19): a layer toggle shown when the view is small enough (gate on view size, not zoom: a bbox may span 4 cells of 5°, so 5° × 5° always fits; on a 400 say "zoom in"), refresh no faster than once a minute while visible, show `dataAt` and mark `complete: false`, heading-rotated glyph, callsign/altitude/speed in a sheet, ODbL attribution on the map. Develop against `go run ./cmd/aircraft-replay` with `AIRCRAFT_FEED_URL=http://127.0.0.1:18091`, never the live quota.
    - [x] **Apple client (2026-11-25):** an `airplane` toggle in the map controls (⌥⌘A), shown only when the provider has flights (`supportsAircraft`; not with sample data), **off at every launch and never saved**. Flights load on their own task, apart from the map's load, so hazards never wait on the feed and toggling the layer never reloads them. A new view is asked at once and restarts the minute; the same view is asked again only by the minute timer (never by hazard polls, Refresh or stream bursts, even after a failure or a server "zoom in"), and the timer pauses while the window is in the background: the feed's quota is shared server-wide. The view gate mirrors the server's cell count on the box as sent (`AircraftArea`); a view too large, or a 400, says "Flights · zoom in to see them" and clears the layer. On the map: `airplane` turned to the track (a dot when there is no track), below every event marker and giving way to all of them on collision (display priority 50, under resolved events at 100), never clustered, moved in place on each refresh and re-rendered only when its look changes. A selected aircraft stays in the sheet with its last position until closed, even when the next answer no longer holds it (on iPhone the rising sheet shrinks the view over it). A failure for a new view drops the old view's positions rather than count them as this one's. The legend gives the count, "Positions from N min ago · HH:MM UTC" (`dataAt`, the oldest cell in view, which can be up to 12 minutes without a key), an "Incomplete" line for `complete: false`, a line when a refresh failed, and the ODbL attribution. The aircraft sheet (iPhone) or inspector (iPad, Mac) is a position report, never a flight page: emergency and military flags, when the position was received, altitude ft (m), ground speed kt (km/h), track, vertical rate, type, registration, squawk, address, the coverage caveat and the licence link. DEBUG `SHIELD_FLIGHTS=1`, `SHIELD_AIRCRAFT=<hex>`. Web: done 2026-12-02 (#76).
  - [x] **L2 Armed conflicts (first, owner 2026-11-19):** done: `internal/sources/ucdp`, monthly Candidate CSVs (public, no token), 90 days after each end date, batches of 200, severity table in `docs/severity.md`, attrs in `docs/attrs.md`. Planned design, kept for reference: **UCDP** (Uppsala; CC BY 4.0, citation required). GED Candidate events monthly (provisional), GED yearly. Each event is geocoded with a precision code, a date range, a violence type (state-based, non-state, one-sided) and fatality estimates. ACLED needs a paid corporate licence (EULA 2026-11-01); GDELT is free but machine-coded from news, so it is not used (it would contradict "trusted event data").
    - **Outages (2026-12-13):** UCDP's whole server was unreachable on the first production poll. A failed poll now gets 10 attempts (about 4 h 15 min of River backoff, inside the 6 h interval) instead of 3 (two minutes). Until a first poll succeeds the layer is empty, so a client must say the data are unavailable rather than "none in this view": `/v1/sources` has no `lastSuccessAt` for `ucdp` then.
    - As events: new type `conflict`, kind `observed`, resolved by date (shown as "past 90 days", never live), severity from the best fatality estimate (table in `docs/severity.md`, like every source). Low-precision geocodes (region/country) drawn at that precision, not as exact points.
    - To verify first: the UCDP API needs an emailed token (3–5 working days); check whether the Candidate CSV downloads work without one.
    - Copy: "Conflict data are monthly research estimates (UCDP), not live reports". App Store 1.1.7: the conflict layer is never monetised or promoted on its own.
    - **Front line changes (ADR 43; owner 2026-12-16 idea, built 2026-12-19 on the owner's yes, ahead of the 10-strangers rule).** Places in Ukraine that changed hands on each of the last seven published days, from VIINA where DeepStateMap and UAControlMap agree (option A). Backend: `internal/sources/viina`, `GET /v1/front-line` and `/v1/front-line/shapes/{sha256}.geojson`. **Off in production** until VIINA confirms the licence covers public display (`FRONT_LINE_ENABLED`; letter drafted by the web session for the owner to send). Confirmed changes are few: 2 to 16 a month in July to December 2026, one in the week to 18 December, so most days read "no confirmed change". Web: done 2026-12-20 (#169, #172, #177, #178). Apple: done 2026-12-22 (#179, #180, #184); its Mac and iPad layouts have not been looked at. Other wars (Sudan, Myanmar): no licensed data found.
    - [x] **Apple client (2026-11-19):** a layer toggle in the map controls (`scope`, ⌥⌘C; off by default, saved with the filters) loads `type=conflict` as its own snapshot, with no time window, so conflicts never enter the hazard counts, clusters or list. On the map: the `scope` glyph by severity, a dashed ring for any geocode but `exact`, dashed conflict clusters with a badge, own local clustering, and they give way to hazards. The legend carries the copy line. The list adds an "Armed conflicts · past 90 days" section. Rows and detail show deaths and dates ("9 Aug – 10 Sep · monthly estimate (UCDP)"), never "updated N ago". Detail figures: deaths, range, violence type, conflict, sides with deaths, location precision, UCDP review status and sources used. The severity note explains the death basis and why it is provisional. No toasts (the stream stays hazards only). `HazardType.hazards` keeps conflict out of the hazard filters and the API's default. DEBUG `SHIELD_CONFLICTS=1`. Web: done 2026-11-26 (#72).
  - [x] **L3 Military bases (owner, 2026-11-19; source: Wikidata, owner):** done (backend, ADR 29): `GET /v1/bases?bbox=` (worldwide without `bbox`: 3,092 bases, about 143 KB gzipped, measured 2026-11-25), from `internal/sources/wikidata`, a weekly worker poll of 16 installation classes on the Wikidata Query Service (CC0; credit "Wikidata" and link each item). A static layer, not events: no time, no severity. Only named items with coordinates and no recorded closure; "listed on Wikidata", never "active". Clients: web and Apple layer toggles, glyph per `kind`, the `note` shown with the layer, a link to each Wikidata item. **Barracks stay out** (owner, 2026-11-25): ~1,193 items, many of them historic buildings; they belong in L4.
    - [x] **Apple client (2026-11-25):** a `star.square` toggle in the map controls (⌥⌘B), shown only when the provider has bases (`supportsBases`; not with sample data), **off by default and saved with the filters** (no quota behind it; an older saved blob reads as off). The whole list loads once, worldwide, on its own task: a pan never asks again, and toggling the layer never reloads hazards. A layer restored as on loads at the first map load; a failed load is retried by a map load no sooner than a minute after the failed request was asked (so the map's own minute poll retries it), and at once by turning the layer off and on; a provider without bases is never asked, whatever the saved setting. On the map: a small square chip with a glyph per `kind` (`airplane`, `ferry.fill`, `location.north.line.fill` for missile sites since `scope` is the conflicts glyph, `antenna.radiowaves.left.and.right`, `star.fill`; an unknown kind draws as `base`), drawn from one image cached per kind rather than a SwiftUI view per marker, so 3,092 markers stay cheap (measured idle only: iPhone simulator at world zoom, 0% CPU, 141 MB; not yet measured while panning). Display priority 75, between aircraft (50) and resolved events (100); never clustered, hidden by MapKit on collision, and `.required` while selected. Only one of event, aircraft or base is selected at a time. The legend gives the count listed in view (client-side, antimeridian-safe; hidden and covered bases included, hence "listed"), the server's `note` verbatim, and "Listed on Wikidata · refreshed 25 Nov 2026 · CC0 1.0". The base sheet (iPhone) or inspector (iPad, Mac): kind, name, Wikidata description, type, operator, country, coordinates, the item ID, "Open on Wikidata", and the note; never "active". DEBUG `SHIELD_BASES=1`, `SHIELD_BASE=<Wikidata ID>`. Web not started.
  - [x] **L4 Historic buildings (owner, 2026-11-25):** **Step 2 done (backend, ADR 30, 2026-11-26):** the new kind `general` ("Landmarks": 78 classes, plus mausoleums, basilicas, Roman monuments and Shinto shrines), and cultural World Heritage Sites with a filterable `worldHeritage` flag. 209,273 sites (206,183 shown, 153,652 general); points ranked by sitelinks. Clients: a `general` filter, a World Heritage toggle, and the Tokyo truncation (most notable kept). a separate static layer for historic sites, so L3 stays installations in use. **Step 1 done (backend, ADR 30):** `GET /v1/historic?bbox=&zoom=&kind=`, 53,265 sites (50,173 shown: 26,631 castles, 18,817 military, 4,725 memorials, measured 2026-11-25), grid below zoom 8, points from zoom 8 (densest view 230 KB gzipped). Owner calls: castles have their own filter; military museums, war cemeteries and hillforts are in. Clients: a layer with a filter per kind, off by default. Step 2 (general historic buildings) not built. Starting point: what L3 leaves out (barracks, forts, former bases, World War sites, castles and ruins), from Wikidata like L3 (CC0, link each item), as `/v1/<layer>?bbox=` with its own toggle, off by default. **Scope (owner, 2026-11-25): both, military first, and filterable.** One historic layer whose items carry a `kind` (military heritage or general historic building), filterable on the server (`kind=`) and in the clients, which show one layer with a filter for each kind. Step 1, military heritage: measured at ~50,000 items with castles, so grid and bbox like fires, not one worldwide answer. Step 2, general historic buildings: likely hundreds of thousands of items, so bbox-only below a zoom threshold, clustered when zoomed out, and fetched from Wikidata in pages within its 60 s-per-minute query budget. Size check first. Open: the classes to take for each kind.
    - [x] **Apple client (2026-11-25):** a `building.columns` toggle in the map controls (⌥⌘L; ⌥⌘S until 2026-11-26, moved off the Finder sidebar shortcut), shown only when the provider has historic sites (`supportsHistoric`), **off by default and saved with the filters**, with its groups (castles, military heritage, memorials, and since PR #65 landmarks) as switches in the filter sheet's "Historic sites" section (saved as excluded groups, so a group added later shows; the last one stays on, since the API reads none as all). Below zoom 8 the grid's counts are a neutral stipple overlay (no annotations); from zoom 8 up to `HistoricLayer.chipLimit` (1,000) sites in view each is a capsule chip (glyph per group, a neutral pin for a group the app doesn't know, never military; display priority 58-72 by notability, under bases), and above it every site is a dot and the 1,000 best known in the view (sitelinks, then World Heritage, then ID) are chips over them (owner, 2026-11-26; measured on the Mac, densest Flanders view: 95th-percentile frame gap 33-35 ms against 25 ms with the layer off). **Measured (Mac, densest view, Flanders):** about 2,700 chips put the main thread's 95th-percentile frame gap at 63-66 ms against 25-29 ms without the layer, with hitches past 600 ms; about 1,100 chips 41 ms; dots 27 ms. Requests: the world's grid in one answer below zoom 6, the view plus half a view at 6-7, the exact view from 8 (a padded large-window view passes the 10,000 cap); an answer is reused for any view it covers and never on the 60 s refresh; a points answer drawn as dots or truncated is asked again on zooming in. Turning groups off filters the answer on screen at once, with no request (unless its sites were cut short), so a group turned off never stays drawn; a failure waits a minute only before asking the same again (a rate limit holds back every request), and a request for a view the map has left is dropped. **The data grew on 2026-11-25 at 20:28** (a refresh; no code change): 203,532 sites, the world grid 17,448 cells at zoom 5 (129 KB gzipped), and the densest large-window view at zoom 8 now comes back cut short at 10,000 (legend "over 10,000", dots). **Step 2 contract (PR #65, 2026-11-26):** a fourth group, Landmarks (`general`, `building.columns.fill`; a group the app doesn't know is now a neutral `mappin`), with its own switch; each site's `worldHeritage` (a "UNESCO" line in its sheet) and `sitelinks`, which set its chip's display priority (58-72, the better known kept where chips collide); from zoom 8 the request is clamped to just under 30° × 20° around the view's centre (the server answers 400 beyond); a cut-short answer says "The best-known sites are shown. Zoom in for more." **World Heritage only (owner via the web session, 2026-11-26, "Apple to match"):** a "World Heritage Sites only" switch in the filter sheet (saved), sent as `worldHeritage=true` with the groups, in both modes; a points answer for every site not cut short is filtered on the device instead, and the legend reads "World Heritage sites". DEBUG: `SHIELD_WORLD_HERITAGE=1`. A World Heritage chip carries a small checkmark seal in ink (2026-11-26). **VoiceOver (2026-11-26):** every marker (events, clusters, aircraft, bases, historic sites) shares `MarkerView`: one spoken element with the button role and its selected state, pressed like a tap (it selects through the map; checked on the Mac for a chip, an event, a cluster, a base and an aircraft from the replay), and on iOS a VoiceOver frame of at least 44 pt. Cluster labels start "Cluster,". A marker MapKit hides (beaten in a collision, a cluster member) is no longer an accessibility element on iOS and reports no frame: MapKit hides it with `isHidden` but its container still handed it to accessibility, so an event under a cluster was a button there in the tree (found 2026-11-26). A selected event or aircraft never loses a collision (`.required`, as bases and sites), so it can't vanish while its detail is open (its neighbours may give way instead).
      - **iOS tests (2026-11-26):** `ShieldUITests` (accessibility tree, real app on the local API): every marker type is a button with its label and a 44 pt frame, and a tap selects it and opens its detail. `ShieldTests` (hosted, a real `MKMapView`): the VoiceOver double-tap (`accessibilityActivate`) selects the marker on the map; traits, selected state on reuse, the 44 pt frame around the chip, a hidden marker's empty frame, and the selected event's priority; each checked to fail without its code. Run against the API the app is built for (Debug: :8080; for another `API_BASE_URL`, pass the same URL as `TEST_RUNNER_SHIELD_UITEST_API`; UI tests skip when it doesn't answer); the aircraft test only with `TEST_RUNNER_SHIELD_UITEST_FLIGHTS=1` and the API on the replay. Not in CI (CI builds only).
      - **Still only on an iPhone with VoiceOver:** swiping between markers, touch exploration (whether a finger finds a marker anywhere in its 44 pt frame), and that VoiceOver skips a hidden marker (the tests prove the marker's side: no element, no frame; MapKit's container still lists it). Which marker a finger tap selects is MapKit's own choice (it pads taps itself), not the 44 pt frame. The Mac's hidden markers are not checked. Cluster labels start "Cluster,". The selected site keeps its chip and its sheet (iPhone) or inspector (Mac, iPad) while the answer drops it. The legend shows the count ("about" for the grid), a zoom hint and the note; on iPhone the note is left to the filter sheet and the site's sheet (five lines there). DEBUG: `SHIELD_HISTORIC=1`, `SHIELD_SITE=<QID>`. Not in the web client yet.
- **Widgets (owner asked to start planning, 2026-11-25; W1 built Debug-only 2026-11-26):** plan in `docs/widgets.md`: a configurable "watched country" widget first (App Intents, no App Group), Lock Screen accessories next; left out of Beta and Release until the extension is signed (owner's call); the API host they waited for is live since 2026-12-13.
- **One MeteoAlarm country can go dark unseen (found 2026-12-22):** a country whose feed fails is logged and skipped, so `/v1/sources` still reads healthy and names it as covered. The Dutch feed failed every poll for at least 70 hours this way (39 MB, over the client's 16 MiB cap; fixed). Record the last success per country, show it in `/v1/sources`, and alert on it. The Dutch feed has no gzip and no validators, so since 2026-12-23 (owner, ADR 44) it is read when its index changes, and every 30 minutes otherwise.
- **MeteoAlarm's terms, what is left (found 2026-12-23; ADR 44 did the delay and the disclaimer):** label the time of issue in a warning's details (today it appears as an observed or updated time), check whether any national service adds terms of its own, and review whether every changed field goes out beside the original. Details in `docs/sources-licensing.md`.
- **Phase 5 — Layers:** licensed rain radar/precipitation, smoke, storm tracks, timeline replay, `ST_AsMVT` vector tiles, Copernicus EFFIS, cross-source merging.


## UI/UX audit (2027-01-02)

Measured against the UI rules in this repo's agent files (`84222f5` on `main`). Code was read and public pages and stored screenshots were looked at; nothing was run on a phone. Order: what blocks use or access first, then what people see, then tokens. Where a rule and `DESIGN.md` disagreed, the rule won and `DESIGN.md` was changed, so until an item here is done the code is behind the document.

| Rule | Web | iPhone | Android |
| --- | --- | --- | --- |
| Tokens only | partly | partly | pass |
| No starter-kit look | partly | pass | pass |
| Stop boxing everything | pass | pass | not checked |
| Cut badge and icon noise | pass | pass | pass |
| Typography discipline | **no** | **no** | partly |
| Tight, specific copy | partly | partly | pass |
| No gratuitous gamification | pass | pass | pass |
| Contrast | **no** | **no** | partly |
| Customize primitives | pass | – | – |
| Layout and responsive range | partly | – | – |
| Full state coverage | partly | – | – |
| Semantics and accessibility | pass | – | – |
| Task-first navigation | pass | – | – |
| Native navigation | – | partly | not checked |
| Platform fidelity | – | pass | not checked |
| Safe areas and gestures | – | partly | pass |
| Ergonomics and targets | – | partly | partly |
| Dynamic Type | – | partly | – |
| Glass restraint | – | pass | – |
| True dark mode | – | pass | pass |
| Offline states | – | pass | **no** |
| Single framework era | – | pass | pass |
| Font scale | – | – | pass |

**Not verified visually:**

- Web: The live site may lag main: it was loaded at 320, 640 and 1280 px (11 public pages), with data as it was that minute.
- Web: Real 200% browser zoom (640 px wide was used as its equivalent) and text-only zoom.
- Web: Event detail, Ask, the filter sheet, alerts with rows, saved regions with rows, replay and the front line layer: read in code, not opened in the browser.
- Web: Loading, failed, offline and not-found states: read in code only.
- Web: The faint label contrast on the desktop inspector, whose background is a blurred translucent panel over the map.
- Web: Keyboard tab order and focus rings in a real browser.
- Web: Ultrawide screens: nothing wider than 1280 px was loaded.
- iPhone: All iOS screens: the repo has no iOS screenshot goldens and no simulator was run.
- iPhone: Dynamic Type at AX sizes: stat strip wrap, filter chips, replay bar, event rows with lineLimit(1), widget.
- iPhone: The faint-label contrast on the iPhone sheet, whose background is a material over the map, not a flat panel.
- iPhone: Swipe and drag conflicts between the horizontal filter chip row, the replay slider and the bottom sheet.
- iPhone: Keyboard over the Ask composer and the search field at the medium detent.
- iPhone: VoiceOver order and marker exploration on a device (docs/BACKLOG.md, L4 note 'Still only on an iPhone with VoiceOver').
- iPhone: Nested borders and material-over-material where floating legends overlap the sheet.
- Android: Anything on a device or emulator: none was run.
- Android: The credit over real map tiles: the monitor goldens draw it on a plain canvas, so its contrast over the basemap was computed against canvas only.
- Android: Stale and resolved markers against the basemap: the goldens draw them on the raised colour, and the contrast figures are computed against canvas.
- Android: TalkBack on the map and the 24 dp tap reach: markers are not shown on the screen yet (backlog A2 2b).
- Android: Predictive back, keyboard and bottom sheets: no such screens exist yet.

### UIX-001 · Raise the contrast of faint label text to 4.5:1 · S

**Web.** The event detail's section labels and the map snippet's caption use the faint colour at 11 px. On the panel surface that is 4.30:1, just under the 4.5:1 minimum; the token file asks only 3.0 of this pair. Rule: Contrast. Severity: blocks use or access.

**Evidence:** `shield-app-web/apps/web/src/features/detail/Eyebrow.tsx:5`, `shield-app-web/apps/web/src/features/sources/SourceBadge.tsx:46`, `shield-app-web/apps/web/src/features/detail/EventMapSnippet.tsx:101`, `design/tokens.json:277`. 3 matches: `git grep -nP '(?<!:)text-faint' -- 'shield-app-web/apps/web/src' ':!*.test.*'`.

**Done when:** No text uses a colour under 4.5:1 on its surface, and contrastPairs in design/tokens.json asks 4.5 of every pair used for text.

### UIX-002 · Give text fields and the sheet handle a 3:1 edge · M

**Web.** Text fields are marked only by a fill that is 1.23:1 against the panel, the Ask field by a 1.5:1 border, and the sheet's drag handle is 2.49:1. The rule asks 3:1 for control borders. Rule: Contrast. Severity: blocks use or access.

**Evidence:** `shield-app-web/apps/web/src/features/regions/RegionForm.tsx:39`, `shield-app-web/apps/web/src/features/ask/AskComposer.tsx:91`, `shield-app-web/apps/web/src/app/shell/BottomSheet.tsx:130`, `shield-app-web/apps/web/src/features/countries/CountriesPane.tsx:88`.

**Done when:** Each control's edge or fill is at least 3:1 against the surface behind it, with the pairs added to contrastPairs.

### UIX-003 · Raise the contrast of faint label text to 4.5:1 · S

**iPhone.** Section labels and the 'Official source' chevron use the faint colour, which is 4.30:1 on the panel surface and 3.13:1 on raised. At 11 pt this is below the 4.5:1 minimum; the token file only asks 3.0 of this pair. Rule: Contrast. Severity: blocks use or access.

**Evidence:** `shield-apple/Shield/Map/EventDetailView.swift:295`, `shield-apple/Shield/Components/SourceBadge.swift:32`, `shield-apple/ShieldWidgets/CountryWidgetView.swift:104`, `shield-apple/Shield/Map/EventDetailView.swift:515`. 7 matches: `git grep -nP 'foregroundStyle\(Color\.faint\)' -- 'shield-apple/Shield' 'shield-apple/ShieldWidgets' ':!shield-apple/Shield/Gallery'`.

**Done when:** No text uses Color.faint on panel or raised, or the faint/panel pair in design/tokens.json contrastPairs has min 4.5 and the token check passes.

### UIX-004 · Replace uppercase micro labels with sentence case · M

**Web.** Section headings across the app (Source, Timeline, Events, By type and severity, settings groups), the stat strip's labels and the EVENWATCH wordmark are tiny, tracked and all caps. The new rules ban all-caps eyebrow labels and ask for sentence case on headings. Rule: Typography discipline. Severity: visible.

**Evidence:** `shield-app-web/apps/web/src/features/detail/Eyebrow.tsx:5`, `shield-app-web/apps/web/src/features/countries/Section.tsx:7`, `shield-app-web/apps/web/src/features/monitor/StatStrip.tsx:27`, `shield-app-web/apps/web/src/app/shell/Brand.tsx:4`, `shield-app-web/apps/web/src/features/landing/WorldStrip.tsx:24`. 21 matches: `git grep -nP 'text-micro[^"]*\buppercase\b' -- 'shield-app-web/apps/web/src' ':!*.test.*'`.

**Done when:** The count command prints nothing, and design/tokens.json no longer gives micro an uppercase case.

### UIX-005 · Break up lines that chain two or more middle dots · M

**Web.** The arrival toast ("New · Severe earthquake · M6.1 · Chile"), alert rows and notifications, the phone sheet's one-line stat strip and a region's filter line join three or four parts with middle dots. Rule: Tight, specific copy. Severity: visible.

**Evidence:** `shield-app-web/apps/web/src/domain/eventFacts.ts:258`, `shield-app-web/apps/web/src/features/alerts/AlertRow.tsx:44`, `shield-app-web/apps/web/src/features/alerts/notifications.ts:33`, `shield-app-web/apps/web/src/features/regions/regionWords.ts:49`, `shield-app-web/apps/web/src/features/monitor/StatStrip.tsx:96`.

**Done when:** No string shown to a person holds more than one middle dot.

### UIX-006 · Keep the sheet's search placeholder whole at 320 px · S

**Web.** On a 320 px wide phone the search field in the bottom sheet shares its row with four 44 px buttons, so the word Search is cut off at the field's edge. Seen on the live site; the same layout is on main. Rule: Layout and responsive range. Severity: visible.

**Evidence:** `shield-app-web/apps/web/src/features/search/SearchField.tsx:95`, `shield-app-web/apps/web/src/app/shell/SheetHeader.tsx:48`.

**Done when:** At 320 px the placeholder shows in full, or the field shows only its icon with its accessible name kept.

### UIX-007 · Replace uppercase micro labels with sentence case · M

**iPhone.** Section labels above content are tiny, tracked and all caps (SOURCE, TIMELINE, FORECAST TRACK, TIME, PRIVACY), and the map's status capsule opens with an all-caps EVENWATCH wordmark. The new rules ban all-caps eyebrow labels. Rule: Typography discipline. Severity: visible.

**Evidence:** `shield-apple/Shield/Map/EventDetailView.swift:292`, `shield-apple/Shield/Map/MapScreen.swift:1474`, `shield-apple/Shield/Components/StatStrip.swift:198`, `shield-apple/Shield/Map/SettingsView.swift:18`, `design/tokens.json:237`. 23 matches: `git grep -nP 'textCase\(\.uppercase\)|Text\([a-zA-Z.]+\.uppercased\(\)\)|Text\("[A-Z][A-Z ·/]{3,}"\)' -- 'shield-apple/Shield' 'shield-apple/ShieldWidgets' ':!shield-apple/Shield/Gallery'`.

**Done when:** The count command returns 0 and the micro entry in design/tokens.json no longer says uppercase.

### UIX-008 · Give chips, matrix cells and close buttons a 44 pt hit region · S

**iPhone.** Filter chips and matrix cells are 32 pt high, the country filter chip 28 pt, and the close or dismiss buttons on the event detail, the arrival toast and Ask's undo toast are 28 to 32 pt squares. They are harder to hit than the 44 pt minimum. Rule: Ergonomics and targets. Severity: visible.

**Evidence:** `shield-apple/Shield/Components/FilterChips.swift:83`, `shield-apple/Shield/Map/CountryView.swift:216`, `shield-apple/Shield/Map/EventDetailView.swift:139`, `shield-apple/Shield/Components/NewEventToast.swift:34`, `shield-apple/Shield/Components/TypeSeverityMatrix.swift:106`.

**Done when:** Each of these controls has a content shape of at least 44 by 44 pt (the drawn chip may stay 32), and ShieldUITests asserts the frames as it does for map markers.

### UIX-009 · Name the action on Ask's permission button and onboarding's next button · S

**iPhone.** Ask's permission step offers 'Continue' for sending the question to the AI provider, and onboarding's main button says 'Next' until the last card. Rule: Tight, specific copy. Severity: visible.

**Evidence:** `shield-apple/Shield/Ask/AskPanel.swift:566`, `shield-apple/Shield/Map/OnboardingView.swift:43`.

**Done when:** Neither button reads Continue or Next; each names what happens (for example 'Send question').

### UIX-010 · Break up lines that chain two or more middle dots · M

**iPhone.** The arrival toast ('New · Severe earthquake · M6.1 · Chile'), the front-line headline detail, the heat-detections legend and a source's stale status line join three or four parts with middle dots. Rule: Tight, specific copy. Severity: visible.

**Evidence:** `shield-core/Sources/ShieldCore/EventFacts.swift:320`, `shield-core/Sources/ShieldCore/FrontLine.swift:238`, `shield-apple/Shield/Map/MapScreen.swift:1789`, `shield-core/Sources/ShieldCore/Source.swift:89`, `shield-apple/Shield/Components/StatStrip.swift:52`. 4 matches: `git grep -nP 'joined\(separator: " · "\)' -- 'shield-apple/Shield' 'shield-core/Sources'`.

**Done when:** No user-facing line built in these files shows more than one middle dot; the unit tests that pin these strings are updated.

### UIX-011 · Give the map credit links a 48 dp touch target · S

**Android.** The three licence links in the map credit are single lines of 11 sp text, one space apart, so each is about 15 dp tall and a finger can easily hit the wrong one or miss. Rule: Ergonomics and targets. Severity: visible.

**Evidence:** `shield-android/feature/monitor/src/main/kotlin/com/fernandocorreia/shield/feature/monitor/MapCredit.kt:46`, `shield-android/feature/monitor/src/main/kotlin/com/fernandocorreia/shield/feature/monitor/MapCredit.kt:54`, `shield-android/feature/monitor/src/main/kotlin/com/fernandocorreia/shield/feature/monitor/MapCredit.kt:36`.

**Done when:** Every tappable part of the credit has touch bounds of at least 48 by 48 dp (for example the credit is one 48 dp target that opens the three links), checked by a Compose test on the node's touch bounds.

### UIX-012 · Show load failure, stale data and offline on the monitor screen · L

**Android.** The screen draws an empty map whatever the state: a failed load, old data or a lost connection look the same as no events, and there is no retry. Rule: Offline states. Severity: visible.

**Evidence:** `shield-android/feature/monitor/src/main/kotlin/com/fernandocorreia/shield/feature/monitor/MonitorScreen.kt:23`, `shield-android/feature/monitor/src/main/kotlin/com/fernandocorreia/shield/feature/monitor/state/MonitorState.kt:18`, `shield-android/feature/monitor/src/main/kotlin/com/fernandocorreia/shield/feature/monitor/state/MonitorState.kt:44`. See also A2 2b.

**Done when:** MonitorScreen reads MonitorState and shows, with screenshot tests for each: loading, a failed first load with Retry, stale or offline data with the time of the last load while the markers stay, and no events in view.

### UIX-013 · Drop the monospace font on the country code · S

**Web.** The ISO code beside a country's name is set in a monospace font, on a label that is not for developers. Rule: Typography discipline. Severity: tokens and consistency.

**Evidence:** `shield-app-web/apps/web/src/features/countries/CountryHeader.tsx:49`, `shield-app-web/apps/web/src/features/regions/CountryChoice.tsx:33`. 2 matches: `git grep -nP '(?<!-)font-mono' -- 'shield-app-web/apps/web/src' ':!*.test.*' ':!*ShortcutsHelp.tsx' ':!*SettingsView.tsx'`.

**Done when:** font-mono is left only on keyboard keys and the build label.

### UIX-014 · Use one radius for buttons of the same rank · S

**Web.** Filled primary buttons are 8 px cornered in the shared Button and on the landing page, 12 px in Ask and fully round in Saved regions; outlined buttons vary the same way. Rule: No starter-kit look. Severity: tokens and consistency.

**Evidence:** `shield-app-web/apps/web/src/components/ui/button.tsx:9`, `shield-app-web/apps/web/src/features/ask/AskComposer.tsx:105`, `shield-app-web/apps/web/src/features/regions/RegionEditor.tsx:14`, `shield-app-web/apps/web/src/features/countries/CountryEvents.tsx:47`.

**Done when:** Every primary and secondary button takes its radius from the shared Button, or from one named interactive radius.

### UIX-015 · Move arbitrary sizes, the off-scale radius and the hand-set tracking to tokens · M

**Web.** A few components size things with raw pixel values, one legend uses Tailwind's own 2xl radius instead of a token, and 15 labels override the micro style's tracking by hand. Rule: Tokens only. Severity: tokens and consistency.

**Evidence:** `shield-app-web/apps/web/src/features/detections/DetectionLegend.tsx:27`, `shield-app-web/apps/web/src/features/frontLine/FrontLegend.tsx:28`, `shield-app-web/apps/web/src/features/detail/RevisionTimeline.tsx:33`, `shield-app-web/apps/web/src/features/replay/ReplayBar.tsx:250`, `shield-app-web/apps/web/src/features/detail/Eyebrow.tsx:5`. 30 matches: `git grep -nP '\b(w|h|size|mt|rounded)-\[[0-9.]+px\]|rounded-2xl|tracking-\[0\.08em\]' -- 'shield-app-web/apps/web/src' ':!*.test.*'`.

**Done when:** The count command prints nothing, apart from sizes kept in one named constant file.

### UIX-016 · Cap or window the lists that can reach hundreds of rows · M

**Web.** A saved region asks for up to 2,000 events and the alert list keeps up to 500, and both are rendered whole, as is the monitor's list. On a busy region that is thousands of DOM nodes in the sheet. Rule: Full state coverage. Severity: tokens and consistency.

**Evidence:** `shield-app-web/apps/web/src/domain/regions.ts:64`, `shield-app-web/apps/web/src/features/regions/RegionEvents.tsx:41`, `shield-app-web/apps/web/src/features/events/EventList.tsx:19`, `shield-app-web/apps/web/src/features/alerts/alertStore.ts:19`.

**Done when:** A list of 500 or more rows renders only the rows near the viewport, or shows a first page with a way to see more.

### UIX-017 · Drop the monospaced font on the country code · S

**iPhone.** The ISO code beside the country name is set in SF Mono, a monospace font on a label that is not for developers. Rule: Typography discipline. Severity: tokens and consistency.

**Evidence:** `shield-apple/Shield/Map/CountryView.swift:43`. 1 matches: `git grep -nP '\.monospaced\(\)' -- 'shield-apple/Shield' 'shield-apple/ShieldWidgets' ':!shield-apple/Shield/Gallery'`.

**Done when:** The count command returns 0.

### UIX-018 · Move literal paddings and spacings to space tokens · S

**iPhone.** Seventeen views pad or space by raw numbers (2, 3, 5, 6 pt) that are not on the 4 pt token grid, so they drift from ShieldSpace. Rule: Tokens only. Severity: tokens and consistency.

**Evidence:** `shield-apple/Shield/Components/KindChip.swift:20`, `shield-apple/Shield/Components/FilterChips.swift:47`, `shield-apple/Shield/Map/EventDetailView.swift:547`, `shield-apple/Shield/Map/MapSearch.swift:278`. 17 matches: `git grep -nP '\.padding\((\.[a-z]+, )?[0-9.]+\)|spacing: [1-9][0-9]*[,)]|cornerRadius: [0-9]+' -- 'shield-apple/Shield' 'shield-apple/ShieldWidgets' ':!*Tokens.gen.swift' ':!shield-apple/Shield/Gallery'`.

**Done when:** The count command returns 0, with any new half-step added to design/tokens.json rather than written in a view.

### UIX-019 · Size in-text icons with text styles, not fixed points · M

**iPhone.** Icons inside rows and buttons (chip close marks, the detail's close and link icons, legend and layer icons) use fixed point sizes, so they stay small while the text beside them grows with Dynamic Type. Map markers are a fair exception. Rule: Dynamic Type. Severity: tokens and consistency.

**Evidence:** `shield-apple/Shield/Map/EventDetailView.swift:457`, `shield-apple/Shield/Components/FilterChips.swift:62`, `shield-apple/Shield/Map/FilterSheet.swift:85`, `shield-apple/Shield/Map/MapScreen.swift:1821`. 30 matches: `git grep -nP '\.font\(\.system\(size' -- 'shield-apple/Shield' ':!shield-apple/Shield/Gallery'`.

**Done when:** Icons outside map markers use a ShieldFont style or imageScale, and the count command lists only marker views.

### UIX-020 · Take the eyebrow tracking and weight out of the micro text style · S

**Android.** The micro style is still defined as the all-caps eyebrow (semibold, +0.9 sp tracking), so its only user overrides it by hand and Material's labelSmall inherits the eyebrow spacing. Rule: Typography discipline. Severity: tokens and consistency.

**Evidence:** `design/tokens.json:237`, `shield-android/feature/monitor/src/main/kotlin/com/fernandocorreia/shield/feature/monitor/MapCredit.kt:46`, `shield-android/core/designsystem/src/main/kotlin/com/fernandocorreia/shield/core/designsystem/ShieldTheme.kt:52`.

**Done when:** design/tokens.json defines the 11 sp style without uppercase or tracking, Tokens.gen.kt is generated again, and MapCredit uses the style with no copy(...) override.

### UIX-021 · Make CI enforce the UI rules · M

**Web.** The default palette is already off and axe already runs, but nothing checks narrow screens, arbitrary values or control edges. Rule: self-check. Severity: tokens and consistency.

**Done when:** an e2e run at 320 px fails on horizontal overflow, lint fails on arbitrary Tailwind values and on `uppercase` or `font-mono` outside an allow list, and `contrastPairs` in `design/tokens.json` covers control edges at 3 and every text pair at 4.5.

### UIX-022 · Make CI enforce the UI rules · M

**iPhone.** No test catches small targets, low contrast or clipped text yet. Rule: self-check. Severity: tokens and consistency.

**Done when:** a UI test calls `performAccessibilityAudit(for: [.hitRegion, .contrast, .dynamicType])` on the root screen of every tab and passes in CI. Each exception names the element and the reason.

### UIX-023 · Make CI enforce the UI rules · M

**Android.** No test catches small targets, low contrast or missing labels yet. Rule: self-check. Severity: tokens and consistency.

**Done when:** Compose tests run the Accessibility Test Framework checks on every main screen in CI (target size, contrast, labels), and those screens have a golden at font scale 2. Each exception names the element and the reason.

### UIX-024 · Give the iPhone app a tab bar · L

**iPhone.** The owner decided on 2027-01-02 (ADR 47): the app gets a tab bar. Today it is one map with a permanent sheet, and Sources and Settings open from buttons. Draft for the owner's verdict: *Map*, *Sources*, *Settings*, with *Saved* and *Alerts* joining when they are built after the gate. Rule: Native navigation. Severity: visible.

To settle in the mock-up: how the sheet rests above the bar at each height, and how much map is left on the smallest iPhone. iPad and Mac keep their sidebar. Android copies the result, so its shell (part 2c) should wait for it.

**Evidence:** `shield-apple/Shield/Map/MapScreen.swift:609`, `shield-apple/Shield/Map/MapScreen.swift:367`, `shield-apple/Shield/Map/MapScreen.swift:369`.

**Done when:** the owner has approved a mock-up, every tab keeps its own `NavigationStack`, the sheet and the map's controls stay clear of the bar at the largest text size, and `DESIGN.md` no longer says "not built yet".

### UIX-025 · Weaken the fade of stale and resolved markers until they reach 3:1 · S

**All platforms.** The owner decided on 2027-01-02 (ADR 47): the fade gets weaker. At 45% these markers compute to 1.9 to 2.9:1 against the map. By the severity colours alone, 3:1 needs about 46% for moderate, 54% for severe, 56% for minor and 64% for extreme, before the desaturation. Rule: Contrast. Severity: blocks use or access.

**Evidence:** `design/tokens.json:245`.

**Done when:** every severity, faded and desaturated, is at least 3:1 against `canvas` on all three platforms, `contrastPairs` or a marker test checks it, and the clock and check badges still tell old from current at a glance.


## 9. Verification

- **Backend:** `make test` covers adapter fixture tests, severity table tests, sqlc/store tests against PostGIS (`TEST_DATABASE_URL`), the SSE hub test and the routes ⊆ spec test. `make lint` + `sqlc diff` clean.
- **Local E2E:** `docker run postgis/postgis:18-3.6`, `shield migrate`, `shield seed-countries`, then `shield worker` with source URLs pointed at fixture stub servers. `curl '/v1/events?country=PT&type=wildfire'` returns the expected GeoJSON with countries assigned. `curl -N /v1/stream` receives an event after a fixture changes.
- **Cluster:** all 3 Argo apps Healthy. `kubectl -n horus logs deploy/shield-worker` shows each source polled. `/v1/sources` has `last_success_at` within one interval. Series appear in Grafana Cloud. A backup CronJob dry run uploads to the Storage Box. Restore drill 2026-12-16: a fresh `pg_dump -Fc` (the backup's own command) restored with `pg_restore --exit-on-error` into a scratch PostgreSQL 18 + PostGIS 3.6 server, and all 63 tables had the same row counts as production (goose version 21). The nightly file on the Storage Box is a valid age file for the backup key. Still unproven: that the offline age private key decrypts it. Only the owner holds that key, so the owner runs `age -d` on one nightly file once.
- **Apple:** `fastlane test` green. Simulator + macOS run against the prod API: clusters render, filters narrow results, country summary matches the API, detail links out. `fastlane beta` reaches TestFlight for both platforms.
- **Licensing:** the attribution screen lists every active source and its terms before the external TestFlight.

## Local-first development (decided 2026-11-16)

No public API host until the TestFlight build is ready to test (or the day before MVP). Until then:
- Backend runs locally: `make db-up && make migrate && make run` / `make worker`.
- The Apple app's Debug config points at `http://localhost:8080` (simulator, macOS). A physical device uses the Mac's LAN IP via a `Secrets.xcconfig` override. Debug needs an ATS exception for local HTTP; Release does not.
- The hostname is chosen at S3.9a, and Beta/Release xcconfigs get it then. Done 2026-12-16: both point at `https://shield-api.facorreia.com`, live since 2026-12-13.

