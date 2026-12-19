import type { FrontWeek } from "@/domain/frontLine.ts";

/**
 * Whether `date` is one of the week's published days. No week (a refetch answered "not loaded
 * yet") has no days, so a detail open on one closes rather than stay open with nothing in it.
 */
function dayInWeek(week: FrontWeek | undefined, date: string): boolean {
  return week?.days.some((day) => day.date === date) ?? false;
}

export { dayInWeek };
