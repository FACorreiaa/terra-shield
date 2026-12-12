import { describe, expect, it } from "vite-plus/test";

import type { AskTurn, StreamEvent } from "./askTurn.ts";
import { applyEvent, endTurn, parseEvent, startTurn, withEffect } from "./askTurn.ts";
import { DEFAULT_QUERY } from "./filters.ts";

function run(events: readonly [string, unknown][]): AskTurn {
  let turn = startTurn(1, "What is happening near Lisbon?");
  for (const [name, data] of events) {
    const event = parseEvent(name, JSON.stringify(data));
    if (event !== undefined) {
      turn = applyEvent(turn, event);
    }
  }
  return turn;
}

describe(applyEvent, () => {
  it("builds the answer from text, shows the lookup, and ends with the citations", () => {
    const turn = run([
      ["conversation", { id: "c1", provider: "anthropic", model: "m" }],
      ["tool", { name: "search_events", status: "started" }],
      ["tool", { name: "search_events", status: "done" }],
      ["text", { delta: "Two " }],
      ["text", { delta: "events." }],
      ["done", { citations: ["e1", "e2"], provider: "anthropic" }],
    ]);
    expect(turn).toMatchObject({ answer: "Two events.", status: "done", tool: undefined, citations: ["e1", "e2"] });
  });

  it("clears the partial answer on any reset, with or without a notice, and keeps later text", () => {
    const asked = run([
      ["text", { delta: "Half an" }],
      ["reset", {}],
      ["text", { delta: "The answer." }],
    ]);
    expect(asked.answer).toBe("The answer.");
    expect(asked.failover).toBeUndefined();
    const failed = run([
      ["text", { delta: "Half" }],
      ["notice", { kind: "failover", provider: "gemini" }],
      ["reset", {}],
      ["text", { delta: "Again." }],
    ]);
    expect(failed).toMatchObject({ answer: "Again.", failover: "gemini" });
  });

  it("ends on an error, and takes nothing after the end", () => {
    const turn = run([
      ["error", { code: "unavailable", message: "Every provider failed." }],
      ["text", { delta: "late" }],
    ]);
    expect(turn).toMatchObject({ status: "error", error: "unavailable", answer: "" });
  });

  it("ignores unknown events and malformed data", () => {
    expect(parseEvent("future", "{}")).toBeUndefined();
    expect(parseEvent("text", "{not json")).toBeUndefined();
    expect(parseEvent("text", '{"delta":3}')).toBeUndefined();
    const action: StreamEvent | undefined = parseEvent("action", '{"type":"map.fit","bbox":[1,2,3,4]}');
    expect(action).toStrictEqual({ name: "action", data: { type: "map.fit", bbox: [1, 2, 3, 4] } });
  });
});

describe(endTurn, () => {
  it("stops a running turn only", () => {
    const running = startTurn(1, "q");
    expect(endTurn(running, { status: "stopped" }).status).toBe("stopped");
    const done = run([["done", { citations: [], provider: "anthropic" }]]);
    expect(endTurn(done, { status: "stopped" }).status).toBe("done");
  });
});

describe(withEffect, () => {
  it("keeps the filters from before the turn's first change for Undo, and the latest after", () => {
    const quakes = { ...DEFAULT_QUERY, types: new Set(["earthquake" as const]) };
    const severe = { ...quakes, minimumSeverity: "severe" as const };
    let turn = withEffect(startTurn(1, "q"), { kind: "filters", before: DEFAULT_QUERY, after: quakes });
    turn = withEffect(turn, { kind: "filters", before: quakes, after: severe });
    expect(turn.filters).toStrictEqual({ before: DEFAULT_QUERY, after: severe });
    expect(withEffect(turn, { kind: "changed" })).toMatchObject({ changed: true, moved: false });
    expect(withEffect(turn, { kind: "moved" })).toMatchObject({ moved: true });
  });
});
