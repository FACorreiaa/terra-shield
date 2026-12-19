import type { ReactElement } from "react";

import { FilterChips } from "@/features/filters/FilterChips.tsx";
import { FrontHeadline } from "@/features/frontLine/FrontHeadline.tsx";
import { useFrontLine } from "@/features/frontLine/frontLineContext.ts";
import { ProgressLine, StatusLine } from "@/features/monitor/StatusLine.tsx";

import { ArrivalToast } from "./ArrivalToast.tsx";
import { useLiveMap } from "./liveMapContext.ts";
import { MapNotices } from "./MapNotices.tsx";
import { MapStatStrip } from "./MapStatStrip.tsx";
import { useRetry } from "./useRetry.ts";

/**
 * What floats over the desktop map's top-left (DESIGN.md §10 shells, macOS): the stat strip with
 * the live dot and freshness, the front line headline while that layer is on, the filter chips under it, a severe live arrival's toast, the
 * error banner when a load fails, and the keys of the layers that are on.
 * The wrapper lets presses through to the map; only its parts take them.
 */
function MonitorHud(): ReactElement {
  const { query, setQuery, status, events, selectFront } = useLiveMap();
  const front = useFrontLine();
  const retry = useRetry();
  return (
    <div className="pointer-events-none absolute top-3 right-[calc(var(--map-inset-right,0px)+4.5rem)] left-[calc(248px+0.75rem)] z-10 flex flex-col items-start gap-2 *:pointer-events-auto">
      <section
        aria-label="Summary"
        className="relative flex w-[22rem] max-w-full flex-col gap-2 rounded-lg border border-hairline-strong px-4 pt-3 pb-2 shadow-floating material-floating contrast-more:bg-panel contrast-more:backdrop-filter-none"
      >
        <MapStatStrip />
        <StatusLine status={status} onRetry={retry} />
        <ProgressLine active={events.isFetching} />
      </section>
      {front.shown && front.day !== undefined ? (
        <section
          aria-label="Front line changes"
          className="relative flex w-[22rem] max-w-full flex-col rounded-lg border border-hairline-strong px-3 py-1 shadow-floating material-floating contrast-more:bg-panel contrast-more:backdrop-filter-none"
        >
          <FrontHeadline onOpen={selectFront} />
        </section>
      ) : undefined}
      <div className="max-w-full">
        <FilterChips query={query} onChange={setQuery} />
      </div>
      <ArrivalToast />
      {/* Each key's wrapper is as wide as the HUD: only the key takes presses, the rest is still the map. */}
      <MapNotices className="pointer-events-none! max-w-full *:pointer-events-auto" />
    </div>
  );
}

export { MonitorHud };
