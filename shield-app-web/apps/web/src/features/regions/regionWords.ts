import { kindTokens, severityTokens } from "@/design/tokens.gen.ts";
import { countryName } from "@/domain/place.ts";
import type { RegionArea, RegionFilters, RegionSummary } from "@/domain/regions.ts";
import type { StatCell } from "@/domain/statStrip.ts";
import { UNKNOWN } from "@/domain/statStrip.ts";
import { HAZARD_TYPES } from "@/domain/taxonomy.ts";

/** A count, with "+" when the server cut the answer short (a lower bound, never a guess). */
function count(value: number, isLowerBound: boolean): string {
  return isLowerBound ? `${value}+` : String(value);
}

/** The card's numbers (DESIGN.md §10.4): "Active: 4 · Severe+: 1"; dashes until the answer is in. */
function cardCounts(summary: RegionSummary | undefined): string {
  if (summary === undefined) {
    return `Active: ${UNKNOWN} · Severe+: ${UNKNOWN}`;
  }
  const { active, severePlus, isLowerBound } = summary;
  return `Active: ${count(active, isLowerBound)} · Severe+: ${count(severePlus, isLowerBound)}`;
}

/** A region's strip, as a country's: Active · Severe+ · Official warnings. */
function regionCells(summary: RegionSummary | undefined): StatCell[] {
  const value = (pick: (known: RegionSummary) => number): string =>
    summary === undefined ? UNKNOWN : count(pick(summary), summary.isLowerBound);
  return [
    { value: value((known) => known.active), label: "Active" },
    { value: value((known) => known.severePlus), label: "Severe+" },
    { value: value((known) => known.warnings), label: "Official warnings" },
  ];
}

/** Where the region is, in words: the country's name, or how it was drawn. */
function areaWords(area: RegionArea): string {
  if (area.kind === "country") {
    return countryName(area.iso2);
  }
  return area.kind === "box" ? "Drawn box" : "Drawn shape";
}

/** The region's filters in one line: "Official warning, Observed · Moderate and up · All hazard types". */
function filterWords(filters: RegionFilters): string {
  const kinds = filters.kinds.map((kind) => kindTokens[kind].label).join(", ");
  const severity = `${severityTokens[filters.minimumSeverity].label} and up`;
  const types =
    filters.types.length === HAZARD_TYPES.length
      ? "All hazard types"
      : `${filters.types.length} of ${HAZARD_TYPES.length} hazard types`;
  return [kinds, severity, types].join(" · ");
}

export { areaWords, cardCounts, filterWords, regionCells };
