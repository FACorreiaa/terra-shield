# Front line changes (Ukraine), web: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the web side of the opt-in "Front line changes (Ukraine)" layer: VIINA's daily control of populated places, the day's changes, a 7-day slider, a headline, and a detail view. The layer stays invisible until the server lists the `viina` source.

**Architecture:**
- One request returns the last 7 published days; a pure domain module turns it into words and per-place codes.
- One content-addressed shapes file is fetched once.
- Each shape carries a 7-character code for who held it and one for what changed, so moving the slider only swaps MapLibre filters, with no re-tiling and no download.
- The layer follows the flights layer's pattern: its own provider, context, map component, legend and switch.

**Tech stack:** React 19, TanStack Query, MapLibre GL 6, zod, Vitest + happy-dom, Playwright. Toolchain from `shield-app-web/apps/web`:
```
export PATH="$PWD/../../node_modules/.bin:$PWD/node_modules/.bin:$PATH" PLAYWRIGHT_BROWSERS_PATH=/Volumes/PortableSSD/ms-playwright
```

**Spec:** `docs/superpowers/specs/2026-12-17-front-line-changes-design.md` (approved by the owner 2026-12-19). Section numbers below (§6.2 etc.) refer to it.

All paths below are relative to `shield-app-web/apps/web/` unless they start with `docs/`.

## Global Constraints

- **Words:** only "changed hands", "to Russia", "to Ukraine", "contested", "now contested". Never "conquered", "captured", "liberated", "lost", "advance", "quiet", "no fighting".
- **Fixed line,** always visible while the layer is on: "Places, not exact front lines. About one day behind."
- **Headline:** "7 places changed hands" / "5 to Russia · 2 to Ukraine · 3 now contested · as of 15 Dec, VIINA".
  - With no changes: "No places changed hands · as of 15 Dec, VIINA".
  - It counts places only; area never appears in it.
- **Area,** only in the detail view: "≈ N km²", rounded to the nearest 10; "under 10 km²" below 10. It is always followed directly by this note: "Area is the land closest to each place that changed, not ground held. Rural places cover more land, so one village can count for tens of km²."
- **ODbL notice** on every view that shows the data: "Contains information from VIINA, which is made available here under the Open Database License (ODbL)", linked to `https://opendatacommons.org/licenses/odbl/1-0/`.
- **Stale legend:** "Front line changes · no current data" (agreed with Apple 2026-12-17).
- **No hex in components.** Colours come only from `tokens.gen.ts`: `frontHeld`, `frontContested`, `frontToRussia`, `frontToUkraine`, `frontNowContested`, and the place border. The hatch is drawn from tokens at runtime.
- **Never hand-edit** `tokens.gen.*`, `schema.gen.ts` or `routeTree.gen.ts`.
- **No network in tests.** Tests never call VIINA or GitHub. Playwright stubs `/v1/front-line*` and `/v1/sources`.
- **Hit targets** ≥ 44 px. Mobile first. No exclamation marks or emoji. New copy goes into VIEWS.md.
- **Not in:** alerts, event counts, the stat strip, Ask, MCP, saved regions, Replay.
- **Slices:**
  - One commit and one PR per slice, titled `web: … (front line F<n>)`.
  - Run `vp lint --deny-warnings` before every push.
  - Branch `web/front-line-f<n>` off `origin/main`.
  - Merging needs the owner's say-so in chat.

## Review Focus

1. **Published dates are dates, not instants.** "2026-12-15" must read "15 Dec" in every time zone, never "14 Dec" west of UTC. Vitest already runs in `America/St_Johns` (UTC−3:30, `vite.config.ts` `test.env.TZ`), so Task 1's test fails if the date is formatted in local time. The test also asserts that the offset is non-zero, so it can't pass vacuously.
2. **Short or empty weeks.**
   - In early January the week spans two files.
   - A fresh server may have only 1–3 days, or 0.
   - The slider shows only the days that exist.
   - With 0 days the legend reads "Front line changes · no data yet" and no headline appears.
   - Nothing throws. Tested in Tasks 1 and 4.
