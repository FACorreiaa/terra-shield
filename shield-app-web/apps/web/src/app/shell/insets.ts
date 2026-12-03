import type { RefObject } from "react";
import { useCallback, useLayoutEffect, useRef } from "react";

import { setMapInsets } from "@/features/map/mapInsets.ts";

/** The space the shell's chrome takes over the map, per side, in px. */
interface Insets {
  top: number;
  right: number;
  bottom: number;
  left: number;
  /** Covered for the camera only, beyond `right`: the map's own controls, which sit inside the insets. */
  controls?: number;
}

/** DESIGN.md §10: the sidebar is 220–260 px (248 here) and the inspector 320–380. */
const SIDEBAR_WIDTH_CLASS = "w-[248px]";
const MAP_LEFT_CLASS = "left-[248px]";
/** Matches the inspector's `w-[352px]`. */
const INSPECTOR_WIDTH = 352;
/** Floating chrome keeps this much clear of the map's edge. */
const MAP_GAP = 12;
/** The phone's top stack: the 44 px capsule and the 44 px chip row, each under a 12 px margin. */
const PHONE_TOP_INSET = 112;
/** Between the parts of that stack (`gap-2`). */
const PHONE_STACK_GAP = 8;
/** The map's controls, on either shell: a 44 px column with its border, 12 px off the edge. */
const MAP_CONTROLS = 60;

/**
 * Hands what the chrome covers to the camera, and to the map's own controls as CSS variables on the
 * frame, written directly so a resting sheet never re-renders the app. The camera also keeps clear
 * of the controls themselves, so a fitted box never ends under them.
 */
function useInsets(frame: RefObject<HTMLElement | null>): (insets: Insets) => void {
  const latest = useRef<Insets>(undefined);
  const write = useCallback(() => {
    for (const side of ["top", "right", "bottom"] as const) {
      frame.current?.style.setProperty(`--map-inset-${side}`, `${latest.current?.[side] ?? 0}px`);
    }
  }, [frame]);
  // The chrome, inside the frame, reports its first insets before the frame's element is attached (a
  // shared link opens with the inspector): written again once it is.
  useLayoutEffect(write, [write]);
  return useCallback(
    (insets: Insets) => {
      const { controls = 0, ...next } = insets;
      setMapInsets({ ...next, right: next.right + controls });
      latest.current = insets;
      write();
    },
    [write],
  );
}

export type { Insets };
export {
  MAP_CONTROLS,
  INSPECTOR_WIDTH,
  MAP_GAP,
  MAP_LEFT_CLASS,
  PHONE_STACK_GAP,
  PHONE_TOP_INSET,
  SIDEBAR_WIDTH_CLASS,
  useInsets,
};
