import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { useCloseRegion } from "@/app/shell/usePage.ts";
import type { Region } from "@/domain/regions.ts";

import { EditRegion } from "./EditRegion.tsx";
import { RegionBody } from "./RegionBody.tsx";
import { RegionHeader } from "./RegionHeader.tsx";
import { RegionSettings } from "./RegionSettings.tsx";
import { useRegionArrival } from "./useRegionArrival.ts";
import { useRegionEvents } from "./useRegionEvents.ts";

/** A saved region (`/saved/$regionId`; DESIGN.md §10.4): as a country's overview, by the region's own rule and filters. */
function RegionDetail({ region }: { region: Region }): ReactElement {
  const { query, view } = useRegionEvents(region);
  const { now } = useLiveMap();
  const [editing, setEditing] = useState(false);
  const closeRegion = useCloseRegion();
  const close = useCallback(() => {
    closeRegion(region.id);
  }, [closeRegion, region.id]);
  const edit = useCallback(() => {
    setEditing(true);
  }, []);
  const doneEditing = useCallback(() => {
    setEditing(false);
    // The form goes: focus goes back to the button that opened it.
    requestAnimationFrame(() => {
      document.querySelector<HTMLElement>("[data-region-edit]")?.focus();
    });
  }, []);
  useRegionArrival(region, query.data !== undefined || query.isError);
  return (
    <article aria-label={region.name} className="flex flex-col gap-5 px-4 py-3">
      <RegionHeader
        region={region}
        answeredAt={query.data?.generatedAt}
        refreshFailed={query.isRefetchError}
        now={now}
        onClose={close}
      />
      {editing ? (
        <EditRegion region={region} onDone={doneEditing} />
      ) : (
        <>
          <RegionBody query={query} view={view} />
          <RegionSettings region={region} onEdit={edit} />
        </>
      )}
    </article>
  );
}

export { RegionDetail };
