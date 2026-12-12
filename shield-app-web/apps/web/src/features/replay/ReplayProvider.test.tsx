import type { RenderHookResult } from "@testing-library/react";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactElement, ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { noteServerTime, resetServerClock } from "@/lib/serverClock.ts";

import { leaveReplay } from "./leaveReplay.ts";
import type { Replay } from "./replayContext.ts";
import { useReplay } from "./replayContext.ts";
import { ReplayProvider } from "./ReplayProvider.tsx";

const NOW = new Date("2026-12-03T14:37:20Z");
const HOURS_5_MS = 18_000_000;
const HOURS_2_MS = 7_200_000;

/** Where the person is: on the Monitor or another section. */
const page = { shown: true };

function mount(): RenderHookResult<Replay, unknown> {
  const goToMap = vi.fn<() => void>();
  return renderHook(() => useReplay(), {
    wrapper: ({ children }: { children: ReactNode }): ReactElement => {
      const onMap = page.shown;
      return (
        <ReplayProvider onMap={onMap} goToMap={goToMap}>
          {children}
        </ReplayProvider>
      );
    },
  });
}

describe(ReplayProvider, () => {
  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    resetServerClock();
    page.shown = true;
  });

  it("leaves replay when asked from outside, as an alert's notification does", () => {
    const { result } = mount();
    act(() => {
      result.current.toggle();
    });
    expect(result.current.at).toBeInstanceOf(Date);
    act(() => {
      leaveReplay();
    });
    expect(result.current.at).toBeUndefined();
  });

  it("back on the Monitor hours later, keeps the time on a bar that ends now", () => {
    vi.useFakeTimers({ toFake: ["Date", "setInterval", "clearInterval"] });
    vi.setSystemTime(NOW);
    const { result, rerender } = mount();
    act(() => {
      result.current.toggle();
    });
    act(() => {
      result.current.show(100);
    });
    const at = result.current.at?.toISOString();
    page.shown = false;
    rerender();
    expect(result.current.at).toBeUndefined();
    act(() => {
      vi.advanceTimersByTime(HOURS_5_MS);
    });
    page.shown = true;
    rerender();
    expect(result.current.at?.toISOString()).toBe(at);
    expect(result.current.bar?.position).toBe(95);
  });

  it("on a browser clock 2 h ahead, moves onto the server's clock once a refusal says so", () => {
    vi.useFakeTimers({ toFake: ["Date", "setInterval", "clearInterval"] });
    vi.setSystemTime(NOW.getTime() + HOURS_2_MS);
    const { result } = mount();
    act(() => {
      result.current.toggle();
    });
    expect(result.current.at?.getTime()).toBeGreaterThan(NOW.getTime());
    act(() => {
      noteServerTime(NOW, Date.now());
    });
    expect(result.current.now.getTime()).toBe(NOW.getTime());
    // The newest frame: the last whole hour of the 7-day range by the server's clock, not one to come.
    expect(result.current.at?.toISOString()).toBe("2026-12-03T14:00:00.000Z");
    expect(result.current.bar?.position).toBe(result.current.bar?.range.steps);
  });
});
