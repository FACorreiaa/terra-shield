import { z } from "zod";

import { utcDay } from "./freshness.ts";

/**
 * Front line changes (Ukraine): VIINA's daily control of populated places, as words and codes.
 * Spec: docs/superpowers/specs/2026-12-17-front-line-changes-design.md. Only "changed hands",
 * "to Russia", "to Ukraine" and "contested"; never a word that takes a side or overclaims.
 */

/** Who held a place on a day: Russia, contested, or Ukraine. */
type Hold = "R" | "C" | "U";
type Direction = "toRussia" | "toUkraine" | "nowContested";

interface ChangedPlace {
  readonly id: number;
  /** How many of VIINA's per-source columns agree with its vote that day. */
  readonly agree: number;
  /** How many of those columns had a value that day (5, or fewer). */
  readonly of: number;
}

/** One published day: a date VIINA published, never a calendar day it skipped. */
interface FrontDay {
  /** `YYYY-MM-DD`: a date, not an instant. */
  readonly date: string;
  readonly version: string;
  readonly changes: Readonly<Record<Direction, readonly ChangedPlace[]>>;
  readonly areaKm2: { readonly toRussia: number; readonly toUkraine: number };
}

interface FrontAttribution {
  readonly notice: string;
  readonly licenseUrl: string;
  readonly citation: string;
  readonly sourceUrl: string;
  /** Only when the place names come from GeoNames (CC BY), which needs its own credit. */
  readonly namesCredit: string | undefined;
}

interface FrontWeek {
  /** Oldest first, at most seven. */
  readonly days: readonly FrontDay[];
  /** One character per day, aligned with `days`; a place not here was held by Ukraine every day. */
  readonly holds: ReadonlyMap<number, string>;
  readonly shapesUrl: string;
  readonly attribution: FrontAttribution;
}

const FRONT_LAYER_NAME = "Front line changes (Ukraine)";
const PLACES_NOT_LINES = "Places, not exact front lines.";
const FRONT_FIXED_LINE = `${PLACES_NOT_LINES} About one day behind.`;
const FRONT_AREA_NOTE =
  "Area is the land closest to each place that changed, not ground held. Rural places cover more land, so one village can count for tens of km².";
const FRONT_SOURCE_LINE =
  "Daily control estimates by place, from VIINA (Georgetown University), which combines Wikipedia, DeepStateMap, ISW and UAControlMap maps with its own news reports. About one day behind. Places, not exact front lines.";
const FRONT_REVISION_NOTE =
  "VIINA's sources sometimes correct earlier days, so a change can be a correction rather than a move on the ground.";

const place = z.object({
  id: z.number().int(),
  agree: z.number().int().nonnegative(),
  of: z.number().int().positive(),
});
const places = z.array(place);
const publishedDate = z.string().regex(/^\d{4}-\d{2}-\d{2}$/u);
const area = z.object({ toRussia: z.number(), toUkraine: z.number() });
const dayRow = z.object({
  date: publishedDate,
  version: z.string(),
  toRussia: places,
  toUkraine: places,
  nowContested: places,
  areaKm2: area,
});
const credit = z.object({
  notice: z.string(),
  licenseUrl: z.string(),
  citation: z.string(),
  sourceUrl: z.string(),
  namesCredit: z.string().optional(),
});
const envelope = z.object({
  attribution: credit,
  shapes: z.string(),
  days: z.array(dayRow),
  holds: z.record(z.string(), z.unknown()),
});

const HOLD_CODES = /^[RCU]*$/u;
const PLACE_ID = /^\d+$/u;

/** Keeps each well-formed row; one bad row never costs the others. */
function readHolds(raw: Record<string, unknown>, days: number): Map<number, string> {
  const holds = new Map<number, string>();
  for (const [key, value] of Object.entries(raw)) {
    if (PLACE_ID.test(key) && typeof value === "string" && value.length === days && HOLD_CODES.test(value)) {
      holds.set(Number(key), value);
    }
  }
  return holds;
}

