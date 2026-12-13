import type { Locator, Page, Route } from "@playwright/test";

/** Ask's server, stubbed: `/v1/agent`, a turn's stream, the delete, and one earthquake on the map. */

const QUAKE = "6f1c2a7e-0000-4000-8000-0000000000f1";
const QUAKE_TITLE = "M 6.1 - 38 km W of Coquimbo, Chile";
const CONVERSATION = "7a2b3c4d-0000-4000-8000-0000000000f2";
const DISCLAIMER = "Ask explains official sources; it does not replace them. Follow your local authorities.";

const quake = {
  id: QUAKE,
  source: "usgs",
  type: "earthquake",
  kind: "observed",
  status: "active",
  severity: "severe",
  sourceSeverity: "M 6.1 mww",
  title: QUAKE_TITLE,
  centroid: { latitude: -30.2, longitude: -71.6 },
  countries: [{ iso2: "CL", relation: "nearby", distanceKm: 38 }],
  observedAt: new Date(Date.now() - 300_000).toISOString(),
  updatedAt: new Date(Date.now() - 300_000).toISOString(),
  fetchedAt: new Date().toISOString(),
  attrs: {},
};

const info = {
  providers: [{ id: "anthropic", model: "claude-haiku-5-5", label: "Claude" }],
  defaultProvider: "anthropic",
  limits: { messageChars: 2000, turnsPerHour: 20, turnsPerDay: 60, maxSteps: 8, turnSeconds: 90, retentionHours: 24 },
  disclaimer: DISCLAIMER,
};

/** A whole turn as the server streams it: named events, one JSON data line each, a heartbeat between. */
function stream(events: readonly [string, unknown][]): string {
  return events.map(([name, data]) => `: ping\n\nevent: ${name}\ndata: ${JSON.stringify(data)}\n\n`).join("");
}

const ANSWER = stream([
  ["conversation", { id: CONVERSATION, provider: "anthropic", model: "claude-haiku-5-5" }],
  ["tool", { name: "search_events", status: "started" }],
  ["tool", { name: "search_events", status: "done" }],
  ["text", { delta: "A first try" }],
  ["reset", {}],
  ["text", { delta: "One severe earthquake, " }],
  ["text", { delta: "off Chile." }],
  ["done", { citations: [QUAKE], provider: "anthropic" }],
]);

interface Served {
  /** Each turn's request body. */
  turns: Record<string, unknown>[];
  cleared: string[];
}

async function sse(route: Route, body: string): Promise<void> {
  await route.fulfill({ status: 200, headers: { "Content-Type": "text/event-stream" }, body });
}

type Answer = (route: Route) => Promise<void>;

async function serve(page: Page, answer: Answer = (route) => sse(route, ANSWER)): Promise<Served> {
  const served: Served = { turns: [], cleared: [] };
  await page.route("**/v1/events?**", (route) =>
    route.fulfill({ json: { events: [quake], clusters: [], truncated: false, generatedAt: new Date().toISOString() } }),
  );
  await page.route("**/v1/agent", (route) => route.fulfill({ json: info }));
  await page.route("**/v1/agent/messages", async (route) => {
    const body: unknown = route.request().postDataJSON();
    served.turns.push(typeof body === "object" && body !== null ? Object.fromEntries(Object.entries(body)) : {});
    await answer(route);
  });
  await page.route("**/v1/agent/conversations/*", (route) => {
    served.cleared.push(new URL(route.request().url()).pathname.split("/").pop() ?? "");
    return route.fulfill({ status: 204 });
  });
  return served;
}

const field = (page: Page): Locator => page.getByLabel("Ask a question");

/** The conversation as shown; the screen reader's copy of an ending is a separate live region. */
const said = (page: Page): Locator => page.getByRole("list", { name: "Conversation" });

/** One turn that applies `actions`, says `words`, and ends. */
function answering(actions: readonly Record<string, unknown>[], words = ""): string {
  return stream([
    ["conversation", { id: "c-actions", provider: "anthropic", model: "claude-haiku-5-5" }],
    ...actions.map((action): [string, unknown] => ["action", action]),
    ...(words === "" ? [] : [["text", { delta: words }] as [string, unknown]]),
    ["done", { citations: [], provider: "anthropic" }],
  ]);
}

async function ask(page: Page, question: string): Promise<void> {
  await field(page).fill(question);
  await field(page).press("Enter");
}

export type { Served };
export { ANSWER, answering, ask, CONVERSATION, DISCLAIMER, field, QUAKE, QUAKE_TITLE, said, serve, sse, stream };
