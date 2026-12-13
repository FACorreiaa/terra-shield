import { CloudFog } from "lucide-react";
import type { ReactElement } from "react";

import { ASH_NOTE, ashHeadline } from "@/domain/ash.ts";
import { useNeverLoaded } from "@/features/sources/useSources.ts";
import { cn } from "@/lib/utils.ts";

import type { Ash } from "./useAsh.ts";

const PART = " · ";

/**
 * The ash layer's key, under the map's notices while the layer is on, as the conflicts' key is: how
 * many advisories are in view, and always what they are. A failed load says so here.
 */
function AshLegend({ ash }: { ash: Ash }): ReactElement {
  const { list, failed } = ash;
  const noData = useNeverLoaded("vaac-washington");
  const headline = ashHeadline({ count: list?.events.length, failed, noData });
  return (
    <div
      data-ash-legend
      className="flex w-fit max-w-[min(100%,22.5rem)] flex-col gap-1 rounded-md border border-hairline-strong px-3 py-2 shadow-floating material-floating contrast-more:bg-panel contrast-more:backdrop-filter-none"
    >
      <span className={cn("flex items-start gap-2 text-meta font-semibold", failed ? "text-warning" : "text-ink")}>
        <CloudFog className="mt-0.5 size-3 shrink-0" strokeWidth={2.5} aria-hidden />
        <span>
          {headline.split(PART).map((part, index) => (
            <span key={part} className="whitespace-nowrap">
              {index === 0 ? part : `${PART}${part}`}
            </span>
          ))}
        </span>
      </span>
      <span className="text-meta text-muted">{ASH_NOTE}</span>
      {/* A failure is announced once; the count itself stays quiet as the map moves. */}
      <output className="sr-only">{failed ? headline : ""}</output>
    </div>
  );
}

export { AshLegend };
