import type { ReactElement } from "react";
import { useCallback } from "react";

import { SelectedAircraft } from "@/features/flights/SelectedAircraft.tsx";

import { useLiveMap } from "./liveMapContext.ts";
import { SelectedEvent } from "./SelectedEvent.tsx";
import { SelectedFront } from "./SelectedFront.tsx";
import { useFocusOnOpen, useTopOnReplace } from "./useDetailFocus.ts";

/** The selection's detail, an event's, an aircraft's or a front line day's, for the inspector and the sheet alike. */
function SelectedDetail(): ReactElement | undefined {
  const { selectedId, selected, aircraftHex, selectAircraft, frontDate } = useLiveMap();
  const shown = selectedId ?? aircraftHex ?? (frontDate === undefined ? undefined : `front ${frontDate}`);
  useTopOnReplace(shown);
  useFocusOnOpen(shown !== undefined && selected === undefined ? `${shown} loading` : shown);
  const closeAircraft = useCallback(() => {
    selectAircraft(undefined);
  }, [selectAircraft]);
  if (frontDate !== undefined) {
    return <SelectedFront date={frontDate} />;
  }
  return aircraftHex === undefined ? <SelectedEvent /> : <SelectedAircraft onClose={closeAircraft} />;
}

export { SelectedDetail };
