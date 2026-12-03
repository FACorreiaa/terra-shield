import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { EmptyState } from "@/components/EmptyState.tsx";

import { alertGroups } from "./alertGroups.ts";
import { AlertRow } from "./AlertRow.tsx";
import { markAllRead, useAlertState } from "./alertStore.ts";
import { CHECKED_WHILE_OPEN } from "./alertWords.ts";

/** A gap older than a day is old news; the notice goes. */
const MISSED_NOTICE_MS = 86_400_000;

function MissedNotice({ missedAt, now }: { missedAt: string | undefined; now: Date }): ReactElement | undefined {
  if (missedAt === undefined || now.getTime() - Date.parse(missedAt) > MISSED_NOTICE_MS) {
    return undefined;
  }
  return (
    <p className="rounded-sm border border-hairline px-3 py-2 text-meta text-ink">
      Some changes may have been missed while Aegis Terra wasn’t connected.
    </p>
  );
}

/**
 * The alert center (`/alerts`, key 4; DESIGN.md §10.5), browser-local: what the saved regions'
 * preferences let through while a tab was open, grouped Today, Yesterday, Earlier.
 */
/** Why "Mark all read" is off with alerts still unread (DESIGN.md §10.5: no dismiss-all for extreme). */
const EXTREME_ONE_BY_ONE = "Extreme alerts are marked read when you open them.";

function AlertCenter({ now }: { now: Date }): ReactElement {
  const { alerts, missedAt } = useAlertState();
  const groups = useMemo(() => alertGroups(alerts, now), [alerts, now]);
  // Extreme alerts are read one by one: "Mark all read" leaves them.
  const markable = alerts.some((each) => !each.read && each.severity !== "extreme");
  const markAll = useCallback(() => {
    markAllRead();
  }, []);
  return (
    <div className="flex flex-col gap-3 py-3">
      <div className="flex flex-col gap-3 px-4">
        <p className="text-meta text-muted">{CHECKED_WHILE_OPEN}</p>
        <MissedNotice missedAt={missedAt} now={now} />
      </div>
      {groups.length === 0 ? (
        <EmptyState>
          <p className="text-body text-muted">
            No alerts. You&apos;ll see official warnings and observed events for your saved regions here.
          </p>
        </EmptyState>
      ) : (
        <>
          <div className="px-4">
            <button
              type="button"
              onClick={markAll}
              disabled={!markable}
              className="-ml-2 min-h-11 rounded-sm px-2 text-body font-semibold text-accent hover:underline focus-visible:outline-2 focus-visible:outline-accent disabled:text-muted disabled:no-underline"
            >
              Mark all read
            </button>
            {!markable && alerts.some((each) => !each.read) ? (
              <p className="text-meta text-muted">{EXTREME_ONE_BY_ONE}</p>
            ) : undefined}
          </div>
          {groups.map((group) => (
            <section key={group.label} aria-label={group.label} className="flex flex-col">
              <h2 className="px-4 pb-1 text-micro text-muted uppercase">{group.label}</h2>
              <ul className="flex flex-col">
                {group.alerts.map((alert) => (
                  <AlertRow key={alert.id} alert={alert} now={now} />
                ))}
              </ul>
            </section>
          ))}
        </>
      )}
    </div>
  );
}

export { AlertCenter };
