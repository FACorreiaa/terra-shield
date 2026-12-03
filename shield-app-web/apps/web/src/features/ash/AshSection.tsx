import type { ReactElement } from "react";
import { useId } from "react";

import { ASH_SECTION, ASH_SECTION_NOTE } from "@/domain/ash.ts";
import { EventList } from "@/features/events/EventList.tsx";

import type { Ash } from "./useAsh.ts";

interface AshSectionProps {
  ash: Ash;
  selectedId: string | undefined;
  onSelect: (id: string) => void;
  now: Date;
}

/** Volcanic ash in the list: its own section after the hazards, never mixed into them (ADR 38). */
function AshSection({ ash, selectedId, onSelect, now }: AshSectionProps): ReactElement | undefined {
  const titleId = useId();
  if (ash.list === undefined || ash.events.length === 0) {
    return undefined;
  }
  return (
    <section aria-labelledby={titleId} data-ash-section className="border-t border-hairline">
      <header className="flex flex-col gap-1 px-4 pt-4 pb-2">
        <h2 id={titleId} className="text-micro tracking-[0.08em] text-muted uppercase">
          {ASH_SECTION}
        </h2>
        <p className="text-meta text-muted">{ASH_SECTION_NOTE}</p>
      </header>
      <EventList events={ash.events} selectedId={selectedId} onSelect={onSelect} now={now} />
    </section>
  );
}

export { AshSection };
