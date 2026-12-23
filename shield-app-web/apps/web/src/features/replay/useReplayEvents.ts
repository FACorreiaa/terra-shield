import type { EventList } from "@shield/api-client";
import type { UseQueryResult } from "@tanstack/react-query";
import { useQuery } from "@tanstack/react-query";

import type { EventQuery } from "@/domain/filters.ts";
import type { ReplayQuery } from "@/domain/replay.ts";
import { serverMinute, toReplayQuery } from "@/domain/replay.ts";
import type { View } from "@/domain/viewport.ts";
import { LoadFailureError } from "@/features/events/useEvents.ts";
import { sameSession, useLastGood, useSession } from "@/features/map/layerSession.ts";
import { api } from "@/lib/api/client.ts";
import { noteServerAgrees, noteServerTime } from "@/lib/serverClock.ts";

/** The server caches a past minute this long: it changes only when rows are deleted. */
const FRAME_MS = 300_000;
/** The newest minutes are still settling: the server keeps them 15 s, and so do we. */
const SETTLING_MS = 120_000;
const SETTLING_FRAME_MS = 15_000;
/** A scrub leaves dozens of frames behind, each up to a few thousand events. */
const FRAME_GC_MS = 60_000;

const UNREACHABLE = "Evenwatch’s server isn’t responding.";
const FAILED = "Something went wrong loading this time.";
const TOO_OLD = "Replay goes back 90 days.";

type Answer = { list: EventList; server: Date | undefined } | { refused: string; server: Date | undefined };

/** The response's `Date`, to the second. */
function dateOf(response: Response): Date | undefined {
  const parsed = Date.parse(response.headers.get("Date") ?? "");
  return Number.isNaN(parsed) ? undefined : new Date(parsed);
}

async function ask(query: ReplayQuery, at: Date, signal: AbortSignal): Promise<Answer> {
  try {
    const { data, error, response } = await api.GET("/v1/replay", {
      params: { query: { ...query, at: at.toISOString() } },
      signal,
    });
    if (error !== undefined) {
      return { refused: error.code, server: serverMinute(response.headers.get("Date")) };
    }
    // The endpoint also serves GeoJSON; JSON is what we ask for.
    return "events" in data ? { list: data, server: dateOf(response) } : { refused: "", server: undefined };
  } catch (error) {
    // `fetch` rejects with a TypeError when the host can't be reached; aborts pass through.
    if (error instanceof TypeError) {
      throw new LoadFailureError(UNREACHABLE, { cause: error });
    }
    throw error;
  }
}

/**
 * One frame. A browser whose clock runs ahead asks for a minute that hasn't come: the server's now,
 * then, and the bar moves onto the server's clock so it stops asking.
 */
async function requestReplay(query: ReplayQuery, at: Date, signal: AbortSignal): Promise<EventList> {
  let answer = await ask(query, at, signal);
  if ("refused" in answer && answer.refused === "replay_future" && answer.server !== undefined) {
    noteServerTime(answer.server, Date.now());
    answer = await ask(query, answer.server, signal);
  }
  if ("list" in answer) {
    noteServerAgrees(answer.server, Date.now());
    return answer.list;
  }
  throw new LoadFailureError(answer.refused === "replay_too_old" ? TOO_OLD : FAILED);
}

interface ReplayEvents {
  events: UseQueryResult<EventList>;
  /** The frame on the map: through a load or a failure the last one, never one from an earlier replay. */
  shown: EventList | undefined;
}

/**
 * `GET /v1/replay` for the view and filters at `at`, while replaying. Its key isn't `events`, so the
 * live stream never patches a past frame.
 */
function useReplayEvents(view: View, query: EventQuery, at: Date | undefined): ReplayEvents {
  const replaying = at !== undefined;
  const session = useSession(replaying);
  const filters = toReplayQuery(query);
  const events = useQuery({
    queryKey: ["replay", session, at?.toISOString(), view.zoom, view.bbox, filters],
    queryFn: ({ signal }) =>
      requestReplay(
        { ...filters, zoom: view.zoom, ...(view.bbox === undefined ? {} : { bbox: view.bbox }) },
        at ?? new Date(),
        signal,
      ),
    enabled: replaying,
    placeholderData: (previous, previousQuery) => (sameSession(previousQuery, session) ? previous : undefined),
    staleTime: () => (at !== undefined && Date.now() - at.getTime() < SETTLING_MS ? SETTLING_FRAME_MS : FRAME_MS),
    // A refusal is the server's answer, not a hiccup: asking again only delays the words.
    retry: false,
    gcTime: FRAME_GC_MS,
  });
  const last = useLastGood(events, replaying, session);
  return { events, shown: replaying ? (events.data ?? last) : undefined };
}

export { useReplayEvents };
