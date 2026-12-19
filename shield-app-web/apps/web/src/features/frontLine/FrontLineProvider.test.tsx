import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactElement, ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { fixtureBody } from "@/domain/frontLine.fixture.ts";
import { resetMapPrefsForTests, setFront } from "@/features/map/mapPrefs.ts";
import type { Replay } from "@/features/replay/replayContext.ts";
import { ReplayContext } from "@/features/replay/replayContext.ts";

import { useFrontLine } from "./frontLineContext.ts";
import { FrontLineProvider } from "./FrontLineProvider.tsx";

// Before any import runs: the API client keeps the `fetch` it was made with.
const get = vi.hoisted(() => {
  const stub = vi.fn<typeof fetch>();
  globalThis.fetch = stub;
  return stub;
});

const SHAPES = { type: "FeatureCollection", features: [] } as const;
/** The release before the fixture's: a new published day always comes with a new release. */
const OLDER_RELEASE = "20261215053606977543";

function source(id: string, stale = false): Record<string, unknown> {
  return {
    id,
    name: id,
    url: "https://example.org",
    license: "ODbL 1.0",
    attribution: "x",
    enabled: true,
    stale,
    pollIntervalSeconds: 21_600,
  };
}

function path(input: unknown): string {
  const url = input instanceof Request ? input.url : String(input);
  return new URL(url, "http://localhost").pathname;
}

interface Served {
  sources: readonly string[];
  body: unknown;
  stale: boolean;
}

function answer(at: string, { sources, body, stale }: Served): Response {
  switch (at) {
    case "/v1/sources": {
      return Response.json({ sources: sources.map((id) => source(id, stale)) });
    }
    case "/v1/front-line": {
      return Response.json(body);
    }
    case "/v1/front-line/shapes/3f9ac1.geojson": {
      return Response.json(SHAPES);
    }
    default: {
      return Response.json({}, { status: 404 });
    }
  }
}

function serve(sources: readonly string[], body: unknown = fixtureBody, stale = false): void {
  get.mockImplementation((input) => Promise.resolve(answer(path(input), { sources, body, stale })));
}

function asked(wanted: string): boolean {
  return get.mock.calls.some(([input]) => path(input) === wanted);
}

function replay(at: Date | undefined): Replay {
  return {
    bar: undefined,
    at,
    now: new Date("2026-12-16T12:00:00Z"),
    show: vi.fn<Replay["show"]>(),
    setRange: vi.fn<Replay["setRange"]>(),
    toggle: vi.fn<Replay["toggle"]>(),
    close: vi.fn<Replay["close"]>(),
  };
}

/** The minute Replay shows, read by the wrapper on each render; undefined is the live map. */
const replaying: { at: Date | undefined } = { at: undefined };

function setup(): ReturnType<typeof renderHook<ReturnType<typeof useFrontLine>, unknown>> {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  function wrapper({ children }: { children: ReactNode }): ReactElement {
    return (
      <QueryClientProvider client={client}>
        <ReplayContext value={replay(replaying.at)}>
          <FrontLineProvider>{children}</FrontLineProvider>
        </ReplayContext>
      </QueryClientProvider>
    );
  }
  return renderHook(() => useFrontLine(), { wrapper });
}

describe(FrontLineProvider, () => {
  beforeEach(() => {
    get.mockReset();
    localStorage.clear();
    resetMapPrefsForTests();
    replaying.at = undefined;
  });

  afterEach(() => {
    cleanup();
    localStorage.clear();
  });

  it("stays hidden and asks nothing when the server doesn't list viina", async () => {
    expect.hasAssertions();
    serve(["usgs"]);
    setFront(true);
    const { result } = setup();
    await waitFor(() => {
      expect(asked("/v1/sources")).toBe(true);
    });
    expect(result.current.available).toBe(false);
    expect(result.current.shown).toBe(false);
    expect(asked("/v1/front-line")).toBe(false);
  });

  it("is available but off until switched on, and the switch is kept", async () => {
    expect.hasAssertions();
    serve(["viina"]);
    const { result } = setup();
    await waitFor(() => {
      expect(result.current.available).toBe(true);
    });
    expect(result.current.shown).toBe(false);
    act(() => {
      result.current.toggle();
    });
    expect(result.current.shown).toBe(true);
    resetMapPrefsForTests();
    expect(localStorage.getItem("shield.map")).toContain('"front":true');
  });

  it("starts on the newest day, and a chosen day stays chosen", async () => {
    expect.hasAssertions();
    serve(["viina"]);
    setFront(true);
    const { result } = setup();
    await waitFor(() => {
      expect(result.current.week).toBeDefined();
    });
    expect(result.current.day).toBe(2);
    act(() => {
      result.current.setDay(0);
    });
    expect(result.current.day).toBe(0);
  });

  it("going back to the newest day follows the next new day again", async () => {
    expect.hasAssertions();
    serve(["viina"], { ...fixtureBody, version: OLDER_RELEASE, days: fixtureBody.days.slice(0, 2), holds: {} });
    setFront(true);
    const { result } = setup();
    await waitFor(() => {
      expect(result.current.day).toBe(1);
    });
    act(() => {
      result.current.setDay(0);
    });
    act(() => {
      result.current.setDay(1);
    });
    serve(["viina"]);
    act(() => {
      result.current.retry();
    });
    await waitFor(() => {
      expect(result.current.day).toBe(2);
    });
  });

  it("passes on the server's stale flag", async () => {
    expect.hasAssertions();
    serve(["viina"], fixtureBody, true);
    const { result } = setup();
    await waitFor(() => {
      expect(result.current.stale).toBe(true);
    });
  });

  it("follows a new week to its newest day while none was chosen", async () => {
    expect.hasAssertions();
    serve(["viina"], { ...fixtureBody, version: OLDER_RELEASE, days: fixtureBody.days.slice(0, 2), holds: {} });
    setFront(true);
    const { result } = setup();
    await waitFor(() => {
      expect(result.current.day).toBe(1);
    });
    serve(["viina"]);
    act(() => {
      result.current.retry();
    });
    await waitFor(() => {
      expect(result.current.day).toBe(2);
    });
  });

  it("has no day in an empty week", async () => {
    expect.hasAssertions();
    serve(["viina"], { ...fixtureBody, days: [], holds: {} });
    setFront(true);
    const { result } = setup();
    await waitFor(() => {
      expect(result.current.week).toBeDefined();
    });
    expect(result.current.day).toBeUndefined();
  });

  it("hides while replaying and comes back on the same day", async () => {
    expect.hasAssertions();
    serve(["viina"]);
    setFront(true);
    const { result, rerender } = setup();
    await waitFor(() => {
      expect(result.current.week).toBeDefined();
    });
    act(() => {
      result.current.setDay(1);
    });
    replaying.at = new Date("2026-12-16T10:00:00Z");
    rerender();
    expect(result.current.shown).toBe(false);
    replaying.at = undefined;
    rerender();
    expect(result.current.shown).toBe(true);
    expect(result.current.day).toBe(1);
  });
});
