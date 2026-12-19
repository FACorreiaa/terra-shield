# Front line changes (Ukraine): design

Status: approved by the owner, 2026-12-19 (drafted 2026-12-17). Three edits made while planning (6.2 slider place, 6.3 phone at peek, 6.8 Replay) wait for the owner's check. Written by the web session from the owner's choices in conversation on 2026-12-16 and 2026-12-17, and the backend session's source research (BACKLOG, war-front idea, #164).

## 1. Intent

Someone the owner knows follows the war on TV maps (CNN Portugal) and asked for "área conquistada hoje / área perdida": what changed on the front, day by day, as an infographic, with an honest delay. The owner wants that in Aegis Terra now. The owner decided on 2026-12-17 to plan and build it even though the strangers count is 0, which is an exception to the "10 strangers first" rule.

The point is a calm, honest daily answer to "what moved yesterday?", in the same voice as the rest of the app: it names its source, it says how old the data is, and it doesn't claim more precision than the data has.

## 2. Goals

- An opt-in map layer, **"Front line changes (Ukraine)"**, that shows:
  - who held each populated place on a chosen day (Russia, contested, or Ukraine, which is left unshaded);
  - which places changed on that day, highlighted;
  - a 7-day slider to step through the last seven published days.
- A one-line daily headline in the bottom sheet (desktop: in a card at the top left).
- A detail view: the changed places by direction, how many sources agree for each, a rough area with a note on how it's made, and the licence notice.
- The same feature on web, iPhone/iPad and Mac. Web is built first; Apple copies it.

## 3. Non-goals

- No front lines. No drawn line, no smoothing, no merged areas. Each populated place keeps its own shape.
- No country other than Ukraine. No licensed data exists elsewhere today (Sudan, Myanmar: checked 2026-12-16).
- No to-the-minute data. VIINA publishes about once a day.
- Not in alerts, not in event counts, not in the stat strip, not in Ask or MCP (v1), not in saved regions.
- Not part of Replay (see 6.8).
- No military detail: units, attacks, casualties.

## 4. Anti-goals: what would make this a failure even if it works

- A map that reads as an authoritative front line or as news "as it happens".
- A km² number in the headline, or any area figure without its note.
- War words that take sides or overclaim: "conquered", "captured", "liberated", "lost", "advance". Only "changed hands", "to Russia", "to Ukraine", "contested".
- Showing data publicly before VIINA confirms the licence (see 5).
- Colours that look like hazard severity, so that a change reads as a "severe" alert.

## 5. Constraints

- **Licence: ODbL 1.0** (VIINA 2.0, Yuri Zhukov and Natalie Ayers, Georgetown University). Owed on every view that shows the data: "Contains information from VIINA, which is made available here under the Open Database License (ODbL)", with a link to the licence. VIINA's README says its own "How to Cite" text overrides the ODbL's citation rules: "Zhukov, Yuri and Natalie Ayers (2023). VIINA 2.0: Violent Incident Information from News Articles on the 2022 Russian Invasion of Ukraine. Washington, DC: Georgetown University." It goes on the Sources screen and in the detail view's link. Any derived database we publish must also be ODbL (share-alike). The daily changes our API serves are such a derived database, so the API response carries the ODbL notice and licence link too.
- **Licence question for VIINA.** VIINA's `status` is a majority vote over columns taken from Wikipedia maps, DeepStateMap, ISW and UAControlMap. DeepStateMap's licence forbids copies that match its objects. **Owner decision (2026-12-17): ask VIINA in writing now, build in parallel, and keep the layer switched off in production until VIINA says yes.** The draft letter is `~/Documents/Shield/permission-requests/07-viina.md` (outside the repo; the owner sends it).
- **Switch-on without app releases.** Production must be able to turn the layer on and off from the server alone. Clients show the Layers entry only when the server says the source is enabled, so Apple needs no new release on the day VIINA answers.
- **Data access.** VIINA's files are in Git LFS. Checked 2026-12-17:
  - `Data/control_latest_2026.zip` is about 36 MB and holds the whole year, one row per place per day. The raw URL returns only the LFS pointer.
  - The LFS batch API (`https://github.com/zhukovyuri/VIINA.git/info/lfs/objects/batch`) returns a working download link.
  - `Data/gn_UA_tess.geojson` is 31.7 MB, 33,141 places, keyed by `geonameid`.
  - Downloads count against VIINA's own LFS bandwidth. Fetch only when the file has changed (compare the LFS oid in the pointer first), at most a few times a day.
- **Year rollover.** Each year has its own file. In the first days of January the 7-day window spans two files.
- **Copy rules from DESIGN apply:** no exclamation marks or emoji, copy recorded in VIEWS, the disclaimer stays.
- **Tests never call VIINA or GitHub.** Fixtures are small real slices of the files.
- **Hit targets ≥ 44 px, mobile first.**

## 6. Owner decisions, as made

### 6.1 Headline: places, area only in the detail (owner chose C, 2026-12-16)

The headline counts places, never area:

> **7 places changed hands**
> 5 to Russia · 2 to Ukraine · 3 now contested · as of 15 Dec, VIINA

