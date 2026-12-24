import { Crosshair } from "lucide-react";
import type { ReactElement } from "react";

import { WrappingParts } from "@/components/WrappingParts.tsx";
import { CONFLICT_NOTE, conflictDeathLines, conflictHeadline } from "@/domain/conflicts.ts";
import { useNeverLoaded } from "@/features/sources/useSources.ts";
import { cn } from "@/lib/utils.ts";

import type { Conflicts } from "./useConflicts.ts";

/**
 * The conflicts layer's key, under the map's notices while the layer is on (`ConflictLegend`,
 * MapScreen.swift): how many are in view and how many died, and always that these are monthly research estimates.
 * A failed load says so here, not in the events' banner.
 */
function ConflictLegend({ conflicts }: { conflicts: Conflicts }): ReactElement {
  const { list, failed } = conflicts;
  const noData = useNeverLoaded("ucdp");
  const headline = conflictHeadline({ list, failed, noData });
  const deaths = failed ? [] : conflictDeathLines(list?.conflictDeaths);
  return (
    <div
      data-conflict-legend
      className="flex w-fit max-w-[min(100%,22.5rem)] flex-col gap-1 rounded-md border border-hairline-strong px-3 py-2 shadow-floating material-floating contrast-more:bg-panel contrast-more:backdrop-filter-none"
    >
      <span className={cn("flex items-start gap-2 text-meta font-semibold", failed ? "text-warning" : "text-ink")}>
        <Crosshair className="mt-0.5 size-3 shrink-0" strokeWidth={2.5} aria-hidden />
        {/* Wraps between parts only, as the heat key does. */}
        <span>
          <WrappingParts text={headline} />
        </span>
      </span>
      {deaths.map((line) => (
        <span key={line} className="text-meta text-ink">
          {line}
        </span>
      ))}
      <span className="text-meta text-muted">{CONFLICT_NOTE}</span>
      {/* A failure is announced once; the count itself stays quiet as the map moves. */}
      <output className="sr-only">{failed ? headline : ""}</output>
    </div>
  );
}

export { ConflictLegend };
