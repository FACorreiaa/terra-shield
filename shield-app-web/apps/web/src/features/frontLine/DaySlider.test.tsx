import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { FeatureCollection } from "geojson";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { fixtureBody } from "@/domain/frontLine.fixture.ts";
import type { FrontWeek } from "@/domain/frontLine.ts";
import { parseFrontWeek } from "@/domain/frontLine.ts";

import { DaySlider } from "./DaySlider.tsx";
import type { FrontLine } from "./frontLineContext.ts";
import { FrontLineContext } from "./frontLineContext.ts";

const NEWEST = 2;
/** Places on the map: the slider shows only once there are some. */
const DRAWN: FeatureCollection = { type: "FeatureCollection", features: [] };

function weekOf(body: unknown): FrontWeek {
  const parsed = parseFrontWeek(body);
  if (parsed === undefined) {
    throw new Error("fixture didn't parse");
  }
  return parsed;
}

function emptyDay(date: string): Record<string, unknown> {
  return { date, toRussia: [], toUkraine: [], areaKm2: { toRussia: 0, toUkraine: 0 } };
}

function front(week: FrontWeek, day: number | undefined, setDay = vi.fn<(day: number) => void>()): FrontLine {
  return {
    week,
    places: DRAWN,
    loading: false,
    failed: false,
    notYet: false,
    retry: vi.fn<() => void>(),
    available: true,
    shown: true,
    toggle: vi.fn<() => void>(),
    stale: false,
    day,
    setDay,
  };
}

function Slider({ value, compact = false }: { value: FrontLine; compact?: boolean }): ReactElement {
  return (
    <FrontLineContext value={value}>
      <DaySlider compact={compact} />
    </FrontLineContext>
  );
}

describe(DaySlider, () => {
  afterEach(cleanup);

  it("has one stop per published day, the newest chosen, read as its date", () => {
    render(<Slider value={front(weekOf(fixtureBody), NEWEST)} />);
    const slider = screen.getByRole("slider", { name: "Front line day" });
    expect(slider).toHaveProperty("min", "0");
    expect(slider).toHaveProperty("max", String(NEWEST));
    expect(slider).toHaveProperty("value", String(NEWEST));
    expect(slider.getAttribute("aria-valuetext")).toBe("15 Dec");
    expect(screen.getByRole("region", { name: "Front line days" }).textContent).toContain("13 Dec");
  });

  it("moves to the day the slider is set to", () => {
    const setDay = vi.fn<(day: number) => void>();
    render(<Slider value={front(weekOf(fixtureBody), NEWEST, setDay)} />);
    fireEvent.change(screen.getByRole("slider", { name: "Front line day" }), { target: { value: "0" } });
    expect(setDay).toHaveBeenCalledWith(0);
  });

  it("steps a day either way, and not past either end", () => {
    const setDay = vi.fn<(day: number) => void>();
    render(<Slider value={front(weekOf(fixtureBody), NEWEST, setDay)} />);
    const later = screen.getByRole("button", { name: "A day later" });
    expect(later).toHaveProperty("disabled", true);
    fireEvent.click(screen.getByRole("button", { name: "A day earlier" }));
    expect(setDay).toHaveBeenCalledWith(1);
  });

  it("is not there with fewer than two days, as there is nothing to step", () => {
    const body = { ...fixtureBody, days: [fixtureBody.days[NEWEST]], holds: { "709717": "R" } };
    render(<Slider value={front(weekOf(body), 0)} />);
    expect(screen.queryByRole("region", { name: "Front line days" })).toBeNull();
  });

  it("steps across the new year as published days, 30 Dec, 31 Dec, 1 Jan", () => {
    const body = {
      ...fixtureBody,
      days: [emptyDay("2026-12-30"), emptyDay("2026-12-31"), emptyDay("2027-01-01")],
      holds: { "709717": "RRR" },
    };
    const week = weekOf(body);
    const labels = [0, 1, NEWEST].map((day) => {
      const { unmount } = render(<Slider value={front(week, day)} />);
      const text = screen.getByRole("slider", { name: "Front line day" }).getAttribute("aria-valuetext");
      unmount();
      return text;
    });
    expect(labels).toStrictEqual(["30 Dec", "31 Dec", "1 Jan"]);
  });
});

/** The week is here, its places are not yet on the map. */
function waiting(): FrontLine {
  return { ...front(weekOf(fixtureBody), NEWEST), places: undefined, loading: true };
}

describe("daySlider, announced and waiting", () => {
  afterEach(cleanup);

  it("announces the day a step moves to, as the range itself is not focused", () => {
    render(<Slider value={front(weekOf(fixtureBody), 1)} />);
    const region = screen.getByRole("region", { name: "Front line days" });
    const live = region.querySelector("[aria-live='polite']");
    expect(live?.textContent).toBe("14 Dec");
  });

  it("is not there before the week's places are on the map", () => {
    render(<Slider value={waiting()} />);
    expect(screen.queryByRole("region", { name: "Front line days" })).toBeNull();
  });
});

describe("daySlider compact", () => {
  it("keeps one row: a step either way and the chosen day", () => {
    render(<Slider value={front(weekOf(fixtureBody), 1)} compact />);
    expect(screen.queryByRole("slider")).toBeNull();
    expect(screen.getByRole("region", { name: "Front line days" }).textContent).toContain("14 Dec");
    expect(screen.getByRole("button", { name: "A day later" })).toHaveProperty("disabled", false);
  });
});
