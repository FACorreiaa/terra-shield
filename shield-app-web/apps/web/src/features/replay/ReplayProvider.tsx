import type { ReactElement, ReactNode } from "react";
import { useCallback, useMemo, useState } from "react";

import type { ReplayPosition, ReplayRange } from "@/domain/replay.ts";
import { frameAt, startReplay, withRange } from "@/domain/replay.ts";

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
  const bar = onMap ? held : undefined;
  const replaying = bar !== undefined;
  const show = useCallback((position: number) => {
    setHeld((was) => (was === undefined ? was : { ...was, position }));
  }, []);
  const setRange = useCallback((range: ReplayRange) => {
    setHeld((was) => (was === undefined ? was : withRange(was, range, new Date())));
  }, []);
  const close = useCallback(() => {
    setHeld(undefined);
  }, []);
  const toggle = useCallback(() => {
    if (replaying) {
      setHeld(undefined);
      return;
    }
    setHeld((was) => was ?? startReplay(new Date()));
    if (!onMap) {
      goToMap();
    }
  }, [replaying, onMap, goToMap]);
  const value = useMemo<Replay>(
    () => ({ bar, at: bar === undefined ? undefined : frameAt(bar), show, setRange, toggle, close }),
    [bar, show, setRange, toggle, close],
  );
  return <ReplayContext value={value}>{children}</ReplayContext>;
}

export { ReplayProvider };
