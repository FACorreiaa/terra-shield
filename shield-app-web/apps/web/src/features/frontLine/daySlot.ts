import type { FrontLine } from "./frontLineContext.ts";
import { useFrontLine } from "./frontLineContext.ts";

/** The slider's height in px (its own `h-[96px]`), for the shells' insets. */
const DAY_SLIDER_HEIGHT = 96;
/** The one-row slider's height in px (its own `h-[52px]`). */
const DAY_SLIDER_COMPACT_HEIGHT = 52;

/**
 * The slider is there: the layer is on (so not replaying), its places are on the map, and its week
 * has two days or more to step over.
 */
function slides({ shown, week, day, places }: Pick<FrontLine, "shown" | "week" | "day" | "places">): boolean {
  return shown && places !== undefined && day !== undefined && (week?.days.length ?? 0) >= 2;
}

/** Whether the slider is there, for the shells' insets. */
function useDaySliderShown(): boolean {
  return slides(useFrontLine());
}

export { DAY_SLIDER_COMPACT_HEIGHT, DAY_SLIDER_HEIGHT, slides, useDaySliderShown };
