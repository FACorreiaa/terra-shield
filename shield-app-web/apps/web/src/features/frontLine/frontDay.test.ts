import { describe, expect, it } from "vite-plus/test";

import { fixtureBody } from "@/domain/frontLine.fixture.ts";

import { dayInWeek } from "./frontDay.ts";
import { weekOf } from "./frontLine.fixture.ts";

describe(dayInWeek, () => {
  it("finds a published day of the week", () => {
    expect(dayInWeek(weekOf(fixtureBody), "2026-12-14")).toBe(true);
  });

  it("finds no day once the week has gone (a refetch answered not loaded), so the detail closes", () => {
    expect(dayInWeek(undefined, "2026-12-18")).toBe(false);
  });

  it("finds no day that has left the week", () => {
    expect(dayInWeek(weekOf(fixtureBody), "1999-01-01")).toBe(false);
  });
});
