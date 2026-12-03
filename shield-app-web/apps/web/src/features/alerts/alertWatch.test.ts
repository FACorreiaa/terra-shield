import { describe, expect, it, vi } from "vite-plus/test";

import { alertWatcher } from "./alertWatch.ts";
import { callCount, created, harness, HOME, lisbon, RESET, seededWith, settled, updated } from "./testWatch.ts";

describe(alertWatcher, () => {
  it("seeds a new region silently, then alerts what changes after", async () => {
    expect.hasAssertions();
    const { watcher, alerts, state, env } = await seededWith([lisbon()]);
    expect(state.baseline["home"]?.seeded).toBe(true);
    watcher.hear(updated(lisbon()));
    expect(alerts).toStrictEqual([]);
    watcher.hear(updated(lisbon({ severity: "extreme" })));
    expect(alerts).toMatchObject([{ reason: "raised", severity: "extreme" }]);
    expect(callCount(env.announce)).toBe(1);
  });

  it("does nothing in a tab that doesn't hold the stream", () => {
    const { env, alerts, state, loads } = harness();
    state.leading = false;
    const watcher = alertWatcher(env);
    watcher.regionsChanged();
    watcher.hear(created(lisbon()));
    expect(alerts).toStrictEqual([]);
    expect(loads).toStrictEqual([]);
  });

  it("after a reset, notes the gap and reseeds from a fresh load before trusting updates", async () => {
    expect.hasAssertions();
    const { watcher, env, alerts, state, loads, finish } = await seededWith([]);
    watcher.hear(RESET);
    expect(callCount(env.noteMissed)).toBe(1);
    expect(state.baseline["home"]?.seeded).toBe(false);
    expect(loads.at(-1)).toStrictEqual({ fresh: true });
    finish([lisbon({ severity: "extreme" })]);
    await settled();
    watcher.hear(updated(lisbon({ severity: "extreme" })));
    expect(alerts).toStrictEqual([]);
  });

  it("drops a load begun before a reset and seeds again, fresh", async () => {
    expect.hasAssertions();
    const { env, state, loads, finish } = harness();
    const watcher = alertWatcher(env);
    watcher.regionsChanged();
    watcher.hear(RESET);
    finish([]);
    await settled();
    expect(state.baseline["home"]?.seeded).not.toBe(true);
    expect(loads).toStrictEqual([{ fresh: false }, { fresh: true }]);
    finish([]);
    await settled();
    expect(state.baseline["home"]?.seeded).toBe(true);
  });

  it("drops a load for a region edited or deleted meanwhile, and one in a tab that lost the stream", async () => {
    expect.hasAssertions();
    const { env, state, finish } = harness();
    const watcher = alertWatcher(env);
    watcher.regionsChanged();
    state.regions = [];
    watcher.regionsChanged();
    finish([lisbon()]);
    await settled();
    expect(state.baseline).toStrictEqual({});

    state.regions = [HOME];
    watcher.regionsChanged();
    await settled();
    state.leading = false;
    finish([lisbon()]);
    await settled();
    expect(state.baseline["home"]?.seeded).not.toBe(true);
  });

  it("keeps what the stream said during a load: an event created then alerts once", async () => {
    expect.hasAssertions();
    const { env, alerts, finish } = harness();
    const watcher = alertWatcher(env);
    watcher.regionsChanged();
    watcher.hear(created(lisbon({ id: "mid" })));
    // The load predates the event.
    finish([]);
    await settled();
    watcher.hear(updated(lisbon({ id: "mid" })));
    expect(alerts.map((each) => each.eventId)).toStrictEqual(["mid"]);
  });

  it("starts a region again when its area or filters change", async () => {
    expect.hasAssertions();
    const { watcher, state, loads } = await seededWith([lisbon()]);
    state.regions = [{ ...HOME, filters: { ...HOME.filters, minimumSeverity: "minor" } }];
    watcher.regionsChanged();
    expect(state.baseline["home"]?.seeded).toBe(false);
    expect(loads).toHaveLength(2);
  });

  it("forgets an event removed by its source or no longer active", async () => {
    expect.hasAssertions();
    const { watcher, state } = await seededWith([lisbon(), lisbon({ id: "e2" })]);
    watcher.hear({ change: { kind: "removed", id: "e1" }, cursor: "4" });
    watcher.hear(updated(lisbon({ id: "e2", status: "resolved" })));
    expect(state.baseline["home"]?.events).toStrictEqual({});
  });

  it("announces only alerts it didn't have, and a browser that refuses never stops it", async () => {
    expect.hasAssertions();
    const { watcher, env, alerts } = await seededWith([]);
    vi.mocked(env.announce).mockImplementation(() => {
      throw new TypeError("Illegal constructor");
    });
    watcher.hear(created(lisbon()));
    env.setBaseline({ home: { seeded: true, events: {} } });
    watcher.hear(created(lisbon()));
    expect(alerts).toHaveLength(1);
    expect(callCount(env.announce)).toBe(1);
  });

  it("leaves a region seeded from a cut-short load to new events only", async () => {
    expect.hasAssertions();
    const { env, alerts, finish } = harness();
    const watcher = alertWatcher(env);
    watcher.regionsChanged();
    finish([], false);
    await settled();
    watcher.hear(updated(lisbon({ id: "left out" })));
    watcher.hear(created(lisbon({ id: "brand new" })));
    expect(alerts.map((each) => each.eventId)).toStrictEqual(["brand new"]);
  });
});
