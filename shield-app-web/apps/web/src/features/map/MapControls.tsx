import { Earth, Minus, Plus } from "lucide-react";
import type { Map as MapLibreMap } from "maplibre-gl";
import type { ReactElement } from "react";
import { Fragment, useCallback } from "react";

import type { Projection } from "./basemapStyle.ts";
import { controlButton } from "./controlStyles.ts";
import { LayersMenu } from "./LayersMenu.tsx";
import type { LayerSwitch } from "./LayerToggle.tsx";
import { LayerToggle } from "./LayerToggle.tsx";
import { fitWorld } from "./useHazardMap.ts";

interface MapControlsProps {
  /** The live map; the zoom and world buttons wait for it. */
  map: MapLibreMap | undefined;
  projection: Projection;
  onProjectionChange: (projection: Projection) => void;
  /** The layers' switches, top to bottom, in the apps' order. */
  layers: readonly LayerSwitch[];
}

const ICON = "size-4";
const STROKE = 2.25;

function Divider(): ReactElement {
  return <hr className="mx-2 border-hairline-strong" aria-hidden />;
}

/**
 * Floating map controls, top-right of the canvas (DESIGN.md §9): the projection, a switch per
 * layer, the whole world and zoom ±, one 44 px column on `floating` material, like the apps'
 * control stack (layers are one-press toggles there too). On a short screen (an iPhone SE, Safari's
 * bars showing) the column is taller than the room above the sheet: everything below the layers
 * menu then scrolls inside it, so no button ends up under the sheet or the map's credit. The menu
 * stays outside the scroller, which would clip its panel.
 */
function MapControls(props: MapControlsProps): ReactElement {
  const { map, projection, onProjectionChange, layers } = props;
  const world = useCallback(() => {
    if (map !== undefined) {
      fitWorld(map, projection);
    }
  }, [map, projection]);
  const zoomIn = useCallback(() => {
    map?.zoomIn();
  }, [map]);
  const zoomOut = useCallback(() => {
    map?.zoomOut();
  }, [map]);
  const ready = map !== undefined;

  return (
    <div className="flex max-h-full w-11 flex-col rounded-md border border-hairline-strong shadow-floating material-floating contrast-more:bg-panel contrast-more:backdrop-filter-none">
      <LayersMenu projection={projection} onProjectionChange={onProjectionChange} />
      <Divider />
      <div
        data-testid="map-controls-scroller"
        className="flex min-h-0 [scrollbar-width:none] flex-col overflow-y-auto overscroll-contain rounded-b-md"
      >
        {layers.map(({ id, label, icon, pressed, pressedClass, onToggle }) => (
          <Fragment key={id}>
            <LayerToggle label={label} icon={icon} pressed={pressed} pressedClass={pressedClass} onToggle={onToggle} />
            <Divider />
          </Fragment>
        ))}
        <button
          type="button"
          className={controlButton}
          aria-label="Show the whole world"
          title="Show the whole world"
          disabled={!ready}
          onClick={world}
        >
          <Earth className={ICON} strokeWidth={STROKE} aria-hidden />
        </button>
        <Divider />
        <button
          type="button"
          className={controlButton}
          aria-label="Zoom in"
          title="Zoom in"
          disabled={!ready}
          onClick={zoomIn}
        >
          <Plus className={ICON} strokeWidth={STROKE} aria-hidden />
        </button>
        <button
          type="button"
          className={controlButton}
          aria-label="Zoom out"
          title="Zoom out"
          disabled={!ready}
          onClick={zoomOut}
        >
          <Minus className={ICON} strokeWidth={STROKE} aria-hidden />
        </button>
      </div>
    </div>
  );
}

export { MapControls };
