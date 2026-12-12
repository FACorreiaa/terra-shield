import type { ReactElement, ReactNode } from "react";
import { useState } from "react";

import { BottomSheet } from "./BottomSheet.tsx";
import type { Insets } from "./insets.ts";
import { useLiveMap } from "./liveMapContext.ts";
import { PhoneTopStack } from "./PhoneParts.tsx";
import { SheetBody } from "./SheetBody.tsx";
import type { Detent } from "./sheetDetents.ts";
import { RestingDetent, SheetDetentSetter } from "./sheetDetents.ts";
import { SheetHeader } from "./SheetHeader.tsx";
import { usePhoneInsets } from "./usePhoneInsets.ts";
import { useSearchDetent } from "./useSearchDetent.ts";

interface MobileChromeProps {
  /** The open section's body (the route), shown in the sheet. */
  children: ReactNode;
  onInsets: (insets: Insets) => void;
}

/**
 * The phone shell's chrome (< 1024 px, DESIGN.md §10 shells after Main.dc.html): the status capsule
 * and the filter chips on top and the sheet with three detents. Selecting an event lifts the sheet
 * to medium to show it; searching opens it to large.
 */
function MobileChrome({ children, onInsets }: MobileChromeProps): ReactElement {
  // An event or an aircraft: either lifts the sheet to show its detail.
  const { selectedId: eventId, aircraftHex } = useLiveMap();
  const selectedId = eventId ?? aircraftHex;
  // A shared link opens with its event at half height, as a selection made here would.
  const [detent, setDetent] = useState<Detent>(selectedId === undefined ? "peek" : "medium");
  const [shownId, setShownId] = useState(selectedId);

  // A new selection lifts the sheet from peek so the event shows (adjusted during render, not in an effect).
  if (selectedId !== shownId) {
    setShownId(selectedId);
    if (selectedId !== undefined && detent === "peek") {
      setDetent("medium");
    }
  }
  useSearchDetent(detent, setDetent, selectedId);

  const rest = usePhoneInsets(onInsets, detent);

  return (
    <RestingDetent value={detent}>
      <SheetDetentSetter value={setDetent}>
        <PhoneTopStack />
        <BottomSheet label="Events" Header={SheetHeader} detent={detent} onDetentChange={setDetent} onRest={rest}>
          <SheetBody>{children}</SheetBody>
        </BottomSheet>
      </SheetDetentSetter>
    </RestingDetent>
  );
}

export { MobileChrome };
