import { useEffect } from "react";

import { useLiveMap } from "./liveMapContext.ts";
import { useIsWide } from "./useBreakpoint.ts";

/**
 * Sources and Settings on a phone take the sheet, which would otherwise keep showing an open event,
 * aircraft or front line day over them: each closes, replacing the entry, so Back and Done return to them. On a
 * desktop the page sits in the sidebar and the inspector keeps the selection.
 */
function useSheetPage(): void {
  const { selectedId, select, aircraftHex, selectAircraft, frontDate, selectFront } = useLiveMap();
  const wide = useIsWide();
  useEffect(() => {
    if (!wide && selectedId !== undefined) {
      select(undefined);
    }
  }, [wide, selectedId, select]);
  useEffect(() => {
    if (!wide && aircraftHex !== undefined) {
      selectAircraft(undefined);
    }
  }, [wide, aircraftHex, selectAircraft]);
  useEffect(() => {
    if (!wide && frontDate !== undefined) {
      selectFront(undefined);
    }
  }, [wide, frontDate, selectFront]);
}

export { useSheetPage };
