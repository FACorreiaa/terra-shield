import type { HazardEvent } from "@shield/api-client";
import { useMemo, useState } from "react";

import type { EventShape } from "@/domain/geo.ts";
import { eventShape } from "@/domain/geo.ts";
import type { DetailAnswer, DetailState, EventDetail, RelatedEvent } from "@/features/detail/detailState.ts";
import { detailState } from "@/features/detail/detailState.ts";
import { useEventDetail } from "@/features/detail/useEventDetail.ts";

interface SelectedEvent {
  selected: HazardEvent | undefined;
  detail: DetailState | undefined;
  selectedShape: EventShape | undefined;
}

/**
 * The last answer for this id: a newer copy refetches under a new key, and if that fetch fails the
 * detail already shown stays (LiveMapModel keeps it; a query's placeholder ends with the fetch).
 */
function useHeldAnswer(id: string | undefined, data: DetailAnswer | undefined): DetailAnswer | undefined {
  const [held, setHeld] = useState<{ id: string; answer: DetailAnswer }>();
  if (id !== undefined && data !== undefined && (held?.id !== id || held?.answer !== data)) {
    setHeld({ id, answer: data });
  }
  return data ?? (held !== undefined && held.id === id ? held.answer : undefined);
}

const NONE: readonly RelatedEvent[] = [];

/** The related reports of the last detail that loaded for this id, kept once its source drops it. */
function useLastRelated(id: string | undefined, loaded: EventDetail | undefined): readonly RelatedEvent[] {
  const [kept, setKept] = useState<{ id: string; related: readonly RelatedEvent[] }>();
  if (id !== undefined && loaded !== undefined && (kept?.id !== id || kept.related !== loaded.related)) {
    setKept({ id, related: loaded.related });
  }
  return kept !== undefined && kept.id === id ? kept.related : NONE;
}

/**
 * The selection in full (LiveMapModel `selectedEvent`): the map's copy, the fresher one, else the
 * detail's own (a shared link, an event panned away or folded into a cluster), else the event as
 * last seen once its source has dropped it. Keyed on the id, so none of those closes the detail.
 */
function useSelectedEvent(
  selectedId: string | undefined,
  list: readonly HazardEvent[],
  chosen: HazardEvent | undefined,
): SelectedEvent {
  const listed = useMemo(() => list.find((event) => event.id === selectedId), [list, selectedId]);
  const query = useEventDetail(selectedId, listed?.updatedAt);
  const answer = useHeldAnswer(selectedId, query.data);
  const loaded = answer?.found === true ? answer.detail : undefined;
  const current = listed ?? loaded ?? chosen;
  const [seen, setSeen] = useState<HazardEvent>();
  // Adjusted during render: the last copy seen, for "gone".
  if (current !== undefined && current !== seen) {
    setSeen(current);
  }
  const last = seen?.id === selectedId ? seen : undefined;
  const related = useLastRelated(selectedId, loaded);
  const selectedShape = useMemo(() => (loaded === undefined ? undefined : eventShape(loaded.geometry)), [loaded]);
  return {
    selected: current ?? last,
    detail:
      selectedId === undefined ? undefined : detailState(answer, query.isError, { last: current ?? last, related }),
    selectedShape,
  };
}

export { useHeldAnswer, useSelectedEvent };