3. **Shapes fail while statuses load.** The headline and detail still work. The map draws nothing for the layer, and the legend shows "Front line changes didn't load" with Retry. If the shapes address changes between two weekly answers, the new file is fetched. Tested in Tasks 2 and 3.
4. **A bad row in the response.**
   - A place whose codes have the wrong length, or an unknown character, is dropped; it doesn't reject the whole answer.
   - A changed place missing from the shapes file is listed as "Unnamed place" without a map link.
   - Tested in Tasks 1 and 6.
5. **Replay starts while the detail is open.** The detail closes, the layer hides, and the switch goes with the other layers' switches. When Replay ends, the layer comes back on the same day. Tested in Task 3 (layer and switch) and Task 6 (open detail).
6. **A wrong device clock.** "VIINA has not published since …" must never appear just because the phone's clock runs ahead. `ageLine` takes the server's time (`useServerNow` from `src/lib/serverClock.ts`), never `new Date()`. Tested in Task 1 (pure input) and Task 3 (the legend passes `useServerNow()`).

---

## Before Task 1: coordination (no code)

- [ ] **Send the backend session (`shield-ai-agent-plan`) the proposed contract below.** Ask them to settle it in `backend/api/openapi.yaml` (they own it and regenerate `schema.gen.ts`). Also ask that `/v1/sources` lists `viina` with:
  - `license: "ODbL 1.0"`
  - `attribution:` the VIINA citation (spec §5)
  - `termsUrl:` the ODbL URL
  - `enabled: false` in production

  The existing `SourceRow` then shows the citation on Sources with no web change. If they change a name in the contract, Task 1's zod schema follows theirs.

```
GET /v1/front-line            → 200, Cache-Control: max-age=3600
{
  "attribution": { "notice": "Contains information from VIINA, …(ODbL)", "licenseUrl": "https://opendatacommons.org/licenses/odbl/1-0/",
                   "citation": "Zhukov, Yuri and Natalie Ayers (2023). …", "sourceUrl": "https://github.com/zhukovyuri/VIINA",
                   "namesCredit": "Place names: GeoNames (CC BY 4.0)" },   // optional: only if names come from GeoNames (spec §11)
  "shapes": "/v1/front-line/shapes/3f9a…c1.geojson",
  "days": [                                   // oldest → newest, 0..7 entries, published dates only.
                                              // The oldest day's changes are against the published day BEFORE the window,
                                              // so the server reads 8 days to send 7 (two files across a year boundary).
    { "date": "2026-12-15", "version": "…",
      "toRussia":     [ { "id": 703448, "agree": 4, "of": 5 } ],
      "toUkraine":    [ … ],
      "nowContested": [ … ],
      "areaKm2": { "toRussia": 41.3, "toUkraine": 12.0 } } ],
  "holds": { "703448": "UUUUUCR" }            // one char per day, aligned with days: R, C or U.
                                              // Only places not held by Ukraine on ≥1 day; absent = U every day.
}
GET /v1/front-line/shapes/{hash}.geojson → 200, Cache-Control: public, max-age=31536000, immutable
FeatureCollection; each Feature: id = geonameid (number), properties { "name": "Pokrovsk" }, simplified Polygon/MultiPolygon.
≤ 3 MB gzipped. Same id set as "holds".
```

