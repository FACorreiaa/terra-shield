import type { HazardEvent } from "@shield/api-client";
import { useQueries } from "@tanstack/react-query";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { api } from "@/lib/api/client.ts";

/** An answer lists at most this many of the events it is about; the rest are a count. */
const MAX_CITED = 8;
const CITED_STALE_MS = 60_000;

async function request(id: string, signal: AbortSignal): Promise<HazardEvent | undefined> {
  const { data } = await api.GET("/v1/events/{id}", { params: { path: { id } }, signal });
  return data;
}

/**
 * The events an answer cites, in its order: the copies the map already has, else each one's detail.
 * One that is gone, or doesn't load, is left out.
 */
function useCitedEvents(ids: readonly string[]): { events: readonly HazardEvent[]; more: number } {
  const { known } = useLiveMap();
  const shown = ids.slice(0, MAX_CITED);
  const missing = shown.filter((id) => !known.some((event) => event.id === id));
  const answers = useQueries({
    queries: missing.map((id) => ({
      queryKey: ["cited", id],
      queryFn: ({ signal }: { signal: AbortSignal }) => request(id, signal),
      staleTime: CITED_STALE_MS,
      retry: false,
    })),
  });
  const byId = new Map<string, HazardEvent>();
  for (const event of [...known, ...answers.map((answer) => answer.data)]) {
    if (event !== undefined && shown.includes(event.id)) {
      byId.set(event.id, event);
    }
  }
  const events = shown.flatMap((id) => byId.get(id) ?? []);
  return { events, more: Math.max(0, ids.length - MAX_CITED) };
}

export { useCitedEvents };
