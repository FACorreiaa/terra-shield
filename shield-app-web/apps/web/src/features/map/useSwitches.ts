import { CloudFog, Crosshair, History, LandPlot, Plane, Thermometer } from "lucide-react";
import { useMemo } from "react";

import { FRONT_LAYER_NAME } from "@/domain/frontLine.ts";
import {
  toggleShowsAsh,
  toggleShowsConflicts,
  toggleShowsDetections,
  useSavedFilters,
} from "@/features/filters/filterPrefs.ts";
import { useFlightsLayer } from "@/features/flights/flightsContext.ts";
import { useFrontLine } from "@/features/frontLine/frontLineContext.ts";
import { useReplay } from "@/features/replay/replayContext.ts";

import type { LayerSwitch } from "./LayerToggle.tsx";

const ACCENT_PRESSED = "bg-accent/14 text-accent hover:bg-accent/20";
const REPLAY_PRESSED = "bg-warning/14 text-warning hover:bg-warning/20";
const DETECTION_PRESSED = "bg-kind-detection/14 text-kind-detection hover:bg-kind-detection/20";

/**
 * The layers' switches, top to bottom as in the apps' control stack: flights, front line changes
 * (only while the server lists VIINA), conflicts, ash, heat.
 */
function useLayerSwitches(): readonly LayerSwitch[] {
  const { showsDetections, showsConflicts, showsAsh } = useSavedFilters();
  const { shown: showsFlights, toggle: toggleFlights } = useFlightsLayer();
  const front = useFrontLine();
  return useMemo(
    () => [
      // Live flights (ADR 28): off at every load, never saved.
      {
        id: "flights",
        label: "Live flights",
        icon: Plane,
        pressed: showsFlights,
        pressedClass: ACCENT_PRESSED,
        onToggle: toggleFlights,
      },
      // Front line changes (Ukraine, spec §5): no switch at all until the server enables VIINA.
      ...(front.available
        ? [
            {
              id: "front",
              label: FRONT_LAYER_NAME,
              icon: LandPlot,
              pressed: front.shown,
              pressedClass: ACCENT_PRESSED,
              onToggle: front.toggle,
            },
          ]
        : []),
      // Armed conflicts (ADR 27): a layer beside hazards, off by default.
      {
        id: "conflicts",
        label: "Armed conflicts",
        icon: Crosshair,
        pressed: showsConflicts,
        pressedClass: ACCENT_PRESSED,
        onToggle: toggleShowsConflicts,
      },
      // Volcanic ash (ADR 38): aviation advisories, a layer beside hazards, off by default.
      {
        id: "ash",
        label: "Volcanic ash",
        icon: CloudFog,
        pressed: showsAsh,
        pressedClass: ACCENT_PRESSED,
        onToggle: toggleShowsAsh,
      },
      // Off by default (DESIGN.md §5). The word is "heat detections", never "fires".
      {
        id: "detections",
        label: "Satellite heat detections",
        icon: Thermometer,
        pressed: showsDetections,
        pressedClass: DETECTION_PRESSED,
        onToggle: toggleShowsDetections,
      },
    ],
    [
      showsFlights,
      toggleFlights,
      front.available,
      front.shown,
      front.toggle,
      showsConflicts,
      showsAsh,
      showsDetections,
    ],
  );
}

/** Replay's switch, then the layers', which aren't part of the past and go while it is on. */
function useSwitches(): readonly LayerSwitch[] {
  const { at, toggle } = useReplay();
  const layers = useLayerSwitches();
  const replaying = at !== undefined;
  return useMemo(() => {
    // First, so it stays under the finger when the layers' switches go.
    const replay: LayerSwitch = {
      id: "replay",
      label: "Replay",
      icon: History,
      pressed: replaying,
      pressedClass: REPLAY_PRESSED,
      onToggle: toggle,
    };
    return replaying ? [replay] : [replay, ...layers];
  }, [replaying, toggle, layers]);
}

export { useSwitches };
