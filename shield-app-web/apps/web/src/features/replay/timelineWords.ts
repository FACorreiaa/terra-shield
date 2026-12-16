import type { ClockZone } from "@/domain/freshness.ts";
import { relative } from "@/domain/freshness.ts";
import type { ReplayPosition } from "@/domain/replay.ts";
import { frameAt, recordBegins, replayTime } from "@/domain/replay.ts";

interface TimelineProps {
  bar: ReplayPosition;
  now: Date;
  /** Shield's first recorded minute, while its record is shorter than replay reaches (ADR 39). */
  recordedSince: string | undefined;
}

interface Words {
  time: string;
  ago: string;
  /** When Shield's record begins, for a time before it; undefined within it. */
  begins: string | undefined;
}

/** The time as the bar names it: "1 Dec, 14:00 UTC" and "3 h ago", and whether there is a record of it. */
function wordsAt({ bar, now, recordedSince }: TimelineProps, position: number, zone: ClockZone): Words {
  const at = frameAt({ ...bar, position });
  const begins = recordBegins(at, recordedSince);
  return {
    time: replayTime(at, zone),
    ago: relative(at, now),
    begins: begins === undefined ? undefined : replayTime(begins, zone),
  };
}

export type { TimelineProps };
export { wordsAt };
