import type { ChangeEvent, ReactElement } from "react";
import { useCallback, useId } from "react";

import type { EventQuery } from "@/domain/filters.ts";
import { MAX_NAME } from "@/domain/regions.ts";
import { KindSection, SeveritySection, TypeSection } from "@/features/filters/FilterSections.tsx";

interface RegionFormProps {
  name: string;
  onName: (name: string) => void;
  /** The region's filters as the map's filter controls hold them. */
  query: EventQuery;
  onQuery: (query: EventQuery) => void;
}

/** A region's name and what it shows (DESIGN.md §10.4), with the map's own filter controls. */
function RegionForm({ name, onName, query, onQuery }: RegionFormProps): ReactElement {
  const nameId = useId();
  const change = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onName(event.target.value);
    },
    [onName],
  );
  return (
    <>
      <div className="flex flex-col gap-2">
        <label htmlFor={nameId} className="text-micro text-muted uppercase">
          Name
        </label>
        <input
          id={nameId}
          type="text"
          value={name}
          onChange={change}
          maxLength={MAX_NAME}
          autoComplete="off"
          placeholder="Home, Family, Work trip"
          className="h-11 rounded-sm bg-ink/8 px-3 text-[1rem] text-ink outline-none placeholder:text-muted focus-visible:outline-2 focus-visible:outline-accent"
        />
      </div>
      <p className="text-meta text-muted">
        What this region shows. Official warnings and observed events, moderate and up, unless you change it.
      </p>
      <TypeSection query={query} onChange={onQuery} />
      <SeveritySection query={query} onChange={onQuery} />
      <KindSection query={query} onChange={onQuery} detections={false} />
    </>
  );
}

export { RegionForm };
