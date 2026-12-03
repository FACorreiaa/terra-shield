import { conflictCount } from "@/domain/conflicts.ts";
import type { Ash } from "@/features/ash/useAsh.ts";
import type { Conflicts } from "@/features/conflicts/useConflicts.ts";

/** Neither side layer has anything in this view: the list's empty state may show. */
function sideLayersEmpty(conflicts: Conflicts, ash: Ash): boolean {
  const noConflicts = conflicts.list === undefined || conflictCount(conflicts.list) === 0;
  return noConflicts && ash.events.length === 0;
}

export { sideLayersEmpty };
