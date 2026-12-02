import type { HazardEvent } from "@shield/api-client";
import type { ReactElement } from "react";
import { useCallback, useMemo, useState } from "react";

import type { MatrixCell } from "@/domain/countries.ts";
import { eventsIn, matrix } from "@/domain/countries.ts";
import { place } from "@/domain/place.ts";
import { regionCounts } from "@/domain/regions.ts";
import { sortedForDisplay } from "@/domain/sort.ts";
import { Section } from "@/features/countries/Section.tsx";
import { CountryMatrix } from "@/features/countries/TypeSeverityMatrix.tsx";
import { EventRow } from "@/features/events/EventRow.tsx";

interface RegionEventsProps {
  events: readonly HazardEvent[];
  selectedId: string | undefined;
  onSelect: (event: HazardEvent) => void;
  now: Date;
}

/** The matrix and the events under it, as a country's (DESIGN.md §10.2 items 3 and 6); a cell narrows the list. */
function RegionEvents({ events, selectedId, onSelect, now }: RegionEventsProps): ReactElement {
  const rows = useMemo(() => matrix({ counts: regionCounts(events) }), [events]);
  const [chosen, setChosen] = useState<MatrixCell>();
  const cell = chosen !== undefined && eventsIn(events, chosen).length > 0 ? chosen : undefined;
  const listed = useMemo(() => sortedForDisplay(eventsIn(events, cell)), [events, cell]);
  const select = useCallback(
    (id: string) => {
      const event = events.find((candidate) => candidate.id === id);
      if (event !== undefined) {
        onSelect(event);
      }
    },
    [events, onSelect],
  );
  return (
    <>
      <CountryMatrix rows={rows} chosen={cell} onChoose={setChosen} />
      <Section title="Events">
        <ul className="-mx-4 divide-y divide-ink/8">
          {listed.map((event) => (
            <EventRow
              key={event.id}
              event={event}
              selected={selectedId === event.id}
              onSelect={select}
              now={now}
              where={place(event)}
            />
          ))}
        </ul>
      </Section>
    </>
  );
}

export { RegionEvents };
