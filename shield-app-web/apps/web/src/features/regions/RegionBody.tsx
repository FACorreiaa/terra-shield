import type { EventList } from "@shield/api-client";
import type { UseQueryResult } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { EmptyState } from "@/components/EmptyState.tsx";
import { StatStrip } from "@/features/monitor/StatStrip.tsx";

import { RegionEvents } from "./RegionEvents.tsx";
import { regionCells } from "./regionWords.ts";
import type { RegionView } from "./useRegionEvents.ts";

/** The region's answer, asked for once by its page. */
interface RegionBodyProps {
  query: UseQueryResult<EventList>;
  view: RegionView | undefined;
}

function RegionContent({ query, view }: RegionBodyProps): ReactElement {
  const { selectedId, choose, now } = useLiveMap();
  const retry = useCallback(() => {
    void query.refetch();
  }, [query]);
  if (view === undefined) {
    return query.isError ? (
      <div role="alert" className="flex flex-col items-start gap-2 rounded-md bg-danger/10 px-3 py-3">
        <p className="text-body text-ink">Couldn’t load this region’s events.</p>
        <button
          type="button"
          onClick={retry}
          className="min-h-11 rounded-sm px-2 text-body font-semibold text-accent hover:underline"
        >
          Retry
        </button>
      </div>
    ) : (
      <p className="text-body text-muted">Loading…</p>
    );
  }
  if (view.events.length === 0) {
    return (
      <EmptyState>
        <p className="text-headline font-semibold text-ink">No active events in this region from covered sources</p>
        <p className="text-body text-muted">Absence of data is not safety.</p>
      </EmptyState>
    );
  }
  return (
    <>
      {view.summary.isLowerBound ? (
        <p className="text-meta text-muted">
          More events matched than the server sends at once; the counts are at least these.
        </p>
      ) : undefined}
      <RegionEvents events={view.events} selectedId={selectedId} onSelect={choose} now={now} />
    </>
  );
}

/** The region's strip, then its events or why there are none: loading, failed, or nothing active. */
function RegionBody({ query, view }: RegionBodyProps): ReactElement {
  return (
    <>
      <StatStrip cells={regionCells(view?.summary)} />
      <RegionContent query={query} view={view} />
    </>
  );
}

export { RegionBody };
