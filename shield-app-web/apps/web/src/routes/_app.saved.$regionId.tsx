import { createFileRoute, Link, useParams } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { RegionDetail } from "@/features/regions/RegionDetail.tsx";
import { useRegions } from "@/features/regions/regionStore.ts";

const NO_EVENT = {};

/** A saved region, found in this browser; another browser's link finds nothing here. */
function RegionRoute(): ReactElement {
  const { regionId } = useParams({ from: "/_app/saved/$regionId" });
  const region = useRegions().find((candidate) => candidate.id === regionId);
  if (region === undefined) {
    return (
      <div className="flex flex-col items-start gap-3 px-4 py-4">
        <h2 className="text-title text-ink">Region not found</h2>
        <p className="text-body text-muted">
          This region isn’t saved in this browser. Saved regions stay in the browser they were made in.
        </p>
        <Link
          to="/saved"
          search={NO_EVENT}
          className="min-h-11 content-center text-body font-semibold text-accent hover:underline"
        >
          Saved regions
        </Link>
      </div>
    );
  }
  // Keyed: another region opens afresh (framed, focused, its own edit state).
  return <RegionDetail key={region.id} region={region} />;
}

export const Route = createFileRoute("/_app/saved/$regionId")({ component: RegionRoute });
