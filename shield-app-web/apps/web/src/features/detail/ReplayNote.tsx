import type { HazardEvent } from "@shield/api-client";
import type { ReactElement } from "react";

import { replayTime } from "@/domain/replay.ts";
import { SeverityBadge } from "@/features/events/SeverityBadge.tsx";
import { useClockZone } from "@/features/settings/timePrefs.ts";

import { Eyebrow } from "./Eyebrow.tsx";

/** The event in the frame the map shows. */
interface ReplayedEvent {
  /** The frame's minute. */
  asOf: string;
  /** The event as it was then; undefined when the frame doesn't list it (in a cluster, filtered, not begun). */
  event: HazardEvent | undefined;
}

/** While replaying: the event's severity at that minute, and that the page below it is today's. */
function ReplayNote({ replayed: { asOf, event } }: { replayed: ReplayedEvent }): ReactElement {
  const zone = useClockZone();
  return (
    <section
      aria-label="In replay"
      className="flex flex-col gap-2 rounded-sm border border-hairline bg-raised/50 p-3 text-meta text-muted"
    >
      <Eyebrow>{`Replay · ${replayTime(new Date(asOf), zone)}`}</Eyebrow>
      {event === undefined ? (
        <p>This page shows the event as it is now.</p>
      ) : (
        <>
          <SeverityBadge
            severity={event.severity}
            sourceSeverity={event.sourceSeverity}
            provisional={event.severityProvisional}
          />
          <p>Its severity then. The rest of this page is as it is now.</p>
        </>
      )}
    </section>
  );
}

export type { ReplayedEvent };
export { ReplayNote };
