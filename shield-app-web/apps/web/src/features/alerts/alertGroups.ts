import type { Alert } from "@/domain/alerts.ts";

type GroupLabel = "Today" | "Yesterday" | "Earlier";

interface AlertGroup {
  label: GroupLabel;
  alerts: readonly Alert[];
}

const LABELS: readonly GroupLabel[] = ["Today", "Yesterday", "Earlier"];
const YESTERDAY = 1;
const EARLIER = 2;

/** Local midnight of `date`'s day. */
function dayStart(date: Date): number {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
}

/** 0 today, 1 yesterday, 2 anything before (by the reader's own calendar). */
function groupIndex(at: Date, now: Date): number {
  const today = dayStart(now);
  if (at.getTime() >= today) {
    return 0;
  }
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - YESTERDAY).getTime();
  return at.getTime() >= yesterday ? YESTERDAY : EARLIER;
}

/** Today, Yesterday, Earlier (DESIGN.md §10.5), each newest first; empty groups left out. */
function alertGroups(alerts: readonly Alert[], now: Date): AlertGroup[] {
  const buckets: Alert[][] = [[], [], []];
  for (const alert of alerts) {
    buckets[groupIndex(new Date(alert.at), now)]?.push(alert);
  }
  return LABELS.map((label, index) => ({
    label,
    alerts: (buckets[index] ?? []).toSorted((left, right) => Date.parse(right.at) - Date.parse(left.at)),
  })).filter((group) => group.alerts.length > 0);
}

export type { AlertGroup };
export { alertGroups };
