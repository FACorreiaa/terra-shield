import type { ReactElement } from "react";
import { useCallback } from "react";

import { sameQuery } from "@/domain/askFilters.ts";
import type { EventQuery } from "@/domain/filters.ts";
import { setQuery, useSavedFilters } from "@/features/filters/filterPrefs.ts";

interface FiltersChangedProps {
  /** The filters before the answer changed them, and as it left them. */
  change: { before: EventQuery; after: EventQuery };
}

/**
 * "Filters changed · Undo" under an answer that set the filters (docs/agent.md "Client actions").
 * Undo is offered while the filters are still as the answer left them; once anything else changes
 * them (the person, or a later answer), the line just says what happened.
 */
function FiltersChanged({ change }: FiltersChangedProps): ReactElement {
  const { query } = useSavedFilters();
  const { before, after } = change;
  const undo = useCallback(() => {
    setQuery(before);
  }, [before]);
  if (sameQuery(query, before)) {
    return <p className="text-meta text-muted">Filters changed back.</p>;
  }
  return (
    <p className="flex items-center gap-1 text-meta text-muted">
      Filters changed
      {sameQuery(query, after) ? (
        <>
          <span aria-hidden>·</span>
          <button
            type="button"
            onClick={undo}
            className="-my-3 min-h-11 rounded-sm px-1 font-semibold text-accent hover:underline focus-visible:outline-2 focus-visible:outline-accent"
          >
            Undo
          </button>
        </>
      ) : undefined}
    </p>
  );
}

export { FiltersChanged };
