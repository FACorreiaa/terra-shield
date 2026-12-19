import { cleanup, renderHook } from "@testing-library/react";
import type { ReactElement, ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { LiveMap } from "./liveMapContext.ts";
import { LiveMapContext } from "./liveMapContext.ts";
import { useSheetPage } from "./useSheetPage.ts";

/** A phone's width: the page takes the sheet. */
function phone(): void {
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }));
}

/** What the page asked to close. */
const closed: string[] = [];

// The hook reads these six fields only.
// oxlint-disable-next-line typescript/no-unsafe-type-assertion -- a stub of the fields used
const FRONT_OPEN = {
  selectedId: undefined,
  aircraftHex: undefined,
  frontDate: "2026-12-18",
  select: () => {
    closed.push("event");
  },
  selectAircraft: () => {
    closed.push("aircraft");
  },
  selectFront: (date: string | undefined) => {
    closed.push(`front ${date ?? "closed"}`);
  },
} as unknown as LiveMap;

/** A live map with a front line day open. */
function Wrapper({ children }: { children: ReactNode }): ReactElement {
  return <LiveMapContext value={FRONT_OPEN}>{children}</LiveMapContext>;
}

describe(useSheetPage, () => {
  beforeEach(() => {
    phone();
    closed.length = 0;
  });
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("on a phone, closes an open front line day, which would otherwise cover the page", () => {
    renderHook(useSheetPage, { wrapper: Wrapper });
    expect(closed).toStrictEqual(["front closed"]);
  });
});
