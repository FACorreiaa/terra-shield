import type { ReactElement } from "react";

import { ProgressLine, StatusLine } from "@/features/monitor/StatusLine.tsx";
import { useReplay } from "@/features/replay/replayContext.ts";

import { Brand } from "./Brand.tsx";
import { useLiveMap } from "./liveMapContext.ts";
import { SettingsButton } from "./SourcesSheetParts.tsx";
import { useRetry } from "./useRetry.ts";

/** The top capsule: nav mark, the live dot, how fresh the map's data is, and Settings (DESIGN.md §10 shells). */
function StatusCapsule(): ReactElement {
  const { status, events } = useLiveMap();
  const retry = useRetry();
  const replaying = useReplay().at !== undefined;
  return (
    <header className="absolute inset-x-3 top-3 z-20 flex h-11 items-center justify-between gap-3 rounded-pill border border-hairline-strong pr-1 pl-2 shadow-floating material-floating contrast-more:bg-panel contrast-more:backdrop-filter-none">
      {/* The offline line and Retry, and replay's time, need the room; the mark alone still leads home. */}
      <Brand compact={status.retry || replaying} />
      <div className="flex min-w-0 items-center gap-1">
        <StatusLine status={status} onRetry={retry} />
        <SettingsButton />
      </div>
      <ProgressLine active={events.isFetching} />
    </header>
  );
}

export { StatusCapsule };
