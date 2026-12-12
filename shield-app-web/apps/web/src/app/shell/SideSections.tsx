import type { ReactElement } from "react";

import { AshSection } from "@/features/ash/AshSection.tsx";
import type { Ash } from "@/features/ash/useAsh.ts";
import { ConflictSection } from "@/features/conflicts/ConflictSection.tsx";
import type { Conflicts } from "@/features/conflicts/useConflicts.ts";

interface SideSectionsProps {
  conflicts: Conflicts;
  ash: Ash;
  selectedId: string | undefined;
  onSelect: (id: string) => void;
  now: Date;
  /** The view has no hazards. */
  noHazards: boolean;
}

/** The layers beside the hazards, each its own section after them: armed conflicts, then volcanic ash. */
function SideSections({ conflicts, ash, selectedId, onSelect, now, noHazards }: SideSectionsProps): ReactElement {
  return (
    <>
      <ConflictSection
        conflicts={conflicts}
        selectedId={selectedId}
        onSelect={onSelect}
        now={now}
        noHazards={noHazards}
      />
      <AshSection ash={ash} selectedId={selectedId} onSelect={onSelect} now={now} />
    </>
  );
}

export { SideSections };
