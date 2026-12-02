import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useState } from "react";

import type { Region } from "@/domain/regions.ts";
import { filtersOf, filtersQuery, regionName } from "@/domain/regions.ts";

import { RegionForm } from "./RegionForm.tsx";
import { updateRegion } from "./regionStore.ts";

const BUTTON =
  "inline-flex min-h-11 items-center rounded-pill px-5 text-body font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent";

/** The region's name and filters, changed in place; the area stays (draw a new region for another). */
function EditRegion({ region, onDone }: { region: Region; onDone: () => void }): ReactElement {
  const [name, setName] = useState(region.name);
  const [query, setQuery] = useState(() => filtersQuery(region.filters));
  const named = regionName(name);
  const submit = useCallback(
    (event: SubmitEvent) => {
      event.preventDefault();
      if (named !== undefined) {
        updateRegion({ ...region, name: named, filters: filtersOf(query) });
        onDone();
      }
    },
    [named, region, query, onDone],
  );
  return (
    <form onSubmit={submit} aria-label={`Edit ${region.name}`} className="flex flex-col gap-6">
      <RegionForm name={name} onName={setName} query={query} onQuery={setQuery} />
      <div className="flex items-center gap-2">
        <button
          type="submit"
          disabled={named === undefined}
          className={`${BUTTON} bg-accent text-on-accent disabled:opacity-45`}
        >
          Save
        </button>
        <button type="button" onClick={onDone} className={`${BUTTON} text-accent hover:bg-accent/10`}>
          Cancel
        </button>
      </div>
      {named === undefined ? <p className="text-meta text-muted">Name the region to save it.</p> : undefined}
    </form>
  );
}

export { EditRegion };
