import type { ReactElement } from "react";
import { useCallback } from "react";

import { CONFLICT } from "@/domain/taxonomy.ts";
import { DetailPlaceholder } from "@/features/detail/DetailPlaceholder.tsx";
import { EventDetailView } from "@/features/detail/EventDetailView.tsx";
import { sourceOf } from "@/features/detail/officialSource.ts";
import { SelectedAircraft } from "@/features/flights/SelectedAircraft.tsx";

import { useLiveMap } from "./liveMapContext.ts";
import { useFocusOnOpen, useTopOnReplace } from "./useDetailFocus.ts";
import { useDetailRetry, useReplayedSelection } from "./useDetailParts.ts";
import { useShowOnMap } from "./useShowOnMap.ts";

function SelectedEvent(): ReactElement | undefined {
  const { selected, detail, selectedShape, sources, staleSources, select, now } = useLiveMap();
  const close = useCallback(() => {
    select(undefined);
  }, [select]);
  const retry = useDetailRetry();
  const showOnMap = useShowOnMap();
  const replayed = useReplayedSelection();
  if (detail === undefined) {
    return undefined;
  }
  if (selected === undefined) {
    return <DetailPlaceholder state={detail} onClose={close} onRetry={retry} />;
  }
  const source = sourceOf(selected, sources, detail);
  return (
    <EventDetailView
      event={selected}
      state={detail}
      source={source}
      // A conflict is a monthly estimate, never stale (EventRow.swift).
      stale={selected.type !== CONFLICT && staleSources.has(selected.source)}
      shape={selectedShape}
      replayed={replayed}
      now={now}
      onClose={close}
      onShowOnMap={showOnMap}
    />
  );
}

/** The selection's detail, an event's or an aircraft's, for the inspector and the sheet alike. */
function SelectedDetail(): ReactElement | undefined {
  const { selectedId, selected, aircraftHex, selectAircraft } = useLiveMap();
  const shown = selectedId ?? aircraftHex;
  useTopOnReplace(shown);
  useFocusOnOpen(shown !== undefined && selected === undefined ? `${shown} loading` : shown);
  const closeAircraft = useCallback(() => {
    selectAircraft(undefined);
  }, [selectAircraft]);
  return aircraftHex === undefined ? <SelectedEvent /> : <SelectedAircraft onClose={closeAircraft} />;
}

export { SelectedDetail };
