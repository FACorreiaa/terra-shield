import { Link } from "@tanstack/react-router";
import { Plus } from "lucide-react";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { EmptyState } from "@/components/EmptyState.tsx";
import { MAX_REGIONS, sortRegions } from "@/domain/regions.ts";

import { useRegions } from "./regionStore.ts";
import { WorldOutlineDefs } from "./RegionThumbnail.tsx";
import { SavedRegionCard } from "./SavedRegionCard.tsx";
import { useRegionsEvents } from "./useRegionEvents.ts";

const NO_EVENT = {};
const ADD =
  "inline-flex min-h-11 items-center gap-1.5 self-start rounded-pill bg-accent px-4 text-body font-semibold text-on-accent hover:bg-accent/90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent";

function AddRegion(): ReactElement {
  return (
    <Link to="/saved/new" search={NO_EVENT} className={ADD} data-add-region>
      <Plus aria-hidden className="size-4" strokeWidth={2.5} />
      Add region
    </Link>
  );
}

/**
 * Saved regions (`/saved`, key 3; DESIGN.md §10.4): each region's card, the most severe first and
 * then by name. Kept in this browser only; at most 25.
 */
function SavedRegionsView({ now }: { now: Date }): ReactElement {
  const regions = useRegions();
  const views = useRegionsEvents(regions);
  const sorted = useMemo(
    () =>
      sortRegions(
        regions.map((region, index) => ({ region, view: views[index], highest: views[index]?.summary.highest })),
      ),
    [regions, views],
  );
  if (regions.length === 0) {
    return (
      <EmptyState>
        <p className="text-headline font-semibold text-ink">Watch the places that matter to you</p>
        <p className="text-body text-muted">
          Save a country, or draw an area on the map, to see what is active there at a glance.
        </p>
        <AddRegion />
      </EmptyState>
    );
  }
  const full = regions.length >= MAX_REGIONS;
  return (
    <div className="flex flex-col gap-3 px-2 py-3">
      <WorldOutlineDefs />
      <ul className="flex flex-col gap-1">
        {sorted.map(({ region, view }) => (
          <SavedRegionCard key={region.id} region={region} view={view} now={now} />
        ))}
      </ul>
      <div className="flex flex-col gap-2 px-2">
        {full ? (
          <p className="text-meta text-muted">
            {MAX_REGIONS} regions are saved, the most this browser keeps. Delete one to add another.
          </p>
        ) : (
          <AddRegion />
        )}
        <p className="text-meta text-muted">Saved regions are kept in this browser only.</p>
      </div>
    </div>
  );
}

export { SavedRegionsView };
