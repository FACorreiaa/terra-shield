import { Globe, Pentagon, RectangleHorizontal } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import type { ReactElement } from "react";
import { useCallback } from "react";

import type { RegionArea } from "@/domain/regions.ts";
import { cn } from "@/lib/utils.ts";

import { CountryChoice } from "./CountryChoice.tsx";
import type { AreaWay } from "./regionOverlay.ts";
import { areaWords } from "./regionWords.ts";

const WAYS: readonly { way: AreaWay; label: string; icon: LucideIcon }[] = [
  { way: "country", label: "A country", icon: Globe },
  { way: "box", label: "Draw a box", icon: RectangleHorizontal },
  { way: "polygon", label: "Draw a shape", icon: Pentagon },
];

const TILE =
  "flex min-h-16 flex-col items-center justify-center gap-1 rounded-sm border px-1 text-center text-meta focus-visible:outline-2 focus-visible:outline-accent";

interface AreaPickerProps {
  way: AreaWay;
  area: RegionArea | undefined;
  onWay: (way: AreaWay) => void;
  onCountry: (area: RegionArea, name: string) => void;
  onDraw: () => void;
}

function WayButton({
  way,
  label,
  icon: WayIcon,
  on,
  onWay,
}: (typeof WAYS)[number] & { on: boolean; onWay: (way: AreaWay) => void }): ReactElement {
  const click = useCallback(() => {
    onWay(way);
  }, [way, onWay]);
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={click}
      className={cn(
        TILE,
        on ? "border-accent/60 bg-raised text-ink" : "border-hairline-strong text-muted hover:bg-ink/5",
      )}
    >
      <WayIcon aria-hidden className="size-5" />
      {label}
    </button>
  );
}

/**
 * Where the region is (DESIGN.md §10.4): a country, or a box or shape drawn on the map. A drawn
 * region takes events by where they are centred; a country, by the countries they touch.
 */
function AreaPicker({ way, area, onWay, onCountry, onDraw }: AreaPickerProps): ReactElement {
  // The area chosen this way; one chosen another way is replaced when this one is.
  const chosen = area?.kind === way ? area : undefined;
  return (
    <fieldset className="flex min-w-0 flex-col gap-3">
      <legend className="mb-3 text-micro text-muted uppercase">Area</legend>
      <div className="grid grid-cols-3 gap-2">
        {WAYS.map((entry) => (
          <WayButton
            key={entry.way}
            way={entry.way}
            label={entry.label}
            icon={entry.icon}
            on={way === entry.way}
            onWay={onWay}
          />
        ))}
      </div>
      {chosen === undefined ? undefined : (
        <p className="text-body text-ink">
          <span className="text-muted">Chosen: </span>
          {areaWords(chosen)}
        </p>
      )}
      {way === "country" ? (
        <CountryChoice onChoose={onCountry} />
      ) : (
        <button
          type="button"
          onClick={onDraw}
          className="inline-flex min-h-11 items-center self-start rounded-pill border border-accent/60 px-4 text-body font-semibold text-accent hover:bg-accent/10 focus-visible:outline-2 focus-visible:outline-accent"
        >
          {chosen === undefined ? "Draw on the map" : "Draw again"}
        </button>
      )}
    </fieldset>
  );
}

export { AreaPicker };
