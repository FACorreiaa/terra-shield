import { Link } from "@tanstack/react-router";
import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useState } from "react";

import { MAX_REGIONS, regionName } from "@/domain/regions.ts";

import { AreaPicker } from "./AreaPicker.tsx";
import { RegionForm } from "./RegionForm.tsx";
import { useRegions } from "./regionStore.ts";
import { useRegionDraft } from "./useRegionDraft.ts";

const NO_EVENT = {};
const PRIMARY =
  "inline-flex min-h-11 items-center rounded-pill bg-accent px-5 text-body font-semibold text-on-accent hover:bg-accent/90 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent";
const SECONDARY =
  "inline-flex min-h-11 items-center rounded-pill px-4 text-body font-semibold text-accent hover:bg-accent/10 focus-visible:outline-2 focus-visible:outline-accent";

/** Saving waits for an area and a name; the line under Save says which is missing. */
function missing(hasArea: boolean, hasName: boolean): string | undefined {
  if (!hasArea) {
    return hasName ? "Choose an area to save." : "Choose an area and a name to save.";
  }
  return hasName ? undefined : "Name the region to save it.";
}

/** A new region (`/saved/new`; DESIGN.md §10.4): where it is, its name and what it shows. */
function RegionEditor(): ReactElement {
  const draft = useRegionDraft();
  const full = useRegions().length >= MAX_REGIONS;
  const [tried, setTried] = useState(false);
  const { save } = draft;
  const submit = useCallback(
    (event: SubmitEvent) => {
      event.preventDefault();
      setTried(!save());
    },
    [save],
  );
  if (full) {
    return (
      <div className="flex flex-col gap-3 px-4 py-4">
        <p className="text-body text-ink">
          {MAX_REGIONS} regions are saved, the most this browser keeps. Delete one to add another.
        </p>
        <Link to="/saved" search={NO_EVENT} className={SECONDARY}>
          Saved regions
        </Link>
      </div>
    );
  }
  const { way, area, name, query, onWay, onCountry, onDraw, onName, onQuery } = draft;
  const why = missing(area !== undefined, regionName(name) !== undefined);
  return (
    <form onSubmit={submit} className="flex flex-col gap-6 px-4 py-4" aria-label="New region">
      <AreaPicker way={way} area={area} onWay={onWay} onCountry={onCountry} onDraw={onDraw} />
      <RegionForm name={name} onName={onName} query={query} onQuery={onQuery} />
      <div className="flex flex-col gap-2">
        <div className="flex items-center gap-2">
          <button type="submit" className={PRIMARY}>
            Save region
          </button>
          <Link to="/saved" search={NO_EVENT} className={SECONDARY}>
            Cancel
          </Link>
        </div>
        {why === undefined ? undefined : (
          <p role={tried ? "alert" : undefined} className={tried ? "text-meta text-danger" : "text-meta text-muted"}>
            {why}
          </p>
        )}
        <p className="text-meta text-muted">Saved in this browser only.</p>
      </div>
    </form>
  );
}

export { RegionEditor };