The area is shown only in the detail view, rounded and marked as an estimate, always with its note (6.5).

### 6.2 Map: who holds what, plus the day's changes, plus a 7-day slider (owner chose C, 2026-12-17)

- Places held by Russia on the chosen day: faint fill. This includes places held since before 2022 (Crimea, parts of Donetsk and Luhansk), shaded the same way. The legend says "Held by Russia": control on that day, not a claim about whose land it is. *(Owner chose this, 2026-12-17.)*
- Contested places: hatched.
- Places held by Ukraine: no fill.
- Places that changed on the chosen day: bright fill and outline, one colour for "to Russia" and one for "to Ukraine". A place that became contested is drawn hatched with a bright outline in a third, neutral colour that points to neither side. *(Web session's call.)*
- Every shape keeps its own thin border, so neighbouring places never merge into one area with a smooth edge. *(Web session's call; follows the first anti-goal.)*
- The 7-day slider, shown only while the layer is on, sits in the Replay bar's place: under the status capsule (phone) or at the bottom of the map (desktop). Replay and this layer are never shown together, so they share the slot. *(Edit while planning, 2026-12-19, waiting for the owner's check.)* It steps over the last seven days that VIINA published, not calendar days. The newest day is selected by default.
- A line always visible with the layer: **"Places, not exact front lines. About one day behind."**

### 6.3 Layout: headline in the bottom sheet (owner chose A, 2026-12-17)

- Phone: the headline replaces nothing. It goes in the sheet's strip area as its own row while the layer is on, with the legend and the line from 6.2 under it. The mockup was shown to the owner on 2026-12-17. *Edit while planning, 2026-12-19, waiting for the owner's check:* the sheet's strip shows only from half height up, and at peek the sheet keeps its one compact line. So at peek the headline is hidden and the legend with the fixed line stays on the map, as the other layers' legends do; from half height up, the headline row sits in the sheet.
- Desktop: the same text in a small card under the stat card, top left.
- Tapping the headline, or a changed place on the map, opens the detail view (6.4) in the sheet (phone) or the inspector (desktop).

### 6.4 Detail view

- Title: "Changed hands, 15 Dec".
- Source line: "Daily control estimates by place, from VIINA (Georgetown University), which combines Wikipedia, DeepStateMap, ISW and UAControlMap maps with its own news reports. About one day behind. Places, not exact front lines."
- Groups, each with a count in its heading: "To Russia · 5", "To Ukraine · 2", "Now contested · 3". Each row: place name, then agreement, for example "4 of 5 sources".
- "Rough area": "To Russia ≈ 40 km²", "To Ukraine ≈ 12 km²", then the note (6.5).
- A short revision note: "VIINA's sources sometimes correct earlier days, so a change can be a correction rather than a move on the ground."
- The ODbL notice with its link, and a link to VIINA's page.
- Tapping a place row centres the map on that place.

### 6.5 Area estimate

- Area = the sum of the geodesic areas of the shapes of the places that changed in that direction on that day. Computed by the backend (PostGIS is already in use).
- Shown as "≈ N km²", rounded to the nearest 10 km². Below 10 it reads "under 10 km²".
- The note, always directly under it: **"Area is the land closest to each place that changed, not ground held. Rural places cover more land, so one village can count for tens of km²."**

### 6.6 Timing: ask now, build in parallel (owner chose B, 2026-12-17)

See 5. Until VIINA answers yes, the server keeps the source disabled in production. It may be enabled in local development and in the beta site's API only if the beta API is not public. **Today the beta site uses the production API, so in practice: local development only.**

### 6.7 How it's built: shapes once, statuses daily (owner chose A, 2026-12-17)

- **Backend (backend session owns):**
  - A new source, `viina`, polled a few times a day. It skips the download when the LFS oid hasn't changed.
  - It stores each place's status per day (`status` plus the per-source columns needed for the agreement count) and VIINA's release version.
  - It derives, per day, the changed places and their direction, the agreement count and the area per direction.
  - It stores the shapes (simplified) and their names.
  - A new ADR and a `docs/sources-licensing.md` entry.
- **API (shape for the backend to settle; this is the contract the clients need):**
  - One request returns the last 7 published days: for each day, its date and VIINA version; per place, its status on each day; the changed place ids by direction; the agreement counts for changed places; the area per direction; plus the attribution text and the shapes file's address.
  - The shapes come from a separate, content-addressed address, cached for good. The day list says which shapes file goes with it, so clients refetch only when it changes.
  - The shapes file holds only places that are not held by Ukraine on at least one of the 7 days (that covers every changed place, all held and contested places, and nothing else). Budget: **at most 3 MB gzipped**, loaded only when the layer is turned on.
- **Clients:** colour the shapes from the day's statuses, so moving the slider changes only colours, with no new download.

### 6.8 Replay

Not part of Replay. While Replay is on, the layer is hidden and its switch goes with the other layers' switches, as the map's controls already do for flights, conflicts, ash and heat. Its own slider covers the past week. *(Web session's call; the owner can overrule. Edit while planning, 2026-12-19, waiting for the owner's check: there is no "Not shown in Replay" entry, because the controls have no place for one.)*

## 7. Definitions

- **Day:** a date VIINA published a row for. "Previous day" means the previous published date, not the previous calendar day.
- **Changed hands:** `status` was UA or CONTESTED and became RU ("to Russia"), or was RU or CONTESTED and became UA ("to Ukraine"). "7 places changed hands" counts both directions.
- **Now contested:** `status` was UA or RU and became CONTESTED. Counted separately from "changed hands".
- **Agreement:** the number of per-source columns that day whose value equals `status`, out of the number of sources that have a value that day. For example "4 of 5 sources", or "3 of 4 sources" on a day with one source missing.
- **Agreement sources:** VIINA has five per-source columns: Wikipedia maps, Wikipedia maps checked against VIINA's own news reports, DeepStateMap, ISW and UAControlMap. So the count is out of 5, or fewer on days a source is missing.
- **Corrections:** each new VIINA file replaces earlier values. The whole 7-day window, headline counts and areas included, is recomputed from the newest file, so the app always shows VIINA's current view of each day, never a superseded one. The detail view's revision note (6.4) covers this. *(Web session's call.)*
- **Data age:** a poll that finds an unchanged file still counts as a success, so the usual stale rule never fires if VIINA stops publishing. The backend therefore also marks `viina` stale when its newest published day is more than 3 days old. Then the legend reads "Front line changes · no current data", and the always-visible line reads "VIINA has not published since 12 Dec." instead of "About one day behind." *(Web session's call; the backend chooses how to compute it.)*
- **Stale:** when `GET /v1/sources` marks `viina` stale (the server's rule: last success older than 3 poll intervals), the legend reads "Front line changes · no current data", the wording agreed with Apple on 2026-12-17 for every scheduled layer. The headline keeps its "as of" date, so the age is always visible.
- **No changes on a day:** headline "No places changed hands · as of 15 Dec, VIINA". Never "quiet" or "no fighting".

## 8. Colours and look

The design session adds tokens: `frontHeld`, `frontContested` (hatch), `frontToRussia`, `frontToUkraine`, `frontNowContested` (the neutral outline), plus the thin place border. They must be distinct from the severity palette and from the conflicts layer, and pass contrast on the dark basemap. The colours in the mockup were placeholders. The hatch pattern is generated from tokens at runtime, like the marker images. No hex values in components.

## 9. Ownership and order

1. **Owner:** send the VIINA letter (draft ready).
2. **Backend session:** source, tables, API, ADR, licensing entry, server switch. Production stays off.
3. **Design session:** the four tokens.
4. **Web session:** layer, slider, sheet headline, desktop card, detail view, Layers entry, DESIGN and VIEWS updates. Built against fixtures and a local API.
5. **Apple session:** the same on iPhone, iPad and Mac, from the web build and this document.
6. **On VIINA's yes:** the backend turns the source on in production. If the answer is no, or conditional, the owner decides what happens next.

## 10. Approaches considered

**Rendering (owner chose A):**
- **A. Shapes once, statuses daily.** Chosen: it keeps each place's own shape (places, not lines), the slider is instant, and the daily download is a few KB. The cost is status-to-shape matching in two clients.
- **B. Server sends merged areas for each day.** Rejected: heavy downloads times seven, and merged areas draw smooth edges that look like a front line, which breaks the anti-goal.
- **Vector tiles rebuilt nightly.** Rejected: new tooling and a new pipeline for one layer.

**Headline (owner chose C):** places only (A) was too far from what the person asked for; area in the headline (B) misleads. Places in the headline with area in the detail (C) gives both, with the area kept honest.

**Map (owner chose C):** changes only (A) has no context; held areas plus changes (B) with a 7-day slider (C) is the CNN-style picture.

**Layout (owner chose A):** the sheet (A) keeps the map clear on phones and follows the existing events strip; a floating card (B) covers the map.

**Timing (owner chose B):** ask first (A) could stall for weeks; ship without asking (C) risks taking down a public layer.

## 11. Left to the builders

- Table design, polling interval within "a few times a day", the endpoint's path and exact JSON, geometry simplification tolerance (within the 3 MB budget), and the name of the server switch.
- Where place names come from. If `gn_UA_tess.geojson` doesn't carry names, GeoNames is CC BY 4.0 and needs its own credit in the detail view and on Sources.
- Exact slider control, labels and keyboard behaviour, following the Replay bar's patterns.
- How the Sources screen lists `viina` (same pattern as other sources; licence "ODbL 1.0").

## 12. Risks

- **VIINA says no, or attaches conditions.** The build is lost or reshaped. Accepted by the owner (6.6).
- **One academic repository.** If VIINA stops, the layer goes stale and says so (7, Data age).
- **Corrections read as moves.** Mitigated by the revision note (6.4) and the "changed hands" wording.
- **Contested places swing day to day.** Visible as noise in the headline. Accepted; agreement counts help readers judge.
- **Git LFS bandwidth.** Mitigated by the oid check (5).
