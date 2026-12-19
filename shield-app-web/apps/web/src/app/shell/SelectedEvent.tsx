import type { ReactElement } from "react";
import { useCallback } from "react";

import { CONFLICT } from "@/domain/taxonomy.ts";
import { DetailPlaceholder } from "@/features/detail/DetailPlaceholder.tsx";
import { EventDetailView } from "@/features/detail/EventDetailView.tsx";
import { sourceOf } from "@/features/detail/officialSource.ts";

import { useLiveMap } from "./liveMapContext.ts";
import { useDetailRetry, useReplayedSelection } from "./useDetailParts.ts";
import { useShowOnMap } from "./useShowOnMap.ts";

/** The selected event's detail as it loads: a placeholder until the event itself is known. */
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

export { SelectedEvent };
