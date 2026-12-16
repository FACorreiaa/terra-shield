import type { ReactElement } from "react";
import { useCallback, useRef, useState } from "react";

import type { SavedFilters } from "@/domain/filterStore.ts";
import type { ClockZone } from "@/domain/freshness.ts";
import { useAlertState } from "@/features/alerts/alertStore.ts";
import { savedFilters, useSavedFilters } from "@/features/filters/filterPrefs.ts";
import type { MapPrefs } from "@/features/map/mapPrefs.ts";
import { mapPrefs, useMapPrefs } from "@/features/map/mapPrefs.ts";
import { useRegions } from "@/features/regions/regionStore.ts";

import { clearLocalData } from "./localData.ts";
import { timePrefs, useClockZone } from "./timePrefs.ts";

/** What Clear left behind: while the choices are still these, "Cleared" stays true. */
interface Cleared {
  filters: SavedFilters;
  map: MapPrefs;
  zone: ClockZone;
}

const BUTTON =
  "inline-flex min-h-11 items-center rounded-sm px-4 text-body font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent";

/** "Cleared", until a choice changes again here or in another tab. */
function useClearedLine(cleared: Cleared | undefined): string {
  const filters = useSavedFilters();
  const map = useMapPrefs();
  const zone = useClockZone();
  const regions = useRegions();
  const { alerts } = useAlertState();
  const empty = regions.length === 0 && alerts.length === 0;
  const still =
    cleared !== undefined && cleared.filters === filters && cleared.map === map && cleared.zone === zone && empty;
  return still
    ? "Cleared. Saved regions and alerts are gone; filters, the heat, conflict and ash layers, the map projection and local time are back to their defaults."
    : "";
}

/**
 * Clear, asked once in place before it happens: it can't be undone, but it only resets choices, so
 * no dialog stands in the way. Focus starts on Cancel, so a held Enter never clears, and goes back
 * to the button that asked when the question goes.
 */
function ClearLocalData(): ReactElement {
  const [asking, setAsking] = useState(false);
  const [cleared, setCleared] = useState<Cleared>();
  const again = useRef<HTMLButtonElement>(null);
  const line = useClearedLine(cleared);
  const ask = useCallback(() => {
    setAsking(true);
  }, []);
  const close = useCallback(() => {
    setAsking(false);
    requestAnimationFrame(() => {
      again.current?.focus();
    });
  }, []);
  const clear = useCallback(() => {
    clearLocalData();
    setCleared({ filters: savedFilters(), map: mapPrefs(), zone: timePrefs().zone });
    close();
  }, [close]);
  return (
    <div className="flex flex-col items-start gap-3">
      {asking ? (
        <fieldset className="flex flex-col gap-3">
          <legend className="mb-3 text-body text-ink">
            Clear your saved regions and their alerts, filters, the heat, conflict and ash layers, the map projection
            and the choice of local time or UTC in this browser? This can’t be undone.
          </legend>
          <div className="flex gap-2">
            <button type="button" onClick={clear} className={`${BUTTON} bg-danger text-on-accent`}>
              Clear
            </button>
            {/* oxlint-disable-next-line jsx-a11y/no-autofocus -- the question replaces the button that asked it */}
            <button type="button" autoFocus onClick={close} className={`${BUTTON} text-accent hover:underline`}>
              Cancel
            </button>
          </div>
        </fieldset>
      ) : (
        <button
          ref={again}
          type="button"
          onClick={ask}
          className={`${BUTTON} border border-hairline-strong text-ink hover:bg-ink/8`}
        >
          Clear saved settings
        </button>
      )}
      <output className="text-meta text-muted">{line}</output>
    </div>
  );
}

export { ClearLocalData };
