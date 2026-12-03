import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useMemo } from "react";

import type { ReplayedEvent } from "@/features/detail/ReplayNote.tsx";

import { useLiveMap } from "./liveMapContext.ts";

/** The selection in the frame the map replays; undefined while live, and before the first frame. */
function useReplayedSelection(): ReplayedEvent | undefined {
  const { shown, selectedId } = useLiveMap();
  return useMemo(() => {
    // Only a replayed answer is dated.
    if (shown?.asOf === undefined) {
      return undefined;
    }
    return { asOf: shown.asOf, event: shown.events.find((event) => event.id === selectedId) };
  }, [shown, selectedId]);
}

/** Loads the selection's detail again now. */
function useDetailRetry(): () => void {
  const { selectedId } = useLiveMap();
  const client = useQueryClient();
  return useCallback(() => {
    void client.refetchQueries({ queryKey: ["event", selectedId] });
  }, [client, selectedId]);
}

export { useDetailRetry, useReplayedSelection };
