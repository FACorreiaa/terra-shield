import type { Page } from "@playwright/test";

const HOUR_MS = 3_600_000;
const QUAKE = "6f1c2a7e-0000-4000-8000-0000000000d1";
/** On the live map only; its detail answers with the quake's record, which is all the test reads. */
const LATER = "6f1c2a7e-0000-4000-8000-0000000000d2";
const QUAKE_TITLE = "M 6.1 - Replayed";
const LIVE_TITLE = "M 4.0 - Only now";
const STATUS = /^Replay · \d{1,2} [A-Z][a-z]{2}, \d{2}:00 UTC$/u;

function hoursAgo(hours: number): string {
  return new Date(Date.now() - hours * HOUR_MS).toISOString();
}

function quake(id: string, title: string, extra: Record<string, unknown>): Record<string, unknown> {
  return {
    id,
    source: "usgs",
    type: "earthquake",
    kind: "observed",
    status: "active",
    title,
    severityProvisional: false,
    centroid: { latitude: 10, longitude: 10 },
    countries: [],
    observedAt: hoursAgo(80),
    updatedAt: hoursAgo(2),
    fetchedAt: hoursAgo(0),
    attrs: { mag: 6.1 },
    ...extra,
  };
}

interface Served {
  /** Each replay request's query. */
  asked: URLSearchParams[];
  /** Paths asked of the layers replay hides. */
  layers: string[];
  /** Shield's record begins then: an earlier frame is empty, and every frame says so. */
  recordSince: (begins: string) => void;
  /** What the next replay requests answer instead of a frame. */
  refuse: (answer: { status: number; code: string } | undefined) => void;
}

/** Now: the quake, moderate, and one more. Any past minute: the quake alone, when it was extreme. */
async function stub(page: Page): Promise<Served> {
  const asked: URLSearchParams[] = [];
  const layers: string[] = [];
  const state: { refusal: { status: number; code: string } | undefined; begins: string | undefined } = {
    refusal: undefined,
    begins: undefined,
  };
  const current = quake(QUAKE, QUAKE_TITLE, { severity: "moderate", sourceSeverity: "PAGER green" });
  const past = { ...current, severity: "extreme", sourceSeverity: "PAGER red", geometryCurrent: true };
  const other = quake(LATER, LIVE_TITLE, {
    severity: "minor",
    centroid: { latitude: 20, longitude: 30 },
  });
  const answer = { clusters: [], truncated: false, generatedAt: hoursAgo(0) };
  await page.route("**/v1/events?**", (route) => route.fulfill({ json: { ...answer, events: [current, other] } }));
  await page.route("**/v1/events/*", (route) =>
    route.fulfill({
      json: {
        ...current,
        geometry: { type: "Point", coordinates: [10, 10] },
        sourceInfo: {
          id: "usgs",
          name: "USGS",
          url: "https://usgs.example",
          license: "Public domain",
          attribution: "USGS",
          pollIntervalSeconds: 60,
          enabled: true,
        },
        revisions: [],
        related: [],
      },
    }),
  );
  await page.route("**/v1/replay?**", (route) => {
    const query = new URL(route.request().url()).searchParams;
    asked.push(query);
    const { refusal, begins } = state;
    const at = query.get("at") ?? "";
    const recorded = begins === undefined || new Date(at) >= new Date(begins);
    const record = begins === undefined ? {} : { recordedSince: begins };
    return refusal === undefined
      ? route.fulfill({ json: { ...answer, ...record, events: recorded ? [past] : [], asOf: at } })
      : route.fulfill({ status: refusal.status, json: { error: true, code: refusal.code, reason: "refused" } });
  });
  page.on("request", (request) => {
    const { pathname } = new URL(request.url());
    if (/\/v1\/(?:fires|aircraft)$/u.test(pathname)) {
      layers.push(pathname);
    }
  });
  return {
    asked,
    layers,
    recordSince: (begins) => {
      state.begins = begins;
    },
    refuse: (next) => {
      state.refusal = next;
    },
  };
}

export { HOUR_MS, LATER, LIVE_TITLE, QUAKE_TITLE, STATUS, stub };
