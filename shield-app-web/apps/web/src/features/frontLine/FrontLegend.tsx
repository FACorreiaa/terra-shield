import { LandPlot } from "lucide-react";
import type { ReactElement } from "react";

import { FRONT_CONTESTED_LABEL, FRONT_FIXED_LINE, FRONT_LAYER_NAME, ageLine } from "@/domain/frontLine.ts";
import { useServerNow } from "@/lib/serverClock.ts";
import { cn } from "@/lib/utils.ts";

import type { FrontLine } from "./frontLineContext.ts";
import { useFrontLine } from "./frontLineContext.ts";

/** The legend's first line: the layer's name, or what is wrong with it. */
function title({ failed, notYet, loading, stale }: FrontLine): string {
  if (failed) {
    return "Front line changes didn’t load";
  }
  if (notYet) {
    return "Front line changes · no data yet";
  }
  if (loading) {
    return "Front line changes · loading…";
  }
  if (stale) {
    return "Front line changes · no current data";
  }
  return FRONT_LAYER_NAME;
}

const SWATCH = "inline-block size-3 shrink-0 rounded-[2px] border";
// Each swatch is a place as the map draws it: the layer's colour tokens at the layer's alpha tokens.
const HELD =
  "border-front-border bg-[color-mix(in_srgb,var(--color-front-held)_calc(var(--alpha-front-held)*100%),transparent)]";
const CONTESTED =
  "border-front-border bg-[repeating-linear-gradient(45deg,var(--color-front-contested)_0_1.5px,transparent_1.5px_4px)]";
const TO_RUSSIA =
  "border-front-to-russia bg-[color-mix(in_srgb,var(--color-front-to-russia)_calc(var(--alpha-front-changed)*100%),transparent)]";
const TO_UKRAINE =
  "border-front-to-ukraine bg-[color-mix(in_srgb,var(--color-front-to-ukraine)_calc(var(--alpha-front-changed)*100%),transparent)]";

function Swatch({ className, label }: { className: string; label: string }): ReactElement {
  return (
    <li className="flex items-center gap-2">
      <span className={cn(SWATCH, className)} aria-hidden />
      {label}
    </li>
  );
}

/**
 * The layer's key, under the map's notices while it is on (spec §6.2): what each look means, the
 * fixed line that it shows places and runs a day behind, and VIINA's licence notice.
 */
function FrontLegend({ front }: { front: FrontLine }): ReactElement {
  const now = useServerNow();
  const { week, failed, retry, stale } = front;
  const line = week === undefined ? FRONT_FIXED_LINE : ageLine(week, now, stale);
  const heading = title(front);
  return (
    <div
      data-front-legend
      className="flex w-fit max-w-[min(100%,22.5rem)] flex-col gap-1.5 rounded-md border border-hairline-strong px-3 py-2 shadow-floating material-floating contrast-more:bg-panel contrast-more:backdrop-filter-none"
    >
      <span className={cn("flex items-start gap-2 text-meta font-semibold", failed ? "text-warning" : "text-ink")}>
        <LandPlot className="mt-0.5 size-3 shrink-0" strokeWidth={2.5} aria-hidden />
        <span>{heading}</span>
      </span>
      {failed ? (
        <button
          type="button"
          onClick={retry}
          className="-my-1 min-h-11 w-fit rounded-sm px-2 text-meta font-semibold text-accent hover:bg-accent/10 focus-visible:outline-2 focus-visible:outline-accent"
        >
          Retry
        </button>
      ) : undefined}
      <ul className="grid grid-cols-2 gap-x-3 gap-y-1 text-meta text-muted">
        <Swatch className={HELD} label="Held by Russia" />
        <Swatch className={CONTESTED} label={FRONT_CONTESTED_LABEL} />
        <Swatch className={TO_RUSSIA} label="Changed to Russia" />
        <Swatch className={TO_UKRAINE} label="Changed to Ukraine" />
      </ul>
      <span className="text-meta text-muted">{line}</span>
      {week === undefined ? undefined : (
        <a
          href={week.attribution.licenseUrl}
          target="_blank"
          rel="noreferrer"
          className="text-micro text-muted underline decoration-hairline-strong underline-offset-2 hover:text-ink"
        >
          {week.attribution.notice}
        </a>
      )}
      {/* A failure is announced once; the rest stays quiet. */}
      <output className="sr-only">{failed ? heading : ""}</output>
    </div>
  );
}

/** The legend in the map's notices, only while the layer is on; `className` as the other notices take it. */
function FrontNotice({ className }: { className?: string | undefined }): ReactElement | undefined {
  const front = useFrontLine();
  return front.shown ? (
    <div className={className}>
      <FrontLegend front={front} />
    </div>
  ) : undefined;
}

export { FrontLegend, FrontNotice };
