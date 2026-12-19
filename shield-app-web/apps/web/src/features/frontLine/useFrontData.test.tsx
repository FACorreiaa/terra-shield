import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactElement, ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { fixtureBody } from "@/domain/frontLine.fixture.ts";

import { useFrontData } from "./useFrontData.ts";

const get = vi.hoisted(() => {
  const stub = vi.fn<typeof fetch>();
  globalThis.fetch = stub;
  return stub;
});

const SHAPES = { type: "FeatureCollection", features: [] } as const;
/** Long enough for a stubbed answer to reach the query. */
const SETTLE_MS = 50;

function path(call: readonly unknown[]): string {
  const [input] = call;
  const url = input instanceof Request ? input.url : String(input);
  return new URL(url, "http://localhost").pathname;
}

function requested(): string[] {
  return get.mock.calls.map((call) => path(call));
}

type Answers = Record<string, () => Response>;

function serve(answers: Answers): void {
  get.mockImplementation((input) => {
    const answer = answers[path([input])];
    return Promise.resolve(answer === undefined ? Response.json({}, { status: 404 }) : answer());
  });
}

function setup(shown: boolean): ReturnType<typeof renderHook<ReturnType<typeof useFrontData>, { shown: boolean }>> {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  function wrapper({ children }: { children: ReactNode }): ReactElement {
    return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
  }
  return renderHook(({ shown: on }) => useFrontData(on), { initialProps: { shown }, wrapper });
}

describe(useFrontData, () => {
  beforeEach(() => {
    get.mockReset();
  });

  afterEach(() => {
    cleanup();
  });

  it("asks nothing while the layer is off", async () => {
    expect.hasAssertions();
    serve({ "/v1/front-line": () => Response.json(fixtureBody) });
    const { result } = setup(false);
    await Promise.resolve();
    expect(requested()).toStrictEqual([]);
    expect(result.current.week).toBeUndefined();
  });

  it("fetches the week, then the shapes, once the layer is on", async () => {
    expect.hasAssertions();
    serve({
      "/v1/front-line": () => Response.json(fixtureBody),
      "/v1/front-line/shapes/3f9ac1.geojson": () => Response.json(SHAPES),
    });
    const { result } = setup(true);
    await waitFor(() => {
      expect(result.current.shapes).toBeDefined();
    });
    expect(requested()).toStrictEqual(["/v1/front-line", "/v1/front-line/shapes/3f9ac1.geojson"]);
    expect(result.current.week?.days).toHaveLength(3);
    expect(result.current.failed).toBe(false);
  });

  it("fetches the new file when the shapes address changes", async () => {
    expect.hasAssertions();
    let shapes = fixtureBody.shapes as string;
    serve({
      "/v1/front-line": () => Response.json({ ...fixtureBody, shapes }),
      "/v1/front-line/shapes/3f9ac1.geojson": () => Response.json(SHAPES),
      "/v1/front-line/shapes/77aa00.geojson": () => Response.json(SHAPES),
    });
    const { result } = setup(true);
    await waitFor(() => {
      expect(result.current.shapes).toBeDefined();
    });
    shapes = "/v1/front-line/shapes/77aa00.geojson";
    result.current.retry();
    await waitFor(() => {
      expect(requested()).toContain("/v1/front-line/shapes/77aa00.geojson");
    });
  });

  it("keeps the week when the shapes fail, and says it failed", async () => {
    expect.hasAssertions();
    serve({
      "/v1/front-line": () => Response.json(fixtureBody),
      "/v1/front-line/shapes/3f9ac1.geojson": () => Response.json({}, { status: 500 }),
    });
    const { result } = setup(true);
    await waitFor(() => {
      expect(result.current.failed).toBe(true);
    });
    expect(result.current.week?.days).toHaveLength(3);
    expect(result.current.shapes).toBeUndefined();
  });

  it("fails on an answer in the wrong shape", async () => {
    expect.hasAssertions();
    serve({ "/v1/front-line": () => Response.json({ days: "nope" }) });
    const { result } = setup(true);
    await waitFor(() => {
      expect(result.current.failed).toBe(true);
    });
    expect(result.current.week).toBeUndefined();
  });

  it("says not yet, rather than failed, before the server's first load", async () => {
    expect.hasAssertions();
    serve({ "/v1/front-line": () => Response.json({ code: "front_line_unavailable" }, { status: 404 }) });
    const { result } = setup(true);
    await waitFor(() => {
      expect(result.current.notYet).toBe(true);
    });
    expect(result.current.failed).toBe(false);
    expect(result.current.week).toBeUndefined();
    expect(requested()).toStrictEqual(["/v1/front-line"]);
  });

  it("doesn't call a loaded layer failed when a later refetch fails", async () => {
    expect.hasAssertions();
    const answers: Answers = {
      "/v1/front-line": () => Response.json(fixtureBody),
      "/v1/front-line/shapes/3f9ac1.geojson": () => Response.json(SHAPES),
    };
    serve(answers);
    const { result } = setup(true);
    await waitFor(() => {
      expect(result.current.shapes).toBeDefined();
    });
    answers["/v1/front-line"] = () => Response.json({}, { status: 502 });
    result.current.retry();
    await waitFor(() => {
      expect(get).toHaveBeenCalledTimes(3);
    });
    // Let the failed answer settle into the query before looking.
    await act(async () => {
      // oxlint-disable-next-line promise/avoid-new -- a timer is the only way to wait out the settle
      await new Promise((resolve) => {
        setTimeout(resolve, SETTLE_MS);
      });
    });
    expect(result.current.failed).toBe(false);
    expect(result.current.week?.days).toHaveLength(3);
  });

  it("keeps the same week when a refetch brings the same version, so the map is not redrawn", async () => {
    expect.hasAssertions();
    serve({
      "/v1/front-line": () => Response.json(fixtureBody),
      "/v1/front-line/shapes/3f9ac1.geojson": () => Response.json(SHAPES),
    });
    const { result } = setup(true);
    await waitFor(() => {
      expect(result.current.shapes).toBeDefined();
    });
    const first = result.current.week;
    result.current.retry();
    await waitFor(() => {
      expect(get).toHaveBeenCalledTimes(3);
    });
    await act(async () => {
      // oxlint-disable-next-line promise/avoid-new -- a timer is the only way to wait out the settle
      await new Promise((resolve) => {
        setTimeout(resolve, SETTLE_MS);
      });
    });
    expect(result.current.week).toBe(first);
  });

  it("takes the new week when its version changes", async () => {
    expect.hasAssertions();
    const answers: Answers = {
      "/v1/front-line": () => Response.json(fixtureBody),
      "/v1/front-line/shapes/3f9ac1.geojson": () => Response.json(SHAPES),
    };
    serve(answers);
    const { result } = setup(true);
    await waitFor(() => {
      expect(result.current.shapes).toBeDefined();
    });
    answers["/v1/front-line"] = () => Response.json({ ...fixtureBody, version: "20261217053606977543" });
    result.current.retry();
    await waitFor(() => {
      expect(result.current.week?.version).toBe("20261217053606977543");
    });
  });
});
