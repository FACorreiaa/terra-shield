import type { ReactElement, ReactNode } from "react";
import { useCallback, useMemo, useState } from "react";

import type { FrontWeek } from "@/domain/frontLine.ts";
import { listed } from "@/domain/sources.ts";
import { setFront, useMapPrefs } from "@/features/map/mapPrefs.ts";
import { useReplay } from "@/features/replay/replayContext.ts";
import { useSources } from "@/features/sources/useSources.ts";

import type { FrontLine } from "./frontLineContext.ts";
import { FrontLineContext } from "./frontLineContext.ts";
import { useFrontData } from "./useFrontData.ts";

const SOURCE_ID = "viina";

/** The chosen date's index, else the newest day's: a date, so a new week keeps the same day. */
function dayIndex(week: FrontWeek | undefined, chosen: string | undefined): number | undefined {
  const days = week?.days ?? [];
  const found = days.findIndex((each) => each.date === chosen);
  if (found !== -1) {
    return found;
  }
  return days.length === 0 ? undefined : days.length - 1;
}

/**
 * Front line changes (Ukraine): shown only while the server lists `viina` (spec §5: production
 * switches it on without an app release), never during Replay (spec §6.8).
 */
function FrontLineProvider({ children }: { children: ReactNode }): ReactElement {
  const sources = useSources().data;
  const viina = sources === undefined ? undefined : listed(sources).find((source) => source.id === SOURCE_ID);
  const available = viina !== undefined;
  const stale = viina?.stale === true;
  const { front: wanted } = useMapPrefs();
  const replaying = useReplay().at !== undefined;
  const shown = available && wanted && !replaying;
  const data = useFrontData(shown);
  const [chosen, setChosen] = useState<string>();
  const { week } = data;
  const day = dayIndex(week, chosen);
  const toggle = useCallback(() => {
    setFront(!wanted);
  }, [wanted]);
  const setDay = useCallback(
    (index: number) => {
      // The newest day is no choice: it stays "newest", so the next published day takes over.
      const newest = week === undefined ? -1 : week.days.length - 1;
      setChosen(index === newest ? undefined : week?.days[index]?.date);
    },
    [week],
  );
  const value = useMemo<FrontLine>(
    () => ({ ...data, available, shown, toggle, stale, day, setDay }),
    [data, available, shown, toggle, stale, day, setDay],
  );
  return <FrontLineContext value={value}>{children}</FrontLineContext>;
}

export { FrontLineProvider };
