import type { HazardEvent } from "@shield/api-client";
import { useMemo } from "react";

import { CONFLICT } from "@/domain/taxonomy.ts";

import { useSelectedEvent } from "./useSelectedEvent.ts";

/** Hazards, then the conflicts and ash layers': what selects, and what ↑ ↓ step through, in list order. */
function knownEvents(
  list: readonly HazardEvent[],
  conflicts: readonly HazardEvent[],
  ash: readonly HazardEvent[] = [],
): readonly HazardEvent[] {
  return conflicts.length === 0 && ash.length === 0 ? list : [...list, ...conflicts, ...ash];
}

interface Drawing {
  /** The selection's source no longer publishes it. */
  gone: boolean;
  conflictsShown: boolean;
}

/**
 * What the map draws: every known event, and the selection when neither list has it (a shared
 * link, a country's event), but not once its source has dropped it, and not a conflict while the
 * conflicts layer is off (`apply(conflicts: nil)`, HazardMapView.swift): its detail stays open.
 */
function drawnEvents(
  known: readonly HazardEvent[],
  selected: HazardEvent | undefined,
  { gone, conflictsShown }: Drawing,
): readonly HazardEvent[] {
  if (selected === undefined || gone || known.some((event) => event.id === selected.id)) {
    return known;
  }
  if (selected.type === CONFLICT && !conflictsShown) {
    return known;
  }
  return [...known, selected];
}

interface SideLayers {
  conflicts: { shown: boolean; events: readonly HazardEvent[] };
  ash: { events: readonly HazardEvent[] };
}

interface MapLists {
  /** What the map and the list show, in display order. */
  list: readonly HazardEvent[];
  /** The events as they are now. */
  current: readonly HazardEvent[];
  /** The map shows a past minute (ADR 39). */
  replaying: boolean;
}

interface Selection {
  selected: HazardEvent | undefined;
  detail: ReturnType<typeof useSelectedEvent>["detail"];
  selectedShape: ReturnType<typeof useSelectedEvent>["selectedShape"];
  known: readonly HazardEvent[];
  drawn: readonly HazardEvent[];
}

/**
 * The selection, looked up among hazards, conflicts and ash alike (LiveMapModel `selectedEvent`), and
 * what the map draws with it. In replay the selection's page is today's, so its copy is too, and the
 * map draws only what was there then.
 */
function useLayerSelection(
  { selectedId, chosen }: { selectedId: string | undefined; chosen: HazardEvent | undefined },
  { list, current, replaying }: MapLists,
  { conflicts, ash }: SideLayers,
): Selection {
  const known = useMemo(() => knownEvents(list, conflicts.events, ash.events), [list, conflicts.events, ash.events]);
  const { selected, detail, selectedShape } = useSelectedEvent(selectedId, replaying ? current : known, chosen);
  const gone = detail?.kind === "gone";
  const drawn = useMemo(
    () => (replaying ? known : drawnEvents(known, selected, { gone, conflictsShown: conflicts.shown })),
    [replaying, known, selected, gone, conflicts.shown],
  );
  return { selected, detail, selectedShape, known, drawn };
}

export { drawnEvents, knownEvents, useLayerSelection };
