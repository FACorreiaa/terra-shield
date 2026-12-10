import { Link } from "@tanstack/react-router";
import { ChevronRight } from "lucide-react";
import type { ReactElement } from "react";
import { use, useCallback } from "react";

import { Icon } from "@/design/icons.ts";
import { hazardTypeTokens } from "@/design/tokens.gen.ts";
import { eventType, kindLabel } from "@/domain/taxonomy.ts";
import { SourceLookupContext } from "@/features/events/sourceLookup.ts";

import type { DetailState, RelatedEvent } from "./detailState.ts";
import { Eyebrow } from "./Eyebrow.tsx";

/** Opens the other report in this one's place, as a history step of its own: Back returns here. */
function RelatedLink({ related }: { related: RelatedEvent }): ReactElement {
  const source = use(SourceLookupContext).byId.get(related.source)?.name ?? related.source;
  const type = hazardTypeTokens[eventType(related.type)];
  const search = useCallback(
    (previous: Readonly<Record<string, unknown>>) => ({ ...previous, event: related.id }),
    [related.id],
  );
  return (
    <li>
      <Link
        to="."
        search={search}
        className="-mx-2 flex min-h-11 items-center gap-3 rounded-sm px-2 py-2 hover:bg-ink/8 focus-visible:outline-2 focus-visible:outline-accent"
      >
        <Icon name={type.icon} aria-label={type.label} className="size-5 shrink-0 text-muted" />
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="text-body text-ink">{source}</span>
          <span className="text-meta text-muted">
            {kindLabel(related.kind)} · {related.status === "resolved" ? "Resolved" : "Active"}
          </span>
          <span className="text-meta text-muted">{related.title}</span>
        </span>
        <ChevronRight className="size-4 shrink-0 text-muted" aria-hidden />
      </Link>
    </li>
  );
}

/** The reports to list: the detail's, or the last ones it had once its source dropped it. */
function reportsOf(state: DetailState): readonly RelatedEvent[] {
  if (state.kind === "loaded") {
    return state.detail.related;
  }
  return state.kind === "gone" ? state.related : [];
}

/**
 * The other sources' records of the same volcano (ADR 41), in the server's order: linked, never
 * merged, so each keeps its own severity, times and official record. Nothing when there are none.
 * Gone keeps them (DESIGN.md §10.3): the other sources may still publish theirs.
 */
function RelatedEvents({ state }: { state: DetailState }): ReactElement | undefined {
  const reports = reportsOf(state);
  if (reports.length === 0) {
    return undefined;
  }
  return (
    <section aria-label="Also reported by" className="flex flex-col gap-1">
      <Eyebrow>Also reported by</Eyebrow>
      <ul className="flex flex-col">
        {reports.map((related) => (
          <RelatedLink key={related.id} related={related} />
        ))}
      </ul>
    </section>
  );
}

export { RelatedEvents };
