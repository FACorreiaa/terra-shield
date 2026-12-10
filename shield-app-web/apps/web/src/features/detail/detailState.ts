import type { components, HazardEvent } from "@shield/api-client";

type EventDetail = components["schemas"]["EventDetail"];
type RelatedEvent = components["schemas"]["RelatedEvent"];

/** What `GET /v1/events/{id}` answered: the event, or that its source no longer publishes it (404). */
type DetailAnswer = { found: true; detail: EventDetail } | { found: false };

/**
 * What the event detail (DESIGN.md §10.3) shows for the selection (LiveMapModel `DetailState`).
 * Gone carries the event as last seen, when it was, so the detail can still say what it was, and
 * the other sources' reports it was linked to: theirs may still be published (DESIGN.md §10.3).
 */
type DetailState =
  | { kind: "loading" }
  | { kind: "loaded"; detail: EventDetail }
  | { kind: "gone"; last: HazardEvent | undefined; related: readonly RelatedEvent[] }
  | { kind: "failed" };

/** What was last shown of the selection, for when its source drops it. */
interface Seen {
  /** The event as last seen; undefined for a link never seen. */
  last: HazardEvent | undefined;
  /** The related reports of the last detail that loaded. */
  related: readonly RelatedEvent[];
}

/**
 * The state from the query: a failed refresh keeps the detail already shown (the query keeps its
 * data), only a first load that failed reads as failed.
 */
function detailState(answer: DetailAnswer | undefined, failed: boolean, { last, related }: Seen): DetailState {
  if (answer?.found === true) {
    return { kind: "loaded", detail: answer.detail };
  }
  if (answer?.found === false) {
    return { kind: "gone", last, related };
  }
  return failed ? { kind: "failed" } : { kind: "loading" };
}

export type { DetailAnswer, DetailState, EventDetail, RelatedEvent };
export { detailState };
