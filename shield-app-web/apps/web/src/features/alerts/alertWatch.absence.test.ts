import { describe, expect, it } from "vite-plus/test";

import { created, HEARTBEAT, lisbon, MINUTE_MS, READY, seededWith } from "./testWatch.ts";

describe("the alert watcher's absences", () => {
  it("marks what a page just opened replays before it is ready", async () => {
    expect.hasAssertions();
    const { watcher, alerts, state } = await seededWith([]);
    state.ready = false;
    watcher.hear(created(lisbon()));
    expect(alerts).toMatchObject([{ replayed: true }]);
  });

  it("takes what a short drop replays as live, and what a long one does as missed", async () => {
    expect.hasAssertions();
    const { watcher, alerts, state } = await seededWith([]);
    watcher.hear(HEARTBEAT);
    state.ready = false;
    state.now += 5 * MINUTE_MS;
    watcher.hear(created(lisbon({ id: "short" })));
    state.now += 6 * MINUTE_MS;
    watcher.hear(created(lisbon({ id: "long" })));
    expect(alerts).toMatchObject([
      { eventId: "short", replayed: false },
      { eventId: "long", replayed: true },
    ]);
  });

  it("keeps one answer for the whole of a replay, however long it runs", async () => {
    expect.hasAssertions();
    const { watcher, alerts, state } = await seededWith([]);
    watcher.hear(HEARTBEAT);
    state.ready = false;
    state.now += 4 * MINUTE_MS;
    watcher.hear(created(lisbon({ id: "early" })));
    state.now += 2 * MINUTE_MS;
    watcher.hear(created(lisbon({ id: "late" })));
    expect(alerts).toMatchObject([
      { eventId: "early", replayed: false },
      { eventId: "late", replayed: false },
    ]);
  });

  it("counts the stream's own ready as live, before any heartbeat", async () => {
    expect.hasAssertions();
    const { watcher, alerts, state } = await seededWith([]);
    // The feed publishes `ready` only after its listeners have heard the word.
    state.ready = false;
    watcher.hear(READY);
    watcher.hear(created(lisbon()));
    expect(alerts).toMatchObject([{ replayed: false }]);
  });

  it("isn't back from a sleep on one old word, only on ready", async () => {
    expect.hasAssertions();
    const { watcher, alerts, state } = await seededWith([]);
    watcher.hear(HEARTBEAT);
    state.now += 120 * MINUTE_MS;
    watcher.hear(HEARTBEAT);
    state.ready = false;
    watcher.hear(created(lisbon({ id: "asleep" })));
    watcher.hear(READY);
    watcher.hear(created(lisbon({ id: "back" })));
    expect(alerts).toMatchObject([
      { eventId: "asleep", replayed: true },
      { eventId: "back", replayed: false },
    ]);
  });

  it("takes a clock set far back as an absence", async () => {
    expect.hasAssertions();
    const { watcher, alerts, state } = await seededWith([]);
    watcher.hear(HEARTBEAT);
    state.ready = false;
    state.now -= 60 * MINUTE_MS;
    watcher.hear(created(lisbon()));
    expect(alerts).toMatchObject([{ replayed: true }]);
  });

  it("knows how long the gap was in a tab that only now takes the stream", async () => {
    expect.hasAssertions();
    const { watcher, alerts, state } = await seededWith([]);
    state.leading = false;
    watcher.hear(HEARTBEAT);
    state.leading = true;
    state.ready = false;
    state.now += MINUTE_MS;
    watcher.hear(created(lisbon()));
    expect(alerts).toMatchObject([{ replayed: false }]);
  });
});