/** The server's answer, or undefined when its envelope isn't the agreed one. */
function parseFrontWeek(body: unknown): FrontWeek | undefined {
  const result = envelope.safeParse(body);
  if (!result.success) {
    return undefined;
  }
  const { attribution, shapes, days, holds } = result.data;
  return {
    days: days.map(({ date, version, toRussia, toUkraine, nowContested, areaKm2 }) => ({
      date,
      version,
      changes: { toRussia, toUkraine, nowContested },
      areaKm2,
    })),
    holds: readHolds(holds, days.length),
    shapesUrl: shapes,
    attribution: { ...attribution, namesCredit: attribution.namesCredit },
  };
}

function holdOn(week: FrontWeek, id: number, day: number): Hold {
  const code = week.holds.get(id)?.[day];
  return code === "R" || code === "C" ? code : "U";
}

const CHANGE_CODE: Readonly<Record<Direction, string>> = { toRussia: "R", toUkraine: "U", nowContested: "C" };
const DIRECTIONS: readonly Direction[] = ["toRussia", "toUkraine", "nowContested"];

/** One character per day: R (to Russia), U (to Ukraine), C (now contested) or - (no change). */
function changeCodes(week: FrontWeek, id: number): string {
  return week.days
    .map((each) => {
      const direction = DIRECTIONS.find((key) => each.changes[key].some((changed) => changed.id === id));
      return direction === undefined ? "-" : CHANGE_CODE[direction];
    })
    .join("");
}

/** "15 Dec": a published date, which no time zone may move. */
function dayLabel(date: string): string {
  return utcDay(new Date(`${date}T00:00:00Z`));
}

function placesWord(count: number): string {
  return count === 1 ? "1 place" : `${count} places`;
}

/** The daily headline: places only, never area (owner, 2026-12-16). */
function headline(day: FrontDay): { title: string; detail: string | undefined } {
  const toRussia = day.changes.toRussia.length;
  const toUkraine = day.changes.toUkraine.length;
  const contested = day.changes.nowContested.length;
  const asOf = `as of ${dayLabel(day.date)}, VIINA`;
  const parts = [
    toRussia > 0 ? `${toRussia} to Russia` : undefined,
    toUkraine > 0 ? `${toUkraine} to Ukraine` : undefined,
    contested > 0 ? `${contested} now contested` : undefined,
  ].filter((part) => part !== undefined);
  const changed = toRussia + toUkraine;
  if (changed === 0 && contested === 0) {
    return { title: `No places changed hands · ${asOf}`, detail: undefined };
  }
  const title = changed === 0 ? "No places changed hands" : `${placesWord(changed)} changed hands`;
  return { title, detail: [...parts, asOf].join(" · ") };
}

const AREA_STEP = 10;
const areaFormat = new Intl.NumberFormat("en-US", { maximumFractionDigits: 0 });

/** "≈ 40 km²", rounded to 10; "under 10 km²"; nothing when no land changed that way. */
function areaWords(km2: number): string | undefined {
  if (km2 <= 0) {
    return undefined;
  }
  if (km2 < AREA_STEP) {
    return `under ${AREA_STEP} km²`;
  }
  return `≈ ${areaFormat.format(Math.round(km2 / AREA_STEP) * AREA_STEP)} km²`;
}

function agreementWords({ agree, of }: ChangedPlace): string {
  return `${agree} of ${of} ${of === 1 ? "source" : "sources"}`;
}

const MS_PER_DAY = 86_400_000;
/** VIINA publishes about daily; past this many days without a new one, the line says so. */
const SILENT_DAYS = 3;

/** The always-visible line; `now` is the server's time, so a wrong device clock can't trip it. */
function ageLine(week: FrontWeek, now: Date): string {
  const newest = week.days.at(-1);
  if (newest === undefined) {
    return FRONT_FIXED_LINE;
  }
  const today = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate());
  const age = (today - Date.parse(`${newest.date}T00:00:00Z`)) / MS_PER_DAY;
  return age > SILENT_DAYS
    ? `${PLACES_NOT_LINES} VIINA has not published since ${dayLabel(newest.date)}.`
    : FRONT_FIXED_LINE;
}

export type { ChangedPlace, Direction, FrontAttribution, FrontDay, FrontWeek, Hold };
export {
  FRONT_AREA_NOTE,
  FRONT_FIXED_LINE,
  FRONT_LAYER_NAME,
  FRONT_REVISION_NOTE,
  FRONT_SOURCE_LINE,
  ageLine,
  agreementWords,
  areaWords,
  changeCodes,
  dayLabel,
  headline,
  holdOn,
  parseFrontWeek,
};
