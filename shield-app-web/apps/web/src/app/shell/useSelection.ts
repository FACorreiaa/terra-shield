import { useCallback, useMemo, useState } from "react";

import type { UrlSelection } from "./useUrlSelection.ts";
import { useUrlSelection } from "./useUrlSelection.ts";

interface Selection extends UrlSelection {
  /** The selected aircraft's address (`hex`), while one is: never with an event. */
  aircraftHex: string | undefined;
  selectAircraft: (hex: string | undefined) => void;
  /** The front line day whose changes are open (`YYYY-MM-DD`): never with an event or an aircraft. */
  frontDate: string | undefined;
  selectFront: (date: string | undefined) => void;
  /** An event, an aircraft or a front line day is selected. */
  inspecting: boolean;
}

/** Calls `clearOthers` during render when the address names a new event, as React's "adjust state on a prop change". */
function useOnNewEvent(selectedId: string | undefined, clearOthers: () => void): void {
  const [eventId, setEventId] = useState(selectedId);
  if (selectedId !== eventId) {
    setEventId(selectedId);
    if (selectedId !== undefined) {
      clearOthers();
    }
  }
}

/**
 * One thing selected at a time, an event, an aircraft or a front line day (LiveMapModel `clearSelections`). The event
 * lives in the address; an aircraft doesn't, since its position is minutes old and a link to it
 * would open on nothing.
 */
function useSelection(): Selection {
  const url = useUrlSelection();
  const { select: selectEvent, choose: chooseEvent } = url;
  const [aircraftHex, setAircraftHex] = useState<string>();
  const [frontDate, setFrontDate] = useState<string>();
  const select = useCallback(
    (id: string | undefined) => {
      if (id !== undefined) {
        setAircraftHex(undefined);
        setFrontDate(undefined);
      }
      selectEvent(id);
    },
    [selectEvent],
  );
  const choose = useCallback<UrlSelection["choose"]>(
    (event) => {
      setAircraftHex(undefined);
      setFrontDate(undefined);
      chooseEvent(event);
    },
    [chooseEvent],
  );
  const selectAircraft = useCallback(
    (hex: string | undefined) => {
      if (hex !== undefined) {
        selectEvent(undefined);
        setFrontDate(undefined);
      }
      setAircraftHex(hex);
    },
    [selectEvent],
  );
  const selectFront = useCallback(
    (date: string | undefined) => {
      if (date !== undefined) {
        selectEvent(undefined);
        setAircraftHex(undefined);
      }
      setFrontDate(date);
    },
    [selectEvent],
  );
  const { selectedId, chosen } = url;
  // An event that arrives by the address (Back, Forward, a link) also replaces the aircraft or the day.
  useOnNewEvent(selectedId, () => {
    setAircraftHex(undefined);
    setFrontDate(undefined);
  });
  return useMemo(
    () => ({
      selectedId,
      chosen,
      select,
      choose,
      aircraftHex,
      selectAircraft,
      frontDate,
      selectFront,
      inspecting: selectedId !== undefined || aircraftHex !== undefined || frontDate !== undefined,
    }),
    [selectedId, chosen, select, choose, aircraftHex, selectAircraft, frontDate, selectFront],
  );
}

export type { Selection };
export { useSelection };
