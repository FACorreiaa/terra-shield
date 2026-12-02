import type { ReactElement } from "react";

import type { Region } from "@/domain/regions.ts";
import { AlertPreferences } from "@/features/alerts/AlertPreferences.tsx";

import { DeleteRegion } from "./DeleteRegion.tsx";

/** Under a region's events: when it alerts, then changing or deleting it. */
function RegionSettings({ region, onEdit }: { region: Region; onEdit: () => void }): ReactElement {
  return (
    <>
      <AlertPreferences region={region} />
      <div className="flex flex-col items-start gap-2 border-t border-hairline pt-4">
        <button
          type="button"
          data-region-edit
          onClick={onEdit}
          className="-ml-2 min-h-11 rounded-sm px-2 text-body font-semibold text-accent hover:underline focus-visible:outline-2 focus-visible:outline-accent"
        >
          Edit name and filters
        </button>
        <DeleteRegion region={region} />
      </div>
    </>
  );
}

export { RegionSettings };
