import type { ReactElement } from "react";

import { ProgressLine, StatusLine } from "@/features/monitor/StatusLine.tsx";
import { cn } from "@/lib/utils.ts";

import { useLiveMap } from "./liveMapContext.ts";
import { MapStatStrip } from "./MapStatStrip.tsx";
import { usePage } from "./usePage.ts";
import { useRetry } from "./useRetry.ts";

/**
 * The desktop map's card: the stat strip over the live dot and freshness. An open country or saved
 * region has its own numbers in the sidebar, so the map's leave while it is open.
 */
function MapSummary(): ReactElement {
  const { status, events } = useLiveMap();
  const { country, regionId } = usePage();
  const retry = useRetry();
  const counts = country === undefined && regionId === undefined;
  return (
    <section
      aria-label="Summary"
      className={cn(
        "relative flex max-w-full flex-col gap-2 rounded-lg border border-hairline-strong px-4 shadow-floating material-floating contrast-more:bg-panel contrast-more:backdrop-filter-none",
        counts ? "w-[22rem] pt-3 pb-2" : "py-2",
      )}
    >
      {counts ? <MapStatStrip /> : undefined}
      <StatusLine status={status} onRetry={retry} />
      <ProgressLine active={events.isFetching} />
    </section>
  );
}

export { MapSummary };
