import type { EventList } from "@shield/api-client";

import { formatNumber } from "./attrs.ts";
import { countryName } from "./place.ts";

/**
 * The armed-conflicts layer's words (ADR 27; `ConflictLegend` in MapScreen.swift, `conflictSection`
 * in EventList.swift). UCDP data are monthly research estimates, so the layer never says "live",
 * "updated" or "stale".
 */

/** Always under the legend's headline, whatever its state. */
const CONFLICT_NOTE = "Conflict data are monthly research estimates (UCDP), not live reports.";

/** The list section's header. */
const CONFLICT_SECTION = "Armed conflicts · past 90 days";

/** Conflicts in an answer: the listed events plus every cluster's count (MapSnapshot `totalCount`). */
function conflictCount(list: Pick<EventList, "events" | "clusters">): number {
  let count = list.events.length;
  for (const cluster of list.clusters) {
    count += cluster.count;
  }
  return count;
}

type ConflictDeaths = NonNullable<EventList["conflictDeaths"]>;

interface ConflictLegendState {
  /** The answer shown; undefined before the first one since the layer was turned on. */
  list: Pick<EventList, "events" | "clusters" | "truncated"> | undefined;
  failed: boolean;
  /** Our server has never had UCDP's data: an empty answer says nothing about the place. */
  noData?: boolean;
}

/** "Armed conflicts, past 90 days · 12 in this view", or how it is loading or failed. */
function conflictHeadline({ list, failed, noData = false }: ConflictLegendState): string {
  if (failed) {
    return "Armed conflicts didn’t load";
  }
  if (list === undefined) {
    return "Armed conflicts · loading…";
  }
  const count = conflictCount(list);
  if (count === 0 && noData) {
    return "Armed conflicts · no data yet";
  }
  const shown = count === 0 ? "none in this view" : `${count} in this view`;
  return `Armed conflicts, past 90 days · ${shown}${list.truncated ? " · zoom in for all" : ""}`;
}

const TEN = 10;
const HUNDRED = 100;
const THOUSAND = 1000;

/** An estimate added up is no exact count: 1196 → "About 1,200", 544 → "About 540", 57 → "About 57". */
function about(count: number): string {
  let step = 1;
  if (count >= THOUSAND) {
    step = HUNDRED;
  } else if (count >= HUNDRED) {
    step = TEN;
  }
  return `About ${formatNumber(Math.round(count / step) * step)}`;
}

/** "death" or "deaths". */
function noun(count: number): string {
  return count === 1 ? "death" : "deaths";
}

/** After "with no exact place": whose losses `total` deaths were, or else where most of them were. */
function mostly({ iso2, deaths, forces }: ConflictDeaths["unplaced"][number], total: number): string {
  if (forces !== undefined && forces.deaths * 2 > total) {
    const share = forces.deaths === total ? "all" : "mostly";
    return `, ${share} documented losses of ${forces.country}’s forces${deaths < total ? ` in ${countryName(iso2)}` : ""}`;
  }
  return deaths < total ? `, mostly in ${countryName(iso2)}` : "";
}

/**
 * Deaths known only by country: more of them in Ukraine, or several countries' together. "Documented":
 * UCDP counts what it can document, and often one side's losses far better than the other's.
 */
function unplacedLine(unplaced: ConflictDeaths["unplaced"], after: boolean): string | undefined {
  let total = 0;
  for (const country of unplaced) {
    total += country.deaths;
  }
  const [most] = unplaced;
  if (most === undefined || total === 0) {
    return undefined;
  }
  const many = `${about(total)} ${after ? "more" : noun(total)}`;
  if (unplaced.length === 1) {
    return `${many} in ${countryName(most.iso2)} with no exact place${mostly(most, total)}`;
  }
  return most.deaths * 2 > total
    ? `${many} with no exact place${mostly(most, total)}`
    : `${many} in ${unplaced.length} countries with no exact place`;
}

/**
 * The deaths behind the layer (ADR 46), a line each: at the places on the map, then those UCDP knows
 * only by country, which belong to no marker and don't shrink as the map zooms in. "In Ukraine" is
 * where people died; who they were is said only when the server names the forces. Nothing when it
 * gives no total.
 */
function conflictDeathLines(deaths: ConflictDeaths | undefined): string[] {
  if (deaths === undefined) {
    return [];
  }
  const { placed, unplaced } = deaths;
  const lines = placed > 0 ? [`${about(placed)} ${noun(placed)} at mapped places`] : [];
  const rest = unplacedLine(unplaced, placed > 0);
  return rest === undefined ? lines : [...lines, rest];
}

/** The list section's line under its header: what the data are, and what the map grouped. */
function conflictSectionNote(clustered: number): string {
  return clustered > 0
    ? `Monthly research estimates (UCDP). ${clustered} more grouped on the map; zoom in to list them.`
    : "Monthly research estimates (UCDP), not live reports.";
}

export { CONFLICT_NOTE, CONFLICT_SECTION, conflictCount, conflictDeathLines, conflictHeadline, conflictSectionNote };
