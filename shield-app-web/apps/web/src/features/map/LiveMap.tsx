import type { Map as MapLibreMap } from "maplibre-gl";
import type { ReactElement } from "react";
import { use, useCallback, useState } from "react";

import { SourceLookupContext } from "@/features/events/sourceLookup.ts";

import type { HazardMapProps } from "./HazardMap.tsx";
import { HazardMap } from "./HazardMap.tsx";
import { MapControls } from "./MapControls.tsx";
import { setProjection, useMapPrefs } from "./mapPrefs.ts";
import { useOverlayLayers } from "./overlayLayers.tsx";
import { useSwitches } from "./useSwitches.ts";

interface LiveMapProps extends Omit<HazardMapProps, "layers" | "projection" | "staleSources"> {
  /** The selected aircraft (live flights), and selecting one by pointer. */
  aircraftHex: string | undefined;
  onSelectAircraft: (hex: string) => void;
}

/**
 * The hazard map with its floating controls, in the projection the person last chose. The controls
 * sit inside the shell's insets (`--map-inset-top`, `--map-inset-right`), clear of its chrome.
 */
function LiveMap(props: LiveMapProps): ReactElement {
  const { aircraftHex, onSelectAircraft, onMap, onViewChange, onSelect, ...shown } = props;
  const [map, setMap] = useState<MapLibreMap>();
  const mapChanged = useCallback(
    (next: MapLibreMap | undefined) => {
      setMap(next);
      onMap?.(next);
    },
    [onMap],
  );
  const { stale } = use(SourceLookupContext);
  const { projection } = useMapPrefs();
  const layers = useSwitches();
  const overlays = useOverlayLayers(aircraftHex, onSelectAircraft);
  return (
    <>
      <HazardMap
        events={shown.events}
        clusters={shown.clusters}
        conflictClusters={shown.conflictClusters}
        staleSources={stale}
        selectedId={shown.selectedId}
        selectedShape={shown.selectedShape}
        projection={projection}
        onViewChange={onViewChange}
        onSelect={onSelect}
        onMap={mapChanged}
        arrivals={shown.arrivals}
        arrival={shown.arrival}
        detections={shown.detections}
        layers={overlays}
      />
      <div className="absolute top-[calc(var(--map-inset-top,0px)+0.75rem)] right-[calc(var(--map-inset-right,0px)+0.75rem)] z-10">
        <MapControls map={map} projection={projection} onProjectionChange={setProjection} layers={layers} />
      </div>
    </>
  );
}

export { LiveMap };
