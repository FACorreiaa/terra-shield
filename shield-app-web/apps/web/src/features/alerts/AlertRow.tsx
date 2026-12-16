import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { use, useCallback, useMemo } from "react";

import { useIsWide } from "@/app/shell/useBreakpoint.ts";
import type { Alert } from "@/domain/alerts.ts";
import { label } from "@/domain/freshness.ts";
import { SourceLookupContext } from "@/features/events/sourceLookup.ts";
import { useClockZone } from "@/features/settings/timePrefs.ts";
import { cn } from "@/lib/utils.ts";

import { AlertFacts } from "./AlertFacts.tsx";
import { markRead } from "./alertStore.ts";

/**
 * One alert (DESIGN.md §10.5): severity, urgency and certainty as separate labelled fields, the kind,
 * region, source and time. Opening it marks it read; on a desktop the event opens beside the list.
 */
function AlertRow({ alert, now }: { alert: Alert; now: Date }): ReactElement {
  const zone = useClockZone();
  const wide = useIsWide();
  const source = use(SourceLookupContext).byId.get(alert.source)?.name ?? alert.source;
  const search = useMemo(() => ({ event: alert.eventId }), [alert.eventId]);
  const read = useCallback(() => {
    markRead(alert.id);
  }, [alert.id]);
  return (
    <li>
      <Link
        to={wide ? "/alerts" : "/map"}
        search={search}
        onClick={read}
        className="flex gap-3 px-4 py-3 hover:bg-raised/60 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent"
      >
        <span
          aria-hidden
          className={cn("mt-2 size-2 shrink-0 rounded-full", alert.read ? "bg-transparent" : "bg-accent")}
        />
        {/* Blocks, not spans: the facts hold a list of terms, which a span may not. */}
        <div className="flex min-w-0 flex-col gap-1.5">
          {alert.read ? undefined : <span className="sr-only">Unread.</span>}
          <span className="text-headline text-ink">{alert.title}</span>
          <span className="text-meta text-muted">
            {alert.regionName} · {source} · {label(new Date(alert.at), zone, now)}
          </span>
          <AlertFacts alert={alert} />
          {alert.replayed ? <span className="text-meta text-muted">While you were away</span> : undefined}
        </div>
      </Link>
    </li>
  );
}

export { AlertRow };
