import type { ReactElement } from "react";
import { use, useCallback, useEffect } from "react";

import type { GeoBox } from "@/domain/geo.ts";
import { dayInWeek } from "@/features/frontLine/frontDay.ts";
import { FrontDetail } from "@/features/frontLine/FrontDetail.tsx";
import { useFrontLine } from "@/features/frontLine/frontLineContext.ts";
import { fitBox } from "@/features/map/fitBox.ts";
import { whenChromeRests } from "@/features/map/mapInsets.ts";

import { useLiveMap } from "./liveMapContext.ts";
import { SheetDetentSetter } from "./sheetDetents.ts";

/** A place is framed with room around it, close enough to see its neighbours' shapes. */
const PLACE_FIT = { breathingRoom: 32, maxZoom: 11 } as const;

/**
 * A front line day's changes in the inspector or the sheet. Closes itself when the layer stops
 * showing (switched off, or Replay started: spec Review Focus 5) or the day leaves the week.
 */
function SelectedFront({ date }: { date: string }): ReactElement | undefined {
  const { map, selectFront } = useLiveMap();
  const { shown, week } = useFrontLine();
  const setDetent = use(SheetDetentSetter);
  // Also gone when a refetch drops the week: the detail would be blank with no way to close it.
  const gone = !dayInWeek(week, date);
  useEffect(() => {
    if (!shown || gone) {
      selectFront(undefined);
    }
  }, [shown, gone, selectFront]);
  const close = useCallback(() => {
    selectFront(undefined);
  }, [selectFront]);
  const centre = useCallback(
    (box: GeoBox) => {
      if (map === undefined) {
        return;
      }
      setDetent?.("medium");
      whenChromeRests(() => {
        fitBox(map, box, PLACE_FIT);
      });
    },
    [map, setDetent],
  );
  return <FrontDetail date={date} onClose={close} onCentre={centre} />;
}

export { SelectedFront };
