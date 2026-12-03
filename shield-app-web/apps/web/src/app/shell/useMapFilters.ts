import type { EventQuery } from "@/domain/filters.ts";
import type { View } from "@/domain/viewport.ts";
import type { Ash } from "@/features/ash/useAsh.ts";
import { useAsh } from "@/features/ash/useAsh.ts";
import type { Conflicts } from "@/features/conflicts/useConflicts.ts";
import { useConflicts } from "@/features/conflicts/useConflicts.ts";
import type { Detections } from "@/features/detections/useDetections.ts";
import { useDetections } from "@/features/detections/useDetections.ts";
import { setQuery, useSavedFilters } from "@/features/filters/filterPrefs.ts";

interface MapFilters {
  query: EventQuery;
  setQuery: (query: EventQuery) => void;
  /** Satellite heat detections for the view, while the saved switch has them on. */
  detections: Detections;
  /** Armed conflicts for the view, while that saved switch has them on (ADR 27). */
  conflicts: Conflicts;
  /** Volcanic ash advisories for the view, while that saved switch has them on (ADR 38). */
  ash: Ash;
}

/**
 * What the person chose to see (`shield.filters`): the events' filters, the heat, conflicts and ash layers.
 * The layers aren't part of the replayed past, so replay hides them and leaves the choices as they are.
 */
function useMapFilters(view: View, replaying: boolean): MapFilters {
  const { query, showsDetections, showsConflicts, showsAsh } = useSavedFilters();
  const detections = useDetections(view, showsDetections && !replaying);
  const conflicts = useConflicts(view, showsConflicts && !replaying);
  const ash = useAsh(view, showsAsh && !replaying);
  return { query, setQuery, detections, conflicts, ash };
}

export type { MapFilters };
export { useMapFilters };
