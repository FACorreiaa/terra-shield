import { DAY_SLIDER_COMPACT_HEIGHT, DAY_SLIDER_HEIGHT, useDaySliderShown } from "@/features/frontLine/daySlot.ts";
import { REPLAY_BAR_COMPACT_HEIGHT, REPLAY_BAR_HEIGHT } from "@/features/replay/ReplayBar.tsx";
import { useReplay } from "@/features/replay/replayContext.ts";

/**
 * The height in px of what sits in the map's bar slot: the time bar while replaying, else the front
 * line layer's days while that layer is on; 0 when the slot is empty. The two are never both shown.
 * `compact`: one row of either, for a phone whose sheet is up.
 */
function useSlotHeight(compact: boolean): number {
  const replaying = useReplay().at !== undefined;
  const sliding = useDaySliderShown();
  if (replaying) {
    return compact ? REPLAY_BAR_COMPACT_HEIGHT : REPLAY_BAR_HEIGHT;
  }
  if (sliding) {
    return compact ? DAY_SLIDER_COMPACT_HEIGHT : DAY_SLIDER_HEIGHT;
  }
  return 0;
}

export { useSlotHeight };
