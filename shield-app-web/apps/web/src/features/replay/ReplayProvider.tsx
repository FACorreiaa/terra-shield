import type { ReactElement, ReactNode } from "react";
import { useCallback, useEffect, useMemo, useState } from "react";

import type { ReplayPosition, ReplayRange } from "@/domain/replay.ts";
import { current, frameAt, startReplay, withRange } from "@/domain/replay.ts";
import { serverNow, useServerNow } from "@/lib/serverClock.ts";

import { onLeaveReplay } from "./leaveReplay.ts";
import type { Replay } from "./replayContext.ts";
import { ReplayContext } from "./replayContext.ts";

interface ReplayProviderProps {
  /** The Monitor is open: the only section that replays. */
  onMap: boolean;
  /** Opens the Monitor, keeping the selection. */
  goToMap: () => void;
  children: ReactNode;
}

/**
 * Where replay stands, in memory only: a reload or a shared link is always live. The other sections
 * (a country, a saved region, the alerts) say how things are now, so the map beside them is live too,
 * and the Monitor picks replay up where it was.
 */
function ReplayProvider({ onMap, goToMap, children }: ReplayProviderProps): ReactElement {
  const [held, setHeld] = useState<ReplayPosition>();
  useEffect(
    () =>
      onLeaveReplay(() => {
        setHeld(undefined);
      }),
    [],
  );
  // The grid ends at the present, however long the bar was open or held off the Monitor; the time it
  // stands at stays put. The present is the server's: a browser clock that runs ahead would name
  // minutes that haven't come.
  const now = useServerNow();
  const bar = useMemo(() => (onMap && held !== undefined ? current(held, now) : undefined), [onMap, held, now]);
  const replaying = bar !== undefined;
  const show = useCallback((position: number) => {
    setHeld((was) => (was === undefined ? was : { ...current(was, serverNow()), position }));
  }, []);
  const setRange = useCallback((range: ReplayRange) => {
    setHeld((was) => (was === undefined ? was : withRange(was, range, serverNow())));
  }, []);
  const close = useCallback(() => {
    setHeld(undefined);
  }, []);
  const toggle = useCallback(() => {
    if (replaying) {
      setHeld(undefined);
      return;
    }
    setHeld((was) => was ?? startReplay(serverNow()));
    if (!onMap) {
      goToMap();
    }
  }, [replaying, onMap, goToMap]);
  const value = useMemo<Replay>(
    () => ({ bar, at: bar === undefined ? undefined : frameAt(bar), now, show, setRange, toggle, close }),
    [bar, now, show, setRange, toggle, close],
  );
  return <ReplayContext value={value}>{children}</ReplayContext>;
}

export { ReplayProvider };
