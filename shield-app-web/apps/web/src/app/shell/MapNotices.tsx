import type { ReactElement } from "react";

import { AshLegend } from "@/features/ash/AshLegend.tsx";
import { ConflictLegend } from "@/features/conflicts/ConflictLegend.tsx";
import { DetectionLegend } from "@/features/detections/DetectionLegend.tsx";
import { useFlightsLayer } from "@/features/flights/flightsContext.ts";
import { FlightsLegend } from "@/features/flights/FlightsLegend.tsx";
import { FrontNotice } from "@/features/frontLine/FrontLegend.tsx";
import { ErrorBanner } from "@/features/monitor/ErrorBanner.tsx";

import { useLiveMap } from "./liveMapContext.ts";
import { useRetry } from "./useRetry.ts";

/**
 * The notices over the map, in the apps' order (MapScreen.swift): the error banner when a load
 * fails, then the key of each layer that is on: heat, flights, front line changes, conflicts, ash. `className` goes on each, e.g. to clear the
 * phone's control column.
 */
function MapNotices({ className }: { className?: string }): ReactElement {
  const { failure, detections, conflicts, ash, now } = useLiveMap();
  const retry = useRetry();
  const flights = useFlightsLayer();
  return (
    <>
      {failure === undefined ? undefined : (
        <div className={className}>
          <ErrorBanner message={failure} onRetry={retry} />
        </div>
      )}
      {detections.shown ? (
        <div className={className}>
          <DetectionLegend detections={detections} now={now} />
        </div>
      ) : undefined}
      {flights.shown ? (
        <div className={className}>
          <FlightsLegend />
        </div>
      ) : undefined}
      <FrontNotice className={className} />
      {conflicts.shown ? (
        <div className={className}>
          <ConflictLegend conflicts={conflicts} />
        </div>
      ) : undefined}
      {ash.shown ? (
        <div className={className}>
          <AshLegend ash={ash} />
        </div>
      ) : undefined}
    </>
  );
}

export { MapNotices };
