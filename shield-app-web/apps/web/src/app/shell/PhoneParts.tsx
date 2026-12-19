import type { ReactElement } from "react";
import { use } from "react";

import { FilterChips } from "@/features/filters/FilterChips.tsx";
import { DaySlider } from "@/features/frontLine/DaySlider.tsx";
import { ReplayBar } from "@/features/replay/ReplayBar.tsx";

import { ArrivalToast } from "./ArrivalToast.tsx";
import { useLiveMap } from "./liveMapContext.ts";
import { MapNotices } from "./MapNotices.tsx";
import { MapStatStrip } from "./MapStatStrip.tsx";
import { RestingDetent } from "./sheetDetents.ts";
import { StatusCapsule } from "./StatusCapsule.tsx";

/**
 * The status capsule, and under it the time bar while replaying (or the front line layer's days), the filter chips, a severe live arrival's toast, the error banner when a load
 * fails (DESIGN.md §10.1), and the keys of the layers that are on.
 */
function PhoneTopStack(): ReactElement {
  const { query, setQuery, shown } = useLiveMap();
  // With the sheet up the map is short; the bar keeps one row of itself.
  const compact = use(RestingDetent) !== "peek";
  return (
    <>
      <StatusCapsule />
      <div className="pointer-events-none absolute inset-x-3 top-[4.25rem] z-20 flex flex-col gap-2 *:pointer-events-auto">
        <ReplayBar compact={compact} recordedSince={shown?.recordedSince} />
        {/* The front line layer's days, in the same slot: it is never shown while replaying. */}
        <DaySlider compact={compact} />
        <FilterChips query={query} onChange={setQuery} />
        {/* Clear of the map controls' column on the right. */}
        <ArrivalToast className="mr-14" />
        {/* Clear of the map controls' column on the right. */}
        <MapNotices className="mr-14" />
      </div>
    </>
  );
}

/** The full strip at the top of the sheet's body, from half height up (owner, 2026-11-19). */
function SheetStrip(): ReactElement {
  return (
    <div className="border-b border-hairline px-4 pb-3">
      <MapStatStrip />
    </div>
  );
}

export { PhoneTopStack, SheetStrip };