- [ ] **Ask the design session (`aegis-terra-ui-design-docs`) for the tokens in spec §8.** They add them to `design/tokens.json` and regenerate. Task 3 waits for them; Tasks 1–2 don't.
- [ ] **Update spec §6.2 and §6.8** in the same PR as this plan (web session's calls, made while planning):
  - **Slider position:** the slider sits where the Replay bar sits, under the capsule on phones and at the bottom of the map on desktop. Replay and the layer are never shown together, so they share the slot.
  - **Replay:** while Replay is on, the layer's switch goes with the other layers' switches, as the rail already does (`features/map/useSwitches.ts`). There is no "Not shown in Replay" entry.

---

## Slice F1: words and data (no UI)

### Task 1: Domain module `frontLine.ts`

**Files:**
- Create: `src/domain/frontLine.ts`
- Test: `src/domain/frontLine.test.ts`
- Create: `src/domain/frontLine.fixture.ts` (a small real slice: 3 days, about 12 places, hand-copied from VIINA's 2026 file and `gn_UA_tess.geojson`; record the date and the source oid in a header comment)

**Interfaces:**
- Produces:
  - `type Hold = "R" | "C" | "U"`
  - `type Direction = "toRussia" | "toUkraine" | "nowContested"`
  - `interface ChangedPlace { id: number; agree: number; of: number }`
  - `interface FrontDay { date: string; version: string; changes: Record<Direction, readonly ChangedPlace[]>; areaKm2: { toRussia: number; toUkraine: number } }`
  - `interface FrontAttribution { notice: string; licenseUrl: string; citation: string; sourceUrl: string; namesCredit: string | undefined }`
  - `interface FrontWeek { days: readonly FrontDay[]; holds: ReadonlyMap<number, string>; shapesUrl: string; attribution: FrontAttribution }`
  - `parseFrontWeek(body: unknown): FrontWeek | undefined`. Zod; returns `undefined` only when the envelope is wrong. Bad `holds` entries are dropped one by one.
  - `holdOn(week: FrontWeek, id: number, day: number): Hold`
  - `changeCodes(week: FrontWeek, id: number): string`. One char per day: `R`, `U`, `C` or `-`.
  - `dayLabel(date: string): string`
  - `headline(day: FrontDay): { title: string; detail: string | undefined }`
  - `areaWords(km2: number): string | undefined`
  - `agreementWords(place: ChangedPlace): string`
  - `ageLine(week: FrontWeek, now: Date): string`
  - Constants `FRONT_FIXED_LINE`, `FRONT_AREA_NOTE`, `FRONT_SOURCE_LINE`, `FRONT_REVISION_NOTE`, `FRONT_LAYER_NAME = "Front line changes (Ukraine)"`

- [ ] **Step 1: Write the failing tests** in `src/domain/frontLine.test.ts`:

```ts
test("dayLabel reads the published date, whatever the zone", () => {
  // vite.config.ts runs every test in America/St_Johns (UTC−3:30): Review Focus 1
  expect(new Date(2026, 11, 15).getTimezoneOffset()).not.toBe(0);
  expect(dayLabel("2026-12-15")).toBe("15 Dec");
  expect(dayLabel("2027-01-01")).toBe("1 Jan");
});
test("headline counts places in both directions, contested apart", () => {
  expect(headline(day({ toRussia: 5, toUkraine: 2, nowContested: 3 }, "2026-12-15")))
    .toEqual({ title: "7 places changed hands", detail: "5 to Russia · 2 to Ukraine · 3 now contested · as of 15 Dec, VIINA" });
});
test("headline: one place is singular, zero parts are left out", () => {
  expect(headline(day({ toRussia: 1, toUkraine: 0, nowContested: 0 }, "2026-12-15")))
    .toEqual({ title: "1 place changed hands", detail: "1 to Russia · as of 15 Dec, VIINA" });
});
test("headline with no changes", () => {
  expect(headline(day({ toRussia: 0, toUkraine: 0, nowContested: 0 }, "2026-12-15")))
    .toEqual({ title: "No places changed hands · as of 15 Dec, VIINA", detail: undefined });
  expect(headline(day({ toRussia: 0, toUkraine: 0, nowContested: 2 }, "2026-12-15")))
    .toEqual({ title: "No places changed hands", detail: "2 now contested · as of 15 Dec, VIINA" });
});
test("areaWords rounds to 10 and never shows a bare small number", () => {
  expect(areaWords(0)).toBeUndefined();
  expect(areaWords(4.2)).toBe("under 10 km²");
  expect(areaWords(14.9)).toBe("≈ 10 km²");
  expect(areaWords(41.3)).toBe("≈ 40 km²");
  expect(areaWords(1234)).toBe("≈ 1,230 km²");
});
test("agreementWords", () => {
  expect(agreementWords({ id: 1, agree: 4, of: 5 })).toBe("4 of 5 sources");
  expect(agreementWords({ id: 1, agree: 1, of: 1 })).toBe("1 of 1 source");
});
test("parseFrontWeek drops a bad holds row, keeps the rest", () => {
  const week = parseFrontWeek({ ...fixtureBody, holds: { "1": "RRR", "2": "RR", "3": "RXR" } });
  expect([...week!.holds.keys()]).toEqual([1]);
});
test("parseFrontWeek rejects a wrong envelope", () => {
  expect(parseFrontWeek({ days: "nope" })).toBeUndefined();
});
test("parseFrontWeek accepts an empty week", () => {
  expect(parseFrontWeek({ ...fixtureBody, days: [], holds: {} })?.days).toEqual([]);
});
test("holdOn: a place not listed is Ukraine-held", () => {
  expect(holdOn(week, 999_999_999, 0)).toBe("U");
});
test("changeCodes marks each day's change", () => {
  // fixture place 703448 went U→C on day 1 and C→R on day 2
  expect(changeCodes(week, 703448)).toBe("-CR");
});
// callers pass useServerNow() (src/lib/serverClock.ts), never new Date()
test("ageLine: about a day behind, until the newest day is over 3 days old", () => {
  expect(ageLine(weekEnding("2026-12-15"), new Date("2026-12-18T23:00:00Z"))).toBe(FRONT_FIXED_LINE);
  expect(ageLine(weekEnding("2026-12-15"), new Date("2026-12-19T00:00:00Z")))
    .toBe("Places, not exact front lines. VIINA has not published since 15 Dec.");
});
test("no war words in any copy", () => {
  const all = [FRONT_FIXED_LINE, FRONT_AREA_NOTE, FRONT_SOURCE_LINE, FRONT_REVISION_NOTE].join(" ").toLowerCase();
  for (const word of ["conquer", "captur", "liberat", "lost", "advance", "quiet"]) expect(all).not.toContain(word);
});
```

  (`day(...)` and `weekEnding(...)` are small builders at the top of the test file.)

- [ ] **Step 2: Run the tests.** `vp test src/domain/frontLine.test.ts` should FAIL: the module is not found.
- [ ] **Step 3: Implement** `src/domain/frontLine.ts` with the signatures above.
  - `dayLabel` formats with `Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", timeZone: "UTC" })` on `${date}T00:00:00Z`.
  - `ageLine` compares UTC calendar dates: stale when `now`'s UTC date minus the newest date is more than 3 days.
  - Copy constants come verbatim from spec §6.2, §6.4 and §6.5.
- [ ] **Step 4: Run the tests.** `vp test src/domain/frontLine.test.ts` should PASS.

### Task 2: Data hook, provider and the server's switch

**Files:**
- Create:
  - `src/features/frontLine/frontApi.ts`
  - `src/features/frontLine/useFrontLine.ts`
  - `src/features/frontLine/frontLineContext.ts`
  - `src/features/frontLine/FrontLineProvider.tsx`
- Modify:
  - `src/features/map/mapPrefs.ts`: add `front: z.boolean().default(false)`, keeping version 1 (the default keeps old saves valid), plus `setFront(on: boolean)`.
  - `src/app/shell/MapProviders.tsx`: wrap the tree with `FrontLineProvider`, next to `FlightsProvider`.
- Test: `src/features/frontLine/useFrontLine.test.tsx`, `src/features/map/mapPrefs.test.ts` (add cases)

**Interfaces:**
- Consumes:
  - from Task 1: `parseFrontWeek`, `FrontWeek`
  - `apiUrl` from `src/lib/api/base.ts`
  - `listed` from `src/domain/sources.ts`
  - `useReplay` from `src/features/replay/replayContext.ts`
- Produces:
  - `FRONT_PATH = "/v1/front-line"`. One constant, so the backend's final path is a one-line change.
  - `fetchFrontWeek(signal): Promise<FrontWeek>`
  - `fetchShapes(url, signal): Promise<FeatureCollection>`
  - `interface FrontLine`, with these fields:
    - `available: boolean`: the server lists `viina`
    - `shown: boolean`: available, wanted, and not replaying
    - `toggle(): void`
    - `week: FrontWeek | undefined`
    - `shapes: FeatureCollection | undefined`
    - `failed: boolean`
    - `retry(): void`
    - `day: number`: index into `week.days`; defaults to the newest
    - `setDay(i: number): void`
  - `useFrontLine(): FrontLine`, through the context; it throws without a provider, like `useFlightsLayer`.

- [ ] **Step 1: Write the failing tests:**
  - `"hidden when the server doesn't list viina"`: `available` and `shown` are false, and no request goes to `/v1/front-line`.
  - `"fetches the week, then the shapes, once the layer is on"`
  - `"a new shapes address fetches the new file"`
  - `"shapes failing still gives the week, failed is true"`
  - `"day defaults to the newest and follows a new week"`
  - `"replay hides it and keeps the chosen day"`
  - In mapPrefs: `"an old v1 save without front still loads its projection"`.

  Use the stub-fetch pattern from `src/features/flights/useFlights.test.tsx`.
- [ ] **Step 2: Run** `vp test src/features/frontLine src/features/map/mapPrefs.test.ts`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - Week query: key `["front-line"]`, `staleTime` 1 h, `refetchInterval` 1 h, enabled only while `shown`.
  - Shapes query: key `["front-line-shapes", url]`, `staleTime: Infinity`, `gcTime: Infinity`.
  - `wanted` is read from `mapPrefs().front`. The saved choice means a person who follows this daily keeps it on.
  - **My call:** unlike flights, the layer stays on across visits, because it asks nothing of a rate-limited feed.
- [ ] **Step 4: Run.** Expected: PASS.
- [ ] **Step 5: Gate and PR.**
  - Run `(cd ../.. && vp check --fix && vp lint --deny-warnings) && vp test && vp build`.
  - Commit with "web: front line changes, words and data (front line F1)".
  - Push and open the PR; the body lists the spec sections covered.

---

## Slice F2: the map (waits on the design session's tokens)

### Task 3: Layer, hatch, switch, legend

**Files:**
- Create:
  - `src/features/frontLine/frontLayer.ts`
  - `src/features/frontLine/FrontOnMap.tsx`
  - `src/features/frontLine/FrontLegend.tsx`
- Modify:
  - `src/features/map/useSwitches.ts`: a switch with id `"front"`, label `FRONT_LAYER_NAME`, icon `LandPlot`, and `ACCENT_PRESSED`, listed first among the layers. It appears only when `available`. Replay already removes it.
  - `src/features/map/overlayLayers.tsx`: render `<FrontOnMap>`.
  - `src/app/shell/MapNotices.tsx`: render `<FrontLegend>` while `shown`.
- Test:
  - `src/features/frontLine/frontLayer.test.ts`
  - `e2e/frontLine.spec.ts`
  - `e2e/frontLineStubs.ts`, with routes for `/v1/sources` (viina listed), `/v1/front-line` and the shapes, built from Task 1's fixture

**Interfaces:**
- Consumes:
  - `FrontWeek`, `holdOn` and `changeCodes` from Task 1
  - `useFrontLine` from Task 2
  - `colorTokens` from `src/design/tokens.gen.ts`
  - `SELECTION_LAYER` and `EVENTS_LAYER` from `src/features/map/eventLayer.ts`
- Produces:
  - `FRONT_SOURCE`
  - `FRONT_CLICK_LAYERS: readonly string[]`
  - `frontFeatures(week: FrontWeek, shapes: FeatureCollection): FeatureCollection`. Each feature's properties are `{ id, name, h: string, c: string }`.
  - `frontLayers(): LayerSpecification[]`
  - `frontFilters(day: number): Record<string, FilterSpecification>`, keyed by layer id
  - `hatchImage(color: string, ratio: number): ImageData`
  - `changedPlaceAt(map, point): number | undefined`

- [ ] **Step 1: Write the failing unit tests:**
  - `"frontFeatures joins codes to shapes and drops shapes with no codes"`
  - `"frontFilters(d) picks character d of h and c"`. Assert that the held layer's filter equals `["==", ["slice", ["get", "h"], d, d + 1], "R"]`.
  - `"layers draw under the hazards' selection ring"`
  - `"no layer paint holds a hex literal"`. Scan `JSON.stringify(frontLayers())` with `/#[0-9a-f]{3,8}/i` and expect no match; colours come from `colorTokens`.
  - `"border line only where held, contested or changed that day"`

  **Layers, bottom to top** (spec §6.2):
  - `front-held` fill
  - `front-contested` fill with `fill-pattern: "front-hatch"`
  - `front-changed` fill: `match` on the day's `c` → `frontToRussia` / `frontToUkraine`
  - `front-border` line, thin, place-border token
  - `front-outline` line, 2 px: `match` on `c` → `R`/`U`/`C`, using the three change tokens
- [ ] **Step 2: Write the failing e2e tests** in `e2e/frontLine.spec.ts`:
  - `"no switch while the server doesn't list viina"`
  - `"switch on: legend shows the fixed line"`. Expect the text "Places, not exact front lines. About one day behind." and "Contains information from VIINA".
  - `"shapes 500: legend says it didn't load, Retry refetches"`
  - `"replay hides the layer and its switch, and it comes back on the same day"` (Review Focus 5)
  - `"switch has a 44 px hit target"`
- [ ] **Step 3: Run** `vp test src/features/frontLine` and `vp build && E2E_PORT=4187 vp exec playwright test e2e/frontLine.spec.ts`. Expected: FAIL.
- [ ] **Step 4: Implement.**
  - `FrontOnMap` adds the source once per style epoch, as `FlightsOnMap.addLayers` does: under the first hazard layer that exists.
  - It sets `setFilter` on each layer when `day` changes, and never calls `setData`, which happens only when the week or the shapes change.
  - `hatchImage` draws diagonal stripes 2 px wide every 6 px in `frontContested` onto an `OffscreenCanvas`, falling back to a canvas. It is added with `pixelRatio`.
  - `FrontLegend` shows, in order:
    1. the swatches "Held by Russia", "Contested", "Changed to Russia", "Changed to Ukraine", "Now contested";
    2. `ageLine`;
    3. the ODbL notice link.

    It falls back the way the other legends do:
    - nothing loaded yet: "Front line changes · no data yet"
    - stale in `/v1/sources`: "Front line changes · no current data"
    - failed: "Front line changes didn't load" plus a Retry button
- [ ] **Step 5: Run.** Expected: PASS.

### Task 4: Day slider

**Files:**
- Create: `src/features/frontLine/DaySlider.tsx`
- Modify:
  - `src/app/shell/PhoneParts.tsx`: render `<DaySlider compact={compact} />` in `PhoneTopStack`, in the Replay bar's slot (the two are never both shown).
  - `src/app/shell/DesktopReplay.tsx`: render `<DaySlider />` in the same slot.
  - `src/app/shell/usePhoneInsets.ts` and `src/app/shell/DesktopChrome.tsx`: reserve the slider's height as they do `REPLAY_BAR_HEIGHT`.
- Test: `src/features/frontLine/DaySlider.test.tsx`, plus a case in `e2e/frontLine.spec.ts`

**Interfaces:**
- Consumes: `useFrontLine().{week, day, setDay, shown}` and `dayLabel`
- Produces: `DaySlider({ compact?: boolean })`, plus `DAY_SLIDER_HEIGHT` and `DAY_SLIDER_COMPACT_HEIGHT`

- [ ] **Step 1: Write the failing tests:**
  - `"one stop per published day, newest selected, labelled 'Day 15 Dec'"`. The slider is a native `<input type="range">` with `aria-valuetext="15 Dec"`. The visible labels are the first and last day.
  - `"arrow keys step days; Home/End go to oldest/newest"`
  - `"hidden with fewer than 2 days"`: with 1 day there is nothing to step.
  - `"three days spanning new year step 30 Dec, 31 Dec, 1 Jan"` (Review Focus 2)
  - e2e `"moving the slider changes the headline's date and makes no new request"`. Count the `/v1/front-line*` requests.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement** it from `ReplayBar`'s `Scrubber` patterns, using the same material classes and focus ring.
- [ ] **Step 4: Run.** Expected: PASS.
- [ ] **Step 5: Gate and PR.**
  - Run the full gate, then `vp build && E2E_PORT=4187 vp exec playwright test`.
  - Take screenshots at 375×568, 390×844 and 1280×800.
  - Commit "web: front line changes, map layer and day slider (front line F2)", then push and open the PR, with the screenshots in its body for the owner's verdict.

---

## Slice F3: headline, detail, docs

### Task 5: Headline row and desktop card

**Files:**
- Create: `src/features/frontLine/FrontHeadline.tsx`
- Modify:
  - `src/app/shell/PhoneParts.tsx`: in `SheetStrip`, a second row `<FrontHeadline />` while `shown`
  - **Deviation from spec §6.3, flagged to the owner 2026-12-19:**
    - `SheetStrip` shows only from half height up. At peek the sheet keeps its one compact line, which is not replaced, because §6.3 says the headline replaces nothing.
    - So on a phone at peek, the headline is hidden, and the legend with the fixed line stays on the map (`MapNotices`, Task 3).
    - From half height up, the headline row sits in the sheet.
  - `src/app/shell/MonitorHud.tsx`: a card with the same styling as the Summary section, `aria-label="Front line changes"`, directly under it, while `shown`
- Test: `src/features/frontLine/FrontHeadline.test.tsx`

**Interfaces:**
- Consumes: `headline` (Task 1) and `useFrontLine` (Task 2)
- Produces:
  - `FrontHeadline({ onOpen }: { onOpen: () => void })`, which is a `<button>` at least 44 px high
  - `openFront(date: string)` (Task 6)

- [ ] **Step 1: Write the failing tests:**
  - `"shows title and detail for the chosen day"`
  - `"no days: renders nothing"`
  - `"press opens the detail"`
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run.** Expected: PASS.

### Task 6: Detail view, map click, centring

**Files:**
- Create: `src/features/frontLine/FrontDetail.tsx`
- Modify:
  - `src/app/shell/useSelection.ts`: add `frontDate: string | undefined` and `openFront(date: string): void`. Opening it clears the event and the aircraft; selecting either of those clears it. `inspecting` becomes true when it is set.
  - `src/app/shell/liveMapContext.ts`: expose both.
  - `src/app/shell/SelectedDetail.tsx`: render `<FrontDetail>` when `frontDate` is set.
  - `src/features/frontLine/FrontOnMap.tsx`: a click on a changed place calls `openFront(day.date)`. A hazard marker under the click wins, as with `aircraftAt`.
  - `src/features/frontLine/FrontLineProvider.tsx`: when Replay starts, clear `frontDate` (Review Focus 5).
- Test: `src/features/frontLine/FrontDetail.test.tsx` and `e2e/frontLine.spec.ts`

**Interfaces:**
- Consumes:
  - from Task 1: `areaWords`, `agreementWords`, `dayLabel` and the copy constants
  - `fitBox` from `src/features/map/fitBox.ts`, for centring
- Produces: `FrontDetail({ date, onClose })`

- [ ] **Step 1: Write the failing tests:**
  - `"title is 'Changed hands, 15 Dec'"`
  - `"groups with counts: 'To Russia · 5', 'To Ukraine · 2', 'Now contested · 3', and an empty group is left out"`
  - `"each row: name then '4 of 5 sources'"`
  - `"rough area rows, then the area note directly under them"`. Assert that the note is the next sibling of the last area row.
  - `"no area rows when both directions are 0, and no note either"`
  - `"revision note, ODbL notice link, VIINA link present"`
  - `"names credit shown only when the answer carries one"`
  - `"place missing from shapes: 'Unnamed place', row not a button"` (Review Focus 4)
  - `"place row press centres the map on that shape"`
  - e2e `"press a changed place opens the detail in the inspector (1280) and the sheet (390)"`
  - e2e `"replay while the detail is open closes it"`
  - e2e axe check on the open detail, with 0 serious or critical violations
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement**, following `features/flights/AircraftDetail.tsx` for the structure and close button.
- [ ] **Step 4: Run.** Expected: PASS.

### Task 7: Docs and the slice gate

**Files:**
- Modify:
  - `VIEWS.md`, with new rows for every string in the Global Constraints and Tasks 3–6, and the web layout
  - `DESIGN.md` §9 (layer order: front line under the hazards) and §10, with the layer's states
  - `shield-app-web/docs/LAUNCH.md`: one line saying the layer is off in production until VIINA's answer

- [ ] **Step 1: Write the docs.** Copy is quoted exactly as shipped.
- [ ] **Step 2: Run the full gate.**
  - `(cd ../.. && vp check --fix && vp lint --deny-warnings) && vp test && vp build && E2E_PORT=4187 vp exec playwright test`
  - Expected: everything green.
- [ ] **Step 3: Check it locally against the backend's real endpoint** on a local API (not production), with `viina` enabled locally only. Take screenshots at 390 and 1280 of the headline, the slider, the detail, the stale state and the failed state.
- [ ] **Step 4: Commit, push and open the PR.** Commit "web: front line changes, headline and detail (front line F3)". The PR body names the owner checks:
  - the colours on a real iPhone
  - the word list
- [ ] **Step 5: Tell the Apple session** the PR number and the strings and behaviour to copy.

## After the slices

- The layer stays invisible in production until the backend enables `viina` on VIINA's yes. No web release is needed then.
