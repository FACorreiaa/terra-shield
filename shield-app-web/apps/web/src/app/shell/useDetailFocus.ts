import { useEffect, useRef } from "react";

import { FRONT_LAYER_NAME } from "@/domain/frontLine.ts";
import { FRONT_HEADLINE } from "@/features/frontLine/frontLineContext.ts";

import { useShowOnArrival } from "./useShowOnMap.ts";

/** The detail's title: focusable from script, so focus has somewhere to land when the list goes. */
const DETAIL_HEADING = "data-detail-heading";

/** What the detail scrolls in: the desktop's inspector, the phone's sheet. */
const DETAIL_SCROLLER = "data-detail-scroller";

/** Focus went with the element that held it (a row the sheet replaced, a Close button removed). */
function focusLost(): boolean {
  const active = document.activeElement;
  // A section hidden under the detail keeps its focused row mounted; focus there is lost to sight.
  return active === null || active === document.body || active.closest("[hidden]") !== null;
}

/** Puts keyboard focus on the list's row for `id`, once the list is in place. */
function focusRow(id: string): void {
  requestAnimationFrame(() => {
    document.querySelector<HTMLElement>(`[data-event-id="${CSS.escape(id)}"] button`)?.focus();
  });
}

/**
 * Opening an event where the pressed row disappears (the phone's sheet shows the detail in place
 * of the list) moves focus to the detail's title, not to the top of the page. So does one opened
 * from another's "Also reported by". `opened` names what is shown: the selection, and whether it is
 * still the "Loading event…" placeholder, whose title goes when the event's own arrives.
 */
function useFocusOnOpen(opened: string | undefined): void {
  useEffect(() => {
    if (opened !== undefined && focusLost()) {
      document.querySelector<HTMLElement>(`[${DETAIL_HEADING}]`)?.focus();
    }
  }, [opened]);
}

/**
 * One event's detail replacing another's starts at its top, with focus on its title if focus was in
 * the detail: the same elements show both, so they would keep the first one's scroll and focus.
 */
function useTopOnReplace(shown: string | undefined): void {
  const previous = useRef(shown);
  useEffect(() => {
    const replaced = previous.current !== undefined && shown !== undefined && previous.current !== shown;
    previous.current = shown;
    const scroller = document.querySelector(`[${DETAIL_SCROLLER}]`);
    if (!replaced || scroller === null) {
      return;
    }
    scroller.scrollTop = 0;
    if (scroller.contains(document.activeElement)) {
      scroller.querySelector<HTMLElement>(`[${DETAIL_HEADING}]`)?.focus();
    }
  }, [shown]);
}

/** Closing the detail (Close, Escape, Back) returns focus to the event's row when it was lost. */
function useFocusReturn(selectedId: string | undefined): void {
  const previous = useRef(selectedId);
  useEffect(() => {
    const closed = previous.current;
    previous.current = selectedId;
    if (selectedId === undefined && closed !== undefined && focusLost()) {
      focusRow(closed);
    }
  }, [selectedId]);
}

/**
 * Closing a detail of something drawn on the canvas (an aircraft, a front line day), where focus
 * went with it, returns focus to the control that leads back to it: the canvas has nothing to focus.
 */
function useFocusReturnTo(shown: string | undefined, target: () => HTMLElement | null): void {
  const previous = useRef(shown);
  useEffect(() => {
    const closed = previous.current;
    previous.current = shown;
    if (shown === undefined && closed !== undefined && focusLost()) {
      requestAnimationFrame(() => {
        target()?.focus();
      });
    }
  }, [shown, target]);
}

function flightsSwitch(): HTMLElement | null {
  return document.querySelector<HTMLElement>("button[aria-label='Live flights']");
}

/**
 * The headline that opened the day, else the layer's switch when the headline has gone with the
 * layer, else the Layers button that holds it (at peek there is no headline and the menu is shut).
 */
function frontReturn(): HTMLElement | null {
  return (
    document.querySelector<HTMLElement>(`[${FRONT_HEADLINE}]`) ??
    document.querySelector<HTMLElement>(`button[aria-label='${FRONT_LAYER_NAME}']`) ??
    document.querySelector<HTMLElement>("button[aria-label='Layers']")
  );
}

/** What the frame does as the selection comes and goes: frames an arrival, gives focus back on close. */
function useSelectionUpkeep(
  selectedId: string | undefined,
  aircraftHex: string | undefined,
  frontDate: string | undefined,
): void {
  useShowOnArrival();
  useFocusReturn(selectedId);
  useFocusReturnTo(aircraftHex, flightsSwitch);
  useFocusReturnTo(frontDate, frontReturn);
}

export { DETAIL_HEADING, focusLost, focusRow, frontReturn, useFocusOnOpen, useSelectionUpkeep, useTopOnReplace };
