import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { fixtureBody } from "@/domain/frontLine.fixture.ts";
import type { FrontWeek } from "@/domain/frontLine.ts";
import { FRONT_AREA_NOTE, FRONT_REVISION_NOTE, FRONT_SOURCE_LINE } from "@/domain/frontLine.ts";
import type { GeoBox } from "@/domain/geo.ts";

import { FrontDetail } from "./FrontDetail.tsx";
import { CELL, NAMED, detailFront, weekOf } from "./frontLine.fixture.ts";
import { FrontLineContext } from "./frontLineContext.ts";

const NEWEST = "2026-12-15";
const QUIET = "2026-12-13";
interface Shown {
  week?: FrontWeek;
  date?: string;
  onCentre?: (box: GeoBox) => void;
}

function Detail({
  week = weekOf(fixtureBody),
  date = NEWEST,
  onCentre = vi.fn<(box: GeoBox) => void>(),
}: Shown): ReactElement {
  return (
    <FrontLineContext value={detailFront(week)}>
      <FrontDetail date={date} onClose={vi.fn<() => void>()} onCentre={onCentre} />
    </FrontLineContext>
  );
}

/** The week is here, its shapes not yet. */
const LOADING = { ...detailFront(weekOf(fixtureBody)), places: undefined, loading: true };

function withoutUkraine(): FrontWeek {
  const [first, second, last] = fixtureBody.days;
  return weekOf({ ...fixtureBody, days: [first, second, { ...last, toUkraine: [] }] });
}

function withoutNamesCredit(): FrontWeek {
  return weekOf({ ...fixtureBody, attribution: { ...fixtureBody.attribution, namesCredit: undefined } });
}

describe(FrontDetail, () => {
  afterEach(cleanup);

  it("title is 'Changed hands, 15 Dec'", () => {
    render(<Detail />);
    expect(screen.getByRole("heading", { level: 2 }).textContent).toBe("Changed hands, 15 Dec");
  });

  it("groups with counts: 'To Russia · 1', 'To Ukraine · 1'", () => {
    render(<Detail />);
    const groups = screen.getAllByRole("heading", { level: 3 }).map((heading) => heading.textContent);
    expect(groups).toStrictEqual(["To Russia · 1", "To Ukraine · 1", "Rough area"]);
  });

  it("an empty group is left out", () => {
    render(<Detail week={withoutUkraine()} />);
    expect(screen.queryByRole("heading", { name: /^To Ukraine/u })).toBeNull();
  });

  it("each row: the place name, with no agreement count", () => {
    render(<Detail />);
    const group = screen.getByRole("list", { name: "To Russia" });
    expect(within(group).getByRole("listitem").textContent).toBe(NAMED);
  });

  it("says so on a day when no place changed hands", () => {
    render(<Detail date={QUIET} />);
    expect(screen.getByText("No places changed hands")).toBeDefined();
    expect(screen.queryByRole("list")).toBeNull();
  });

  it("source line and 'Built from DeepStateMap and UAControlMap'", () => {
    render(<Detail />);
    expect(screen.getByText(FRONT_SOURCE_LINE)).toBeDefined();
    expect(screen.getByText("Built from DeepStateMap and UAControlMap")).toBeDefined();
  });

  it("rough area rows, then the area note directly under them", () => {
    render(<Detail />);
    const rows = [screen.getByText("To Russia ≈ 40 km²"), screen.getByText("To Ukraine ≈ 10 km²")];
    expect(rows[0]?.nextElementSibling).toBe(rows[1]);
    expect(rows[1]?.nextElementSibling?.textContent).toBe(FRONT_AREA_NOTE);
  });

  it("no area rows when both directions are 0, and no note either", () => {
    render(<Detail date={QUIET} />);
    expect(screen.queryByText("Rough area")).toBeNull();
    expect(screen.queryByText(FRONT_AREA_NOTE)).toBeNull();
  });

  it("revision note, ODbL notice link, VIINA link present", () => {
    render(<Detail />);
    expect(screen.getByText(FRONT_REVISION_NOTE)).toBeDefined();
    const notice = screen.getByRole("link", { name: fixtureBody.attribution.notice });
    expect(notice.getAttribute("href")).toBe(fixtureBody.attribution.licenseUrl);
    expect(screen.getByRole("link", { name: "VIINA on GitHub" }).getAttribute("href")).toBe(
      fixtureBody.attribution.sourceUrl,
    );
  });

  it("names credit shown only when the answer carries one", () => {
    render(<Detail />);
    expect(screen.getByText(fixtureBody.attribution.namesCredit)).toBeDefined();
    cleanup();
    render(<Detail week={withoutNamesCredit()} />);
    expect(screen.queryByText(fixtureBody.attribution.namesCredit)).toBeNull();
  });

  it("while the shapes load, says the names are coming instead of listing every place as unnamed", () => {
    render(
      <FrontLineContext value={LOADING}>
        <FrontDetail date={NEWEST} onClose={vi.fn<() => void>()} onCentre={vi.fn<(box: GeoBox) => void>()} />
      </FrontLineContext>,
    );
    expect(screen.getByText("To Russia · 1")).toBeDefined();
    expect(screen.getAllByText("Loading place names…")).toHaveLength(2);
    expect(screen.queryByText("Unnamed place")).toBeNull();
  });

  it("place missing from shapes: 'Unnamed place', row not a button", () => {
    render(<Detail />);
    const group = screen.getByRole("list", { name: "To Ukraine" });
    const row = within(group).getByRole("listitem");
    expect(row.textContent).toBe("Unnamed place");
    expect(within(row).queryByRole("button")).toBeNull();
  });

  it("place row press centres the map on that shape", () => {
    const onCentre = vi.fn<(box: GeoBox) => void>();
    render(<Detail onCentre={onCentre} />);
    fireEvent.click(screen.getByRole("button", { name: NAMED }));
    const box = onCentre.mock.calls[0]?.[0];
    expect(box?.west).toBeLessThan(CELL.west);
    expect(box?.east).toBeGreaterThan(CELL.east);
    expect(box?.south).toBeLessThan(CELL.south);
    expect(box?.north).toBeGreaterThan(CELL.north);
  });
});
