# Parity checklist: iPhone to Android

One row per iPhone behaviour, from the Swift code on 2026-12-24. Tick a row only when its check passes: `U` unit or integration test, `M` Maestro flow, `S` recorded side-by-side check with the iPhone app, `D` real device. **Ph** is the phase that delivers it. Add a row when you find a behaviour that is missing here; the Swift code decides.

Differences agreed on purpose are in the design's table, not here. File names are in `shield-apple/Shield/` or `shield-core/Sources/ShieldCore/`.

## Map and live data

| ☐ | Behaviour | iPhone source | Ph | How |
|---|---|---|---|---|
| ☐ | Opens on the world; dark map; no rotation or pitch | `MapScreen`, `HazardMapView` | 2 | S |
| ☑ | Events for the view load 350 ms after a pan and every 60 s | `LiveMapModel` | 2 | U |
| ☑ | Stream: resumes with `Last-Event-ID`; 45 s of silence is dead | `ServerSentEvents`, `LiveStream` | 1 | U |
| ☑ | Stream: connects again after 5–60 s with jitter, or after `Retry-After` | `LiveMapModel` | 2 | U |
| ☑ | `ready` and `reset` reload; patches in place only at zoom 6+ and untruncated; over 50 a second becomes one reload | `LiveMapModel` | 2 | U |
| ☐ | Markers: severity sets shape, size and colour; kind sets fill; extreme pulses | `HazardMarker`, `MarkerShape` | 2 | S |
| ☐ | Server clusters below zoom 6, ours from 6; hazards and conflicts apart; ash, resolved and selected never join | `HazardMapView`, `MapAnnotations` | 2 | U |
| ☐ | Collision order: aircraft, historic, bases, resolved, conflicts, hazards by severity; selected, extreme, ash and clusters always shown | `HazardMapView` | 2 | U |
| ☐ | A cluster opens the list of its events; conflict and replay clusters zoom | `ClusterAreaView`, `ClusterArea` | 2 | M |
| ☐ | Selected event: area, cyclone track and cone, also across ±180° | `EventAreaOverlay`, `CycloneForecast` | 2 | S |
| ☐ | Arrivals fade and scale in 0.4 s; severe and above show a 6 s toast | `NewEventToast` | 2 | S |
| ☐ | Stale sources and events are greyed | `Freshness`, `Source` | 2 | U |

## Chrome and sheet

| ☐ | Behaviour | iPhone source | Ph | How |
|---|---|---|---|---|
| ☐ | Capsule: live dot, ring while polling, age, offline and replay states, progress, Ask button | `MapScreen` | 2 | S |
| ☐ | Controls: Layers, Replay, World, Refresh; the Layers menu stays open while switching | `MapScreen` | 4 | M |
| ☐ | Sheet: measured peek, medium, large; never dismissed; map usable through medium | `MapSheet` | 2 | M |
| ☐ | A selection lifts peek to medium | `MapSheet` | 2 | U |
| ☐ | Search opens the sheet at large, and it goes back after | `MapSheet`, `MapScreen` | 3 | M |
| ☐ | Error, empty, truncated and coverage notices | `EmptyState`, `CoverageNotice` | 2 | U |
| ☐ | List: by severity, then recency; own sections for conflicts and ash; clustered events only counted | `EventList` | 2 | U |
| ☐ | Stat strip counts, and its cells filter | `StatStrip` | 3 | M |

## Detail, countries, filters, search

| ☐ | Behaviour | iPhone source | Ph | How |
|---|---|---|---|---|
| ☐ | Detail: both severities, times, figures, forecast table, map snippet, source, related, revisions, Gone and Stale | `EventDetailView`, `EventFacts` | 2 | S |
| ☐ | Share sends the source's address | `EventDetailView` | 2 | M |
| ☐ | Country: stats, type by severity matrix, coverage, 24 h changes, events; ignores map filters | `CountryView`, `CountryOverview` | 3 | S |
| ☐ | Filters: types, minimum severity, kinds, resolved, window, historic groups; live; removable chips; 6 s Undo | `FilterSheet`, `FilterChips`, `Filters` | 3 | M |
| ☐ | Filters and layers are remembered, flights excepted | `Filters` | 3 | U |
| ☐ | Search: countries, events in view, places | `MapSearch`, `Countries` | 3 | M |

## Layers and replay

| ☐ | Behaviour | iPhone source | Ph | How |
|---|---|---|---|---|
| ☐ | Every layer is off at first and has a legend | `MapScreen` | 4 | U |
| ☐ | Heat: density grid below zoom 6, dots from 6 | `DetectionOverlay`, `Detections` | 4 | S |
| ☐ | Flights: at most four 5° cells, else "zoom in"; every 60 s; stop in the background | `Flights`, `Aircraft` | 4 | U |
| ☐ | Conflicts: own snapshot and clusters | `MapScreen` | 4 | U |
| ☐ | Conflicts: deaths on the map and deaths without a place, never added together (ADR 46) | `ConflictDeaths`, `MapScreen` | 4 | U |
| ☐ | Ash: never clustered | `Ash` | 4 | U |
| ☐ | Bases: loaded once; a failure waits 60 s | `Bases` | 4 | U |
| ☐ | Historic: grid below zoom 8, then at most 1,000 chips and dots | `Historic` | 4 | U |
| ☐ | Front line: only while the server lists `viina`; 7-day slider, cells, day detail; hourly | `FrontLineViews`, `FrontLineModel` | 4 | S |
| ☐ | Replay: 24 h, 7 d, 90 d; hides flights, heat, conflicts, ash and front line | `ReplayBar`, `Replay` | 4 | M |

## Ask

| ☐ | Behaviour | iPhone source | Ph | How |
|---|---|---|---|---|
| ☐ | Consent before the first question, and again for a new provider | `AskPermission` | 6 | M |
| ☐ | Off or unknown hides the button; resting and unreachable show a notice | `AskController` | 6 | U |
| ☐ | Streams an answer; can be stopped; a turn is never retried | `AskModel`, `APIAskService` | 6 | U |
| ☐ | Citations open events; Ask can move the map, filters and layers | `AskCitations`, `AskContext+Map` | 6 | M |

## Settings and the rest

| ☐ | Behaviour | iPhone source | Ph | How |
|---|---|---|---|---|
| ☐ | Sources: health, licences, credits, terms, MeteoAlarm's disclaimer; pull to refresh | `SourcesView`, `SourceRow` | 7 | S |
| ☐ | Settings: local or UTC time, diagnostics switch, privacy and support links | `SettingsView` | 7 | M |
| ☐ | Three onboarding cards that can be skipped, shown once | `OnboardingView` | 7 | M |
| ☐ | Safety disclaimer at the top of Sources | `SourcesView`, `DisclaimerBanner` | 7 | S |
| ☐ | Crash reports and open counts only; one switch stops both; Debug sends nothing | `Telemetry` | 7 | U |
| ☐ | Spoken marker labels, announcements, focus moves | `HazardMapView` | 2 | D |
| ☐ | Large text and reduced motion | `Components/` | 8 | S |

## iPad sidebar layout

| ☐ | Behaviour | iPad source | Ph | How |
|---|---|---|---|---|
| ☐ | Sidebar: Monitor, Countries, Sources with a health dot, Settings | `Sidebar` | 5 | S |
| ☐ | Countries: active first, with a filter | `Sidebar` | 5 | U |
| ☐ | Detail and Ask in a side panel (320–380) that can be hidden | `MapScreen` | 5 | S |
| ☐ | A country Ask opened stacks in the panel; the sidebar keeps its own | `MapScreen` | 6 | M |
