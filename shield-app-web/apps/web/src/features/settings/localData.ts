import { clearAlerts } from "@/features/alerts/alertStore.ts";
import { clearFilters } from "@/features/filters/filterPrefs.ts";
import { clearMapPrefs } from "@/features/map/mapPrefs.ts";
import { clearRegions } from "@/features/regions/regionStore.ts";

import { clearTimePrefs } from "./timePrefs.ts";

/**
 * What a person chose and this browser keeps for them (plan W9): the filters with the layer
 * switches, the map's projection and the clock times are shown on. The live stream's place (`shield.live`) is the app's own
 * bookkeeping, not a choice, and stays. Saved regions and their alerts go too.
 */
function clearLocalData(): void {
  clearFilters();
  clearMapPrefs();
  clearTimePrefs();
  clearRegions();
  clearAlerts();
}

export { clearLocalData };
