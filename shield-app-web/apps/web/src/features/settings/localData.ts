import { clearFilters } from "@/features/filters/filterPrefs.ts";
import { clearMapPrefs } from "@/features/map/mapPrefs.ts";
import { clearRegions } from "@/features/regions/regionStore.ts";

/**
 * What a person chose and this browser keeps for them (plan W9): the filters with the layer
 * switches, and the map's projection. The live stream's place (`shield.live`) is the app's own
 * bookkeeping, not a choice, and stays. Saved regions too; alerts join this list when they exist.
 */
function clearLocalData(): void {
  clearFilters();
  clearMapPrefs();
  clearRegions();
}

export { clearLocalData };
