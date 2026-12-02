import { clearAlerts } from "@/features/alerts/alertStore.ts";
import { clearFilters } from "@/features/filters/filterPrefs.ts";
import { clearMapPrefs } from "@/features/map/mapPrefs.ts";
import { clearRegions } from "@/features/regions/regionStore.ts";

/**
 * What a person chose and this browser keeps for them (plan W9): the filters with the layer
 * switches, and the map's projection. The live stream's place (`shield.live`) is the app's own
 * bookkeeping, not a choice, and stays. Saved regions and their alerts go too.
 */
function clearLocalData(): void {
  clearFilters();
  clearMapPrefs();
  clearRegions();
  clearAlerts();
}

export { clearLocalData };
