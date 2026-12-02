import { X } from "lucide-react";
import type { ReactElement } from "react";

import { relative } from "@/domain/freshness.ts";
import type { Region } from "@/domain/regions.ts";

import { areaWords, filterWords } from "./regionWords.ts";

/** Focusable from script, so opening a region puts keyboard focus on its name. */
const REGION_HEADING = "data-region-heading";

interface RegionHeaderProps {
  region: Region;
  /** When the server answered, for "Updated 2 min ago"; undefined while loading. */
  answeredAt: string | undefined;
  /** The minute's refresh failed: the numbers below are older. */
  refreshFailed: boolean;
  now: Date;
  onClose: () => void;
}

/** The region's name, where it is and what it shows, how fresh the numbers are, and Close. */
function RegionHeader({ region, answeredAt, refreshFailed, now, onClose }: RegionHeaderProps): ReactElement {
  const age = answeredAt === undefined ? undefined : relative(new Date(answeredAt), now);
  return (
    <header className="flex flex-col gap-1">
      <div className="flex items-start gap-2">
        <h2
          tabIndex={-1}
          data-region-heading
          className="min-w-0 flex-1 pt-2 text-title break-words text-ink outline-none"
        >
          {region.name}
        </h2>
        <button
          type="button"
          aria-label={`Close ${region.name}`}
          title="Close (Esc)"
          onClick={onClose}
          className="-mr-2 flex size-11 shrink-0 items-center justify-center rounded-sm text-muted hover:bg-ink/8 hover:text-ink focus-visible:outline-2 focus-visible:outline-accent"
        >
          <X className="size-4" aria-hidden />
        </button>
      </div>
      {/* A region named for its country says it once. */}
      {areaWords(region.area) === region.name ? undefined : (
        <p className="text-meta text-ink">{areaWords(region.area)}</p>
      )}
      <p className="text-meta text-muted">{filterWords(region.filters)}</p>
      <output className="block text-meta text-warning">
        {refreshFailed && age !== undefined ? `The region couldn’t be refreshed. Showing data from ${age}.` : undefined}
      </output>
      {!refreshFailed && age !== undefined ? <p className="text-meta text-muted">{`Updated ${age}`}</p> : undefined}
    </header>
  );
}

export { REGION_HEADING, RegionHeader };
