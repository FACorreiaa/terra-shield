import { useCallback, useLayoutEffect, useRef } from "react";

import type { Insets } from "./insets.ts";
import { MAP_CONTROLS, PHONE_STACK_GAP, PHONE_TOP_INSET } from "./insets.ts";
import type { Detent, Heights } from "./sheetDetents.ts";
import { useSlotHeight } from "./useSlotHeight.ts";

/**
 * What the phone's chrome covers: the top stack from the start, taller by the time bar while
 * replaying or by the front line layer's days (one row of either with the sheet up), and the sheet once it has come to rest, which the
 * returned callback hears.
 */
function usePhoneInsets(
  onInsets: (insets: Insets) => void,
  detent: Detent,
): (height: number, heights: Heights) => void {
  const slot = useSlotHeight(detent !== "peek");
  const top = PHONE_TOP_INSET + (slot === 0 ? 0 : slot + PHONE_STACK_GAP);
  /** The sheet's part, kept when only the top changes. */
  const bottom = useRef(0);
  useLayoutEffect(() => {
    onInsets({ top, right: 0, bottom: bottom.current, left: 0, controls: MAP_CONTROLS });
  }, [onInsets, top]);
  return useCallback(
    (height: number, heights: Heights) => {
      // Past medium the map is mostly covered; centring in the sliver left would fling it about.
      bottom.current = Math.min(height, heights.medium);
      onInsets({ top, right: 0, bottom: bottom.current, left: 0, controls: MAP_CONTROLS });
    },
    [onInsets, top],
  );
}

export { usePhoneInsets };
