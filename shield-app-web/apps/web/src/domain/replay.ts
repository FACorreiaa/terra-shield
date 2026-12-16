/**
 * Replay (ADR 39): the map as it was at a past minute. A range is a fixed grid of frames in UTC, so
 * everyone scrubbing over the same days asks for the same minutes and the server's cache answers.
 */
import type { EventList, paths } from "@shield/api-client";

import type { EventQuery } from "./filters.ts";
import { DEFAULT_QUERY, toApiQuery } from "./filters.ts";
import type { ClockZone } from "./freshness.ts";
import { clock, day } from "./freshness.ts";
import type { LiveStatus } from "./liveStatus.ts";

type ReplayQuery = Omit<NonNullable<paths["/v1/replay"]["get"]["parameters"]["query"]>, "at">;

interface ReplayRange {
  id: "day" | "week" | "quarter";
  /** "24 h", "7 d", "90 d". */
  label: string;
  stepMs: number;
  /** One step in words, for the buttons: "10 minutes". */
  step: string;
  /** Steps from the oldest frame to the newest. */
  steps: number;
}

const MINUTE_MS = 60_000;
const TEN_MINUTES_MS = 600_000;
const HOUR_MS = 3_600_000;
const SIX_HOURS_MS = 21_600_000;

const DAY: ReplayRange = { id: "day", label: "24 h", stepMs: TEN_MINUTES_MS, step: "10 minutes", steps: 144 };
const WEEK: ReplayRange = { id: "week", label: "7 d", stepMs: HOUR_MS, step: "1 hour", steps: 168 };
/** Two steps short of 90 days: the server refuses older, and the edge moves while the bar is open. */
const QUARTER: ReplayRange = { id: "quarter", label: "90 d", stepMs: SIX_HOURS_MS, step: "6 hours", steps: 358 };
const REPLAY_RANGES: readonly ReplayRange[] = [DAY, WEEK, QUARTER];

/** Where the bar stands: `position` counts steps from the range's oldest frame, 0, to its newest. */
interface ReplayPosition {
  range: ReplayRange;
  /** The newest frame, ms since the epoch: fixed while the bar is open, so positions hold still. */
  newest: number;
  position: number;
}

function newestFrame(range: ReplayRange, now: Date): number {
  return Math.floor(now.getTime() / range.stepMs) * range.stepMs;
}

/** `position`, kept within the range. */
function clamped(range: ReplayRange, position: number): number {
  return Math.min(range.steps, Math.max(0, position));
}

/** Opens on the last 7 days, at the newest frame. */
function startReplay(now: Date): ReplayPosition {
  return { range: WEEK, newest: newestFrame(WEEK, now), position: WEEK.steps };
}

/** The minute `position` stands for. */
function frameAt({ range, newest, position }: ReplayPosition): Date {
  return new Date(newest - (range.steps - position) * range.stepMs);
}

/** Another range, at the frame nearest the one shown, or its oldest when that is further back. */
function withRange(from: ReplayPosition, range: ReplayRange, now: Date): ReplayPosition {
  const newest = newestFrame(range, now);
  const back = Math.round((newest - frameAt(from).getTime()) / range.stepMs);
  return { range, newest, position: clamped(range, range.steps - back) };
}

/**
 * The same time on a grid that ends at the newest frame now. A bar held open for hours, or kept while
 * another section was open, would otherwise end where it began, and its oldest frames fall past 90 days.
 */
function current(from: ReplayPosition, now: Date): ReplayPosition {
  return newestFrame(from.range, now) === from.newest ? from : withRange(from, from.range, now);
}

/**
 * Reset, in replay: only the filters replay applies. The resolved switch, its window and the heat
 * layer are the live map's, and come back with it as they were.
 */
function resetInReplay(query: EventQuery): EventQuery {
  const { types, minimumSeverity, kinds } = DEFAULT_QUERY;
  return { ...query, types, minimumSeverity, kinds };
}

/** The list's "Reset filters": every filter, or in replay only those replay applies. The country stays. */
function resetQuery(query: EventQuery, replaying: boolean): EventQuery {
  return replaying ? resetInReplay(query) : { ...DEFAULT_QUERY, country: query.country };
}

/** "1 Dec, 14:00 UTC", or "1 Dec, 15:00" on local time. */
function replayTime(at: Date, zone: ClockZone): string {
  return `${day(at, zone)}, ${clock(at, zone)}`;
}

/**
 * The filters as `/v1/replay` takes them. Every event it lists was active then, so the resolved
 * switch and its window mean nothing here: the server refuses the one and ignores the other.
 */
function toReplayQuery(query: EventQuery): ReplayQuery {
  const { status: _active, since: _window, ...filters } = toApiQuery(query);
  return filters;
}

/** The filters that count in replay: those, without the resolved switch and its window. */
function inReplay(query: EventQuery): EventQuery {
  const { includeResolved, windowSeconds } = DEFAULT_QUERY;
  return { ...query, includeResolved, windowSeconds };
}

/**
 * When Shield's record begins, when `asOf` is before it (ADR 39): an empty frame then means nobody was
 * recording, never that nothing was active. Undefined live, within the record, and once it covers 90 days.
 */
function recordBegins(asOf: string | Date | undefined, recordedSince: string | undefined): Date | undefined {
  if (asOf === undefined || recordedSince === undefined) {
    return undefined;
  }
  const begins = new Date(recordedSince);
  return new Date(asOf) < begins ? begins : undefined;
}

/** The answer, where its events can be counted: before Shield's record they are unknown, not zero. */
function counted(answer: EventList | undefined): EventList | undefined {
  return recordBegins(answer?.asOf, answer?.recordedSince) === undefined ? answer : undefined;
}

/** The server's clock, to the minute, from its `Date` header: for a browser whose clock runs ahead. */
function serverMinute(header: string | null): Date | undefined {
  const at = header === null ? Number.NaN : Date.parse(header);
  return Number.isNaN(at) ? undefined : new Date(Math.floor(at / MINUTE_MS) * MINUTE_MS);
}

interface ReplayLoad {
  /** The minute the map shows, from the answer itself; undefined before the first one. */
  asOf: string | undefined;
  loading: boolean;
  offline: boolean;
  zone: ClockZone;
}

function replayWords({ asOf, loading, offline, zone }: ReplayLoad): string {
  const time = asOf === undefined ? undefined : replayTime(new Date(asOf), zone);
  if (offline) {
    return time === undefined ? "Offline" : `Offline · ${time}`;
  }
  if (time !== undefined) {
    return `Replay · ${time}`;
  }
  return loading ? "Loading replay…" : "Replay · no data yet";
}

/** The status capsule while replaying: always in `warning`, never live, dated by what the map shows. */
function replayStatus(load: ReplayLoad): LiveStatus {
  return { text: replayWords(load), dot: "warning", warns: true, retry: load.offline, live: false };
}

export type { ReplayPosition, ReplayQuery, ReplayRange };
export {
  clamped,
  counted,
  current,
  frameAt,
  inReplay,
  recordBegins,
  REPLAY_RANGES,
  replayStatus,
  resetInReplay,
  resetQuery,
  replayTime,
  serverMinute,
  startReplay,
  toReplayQuery,
  withRange,
};
