import { useMemo } from "react";

import type { EventQuery } from "@/domain/filters.ts";
import { replayStatus } from "@/domain/replay.ts";
import type { View } from "@/domain/viewport.ts";
import { failureWords } from "@/features/events/useEvents.ts";
import { useReplayEvents } from "@/features/replay/useReplayEvents.ts";

import type { LiveMap } from "./liveMapContext.ts";
import { useOnline } from "./useShownEvents.ts";

type Replayed = Pick<LiveMap, "events" | "failure" | "shown" | "status">;

/** The replayed frame, with its own status: dated by the answer, never by the live loads beside it. */
function useReplayed(view: View, query: EventQuery, at: Date | undefined): Replayed {
  const { events, shown } = useReplayEvents(view, query, at);
  const online = useOnline();
  const asOf = shown?.asOf;
  const loading = events.isFetching;
  const status = useMemo(() => replayStatus({ asOf, loading, offline: !online }), [asOf, loading, online]);
  return { events, shown, status, failure: online && events.isError ? failureWords(events.error) : undefined };
}

export { useReplayed };
