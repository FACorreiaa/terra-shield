import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { MonitorBody } from "@/app/shell/MonitorBody.tsx";
import { useIsWide } from "@/app/shell/useBreakpoint.ts";
import { counted } from "@/domain/replay.ts";
import { useReplay } from "@/features/replay/replayContext.ts";

/**
 * Monitor (DESIGN.md §10.1): the events in view, most severe first. It is the sidebar's body on a
 * wide screen and the sheet's on a phone, where the sheet's header already names it.
 */
function MonitorSection(): ReactElement {
  const { shown, list } = useLiveMap();
  const title = useReplay().at === undefined ? "Live events" : "Replay";
  const wide = useIsWide();
  const count = counted(shown) === undefined ? "–" : `${list.length}${shown?.truncated === true ? "+" : ""}`;
  return (
    <section aria-label={title}>
      {wide ? (
        <div className="flex items-baseline justify-between px-4 py-3">
          <h1 className="text-title text-ink">{title}</h1>
          <span className="text-meta text-muted tabular-nums">{count}</span>
        </div>
      ) : undefined}
      <MonitorBody />
    </section>
  );
}

export const Route = createFileRoute("/_app/map")({ component: MonitorSection });
