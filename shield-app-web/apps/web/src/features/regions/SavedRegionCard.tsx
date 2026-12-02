import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { relative } from "@/domain/freshness.ts";
import type { Region } from "@/domain/regions.ts";
import { SeverityBadge } from "@/features/events/SeverityBadge.tsx";

import { RegionThumbnail } from "./RegionThumbnail.tsx";
import { areaWords, cardCounts } from "./regionWords.ts";
import type { RegionView } from "./useRegionEvents.ts";

const NO_EVENT = {};
const NONE: readonly never[] = [];

interface SavedRegionCardProps {
  region: Region;
  view: RegionView | undefined;
  now: Date;
}

/**
 * A saved region (DESIGN.md §10.4): its map, the highest severity at the top right, its counts and
 * the last event to change. The link reads the name; the rest follows in order.
 */
function SavedRegionCard({ region, view, now }: SavedRegionCardProps): ReactElement {
  const summary = view?.summary;
  const latest = summary?.latest;
  const params = useMemo(() => ({ regionId: region.id }), [region.id]);
  return (
    <li>
      <Link
        to="/saved/$regionId"
        params={params}
        search={NO_EVENT}
        data-region-card={region.id}
        className="flex flex-col gap-2 rounded-md p-2 hover:bg-ink/5 focus-visible:outline-2 focus-visible:outline-accent"
      >
        <span className="relative block">
          <RegionThumbnail area={region.area} events={view?.events ?? NONE} />
          {summary?.highest === undefined ? undefined : (
            <span className="absolute top-2 right-2">
              <SeverityBadge severity={summary.highest} />
            </span>
          )}
        </span>
        <span className="flex min-w-0 flex-col gap-0.5">
          <span className="truncate text-headline font-semibold text-ink">{region.name}</span>
          {areaWords(region.area) === region.name ? undefined : (
            <span className="truncate text-meta text-muted">{areaWords(region.area)}</span>
          )}
          <span className="text-meta text-ink tabular-nums">{cardCounts(summary)}</span>
          {latest === undefined ? undefined : (
            <span className="truncate text-meta text-muted">
              Updated {relative(new Date(latest.updatedAt), now)} · {latest.title}
            </span>
          )}
        </span>
      </Link>
    </li>
  );
}

export { SavedRegionCard };
