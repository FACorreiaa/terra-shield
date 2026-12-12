import { createContext, use } from "react";

import type { ReplayPosition, ReplayRange } from "@/domain/replay.ts";

/** Replay (ADR 39): whether the map shows a past minute, which, and the ways to change it. */
interface Replay {
  /** Where the bar stands; undefined while the map is live. */
  bar: ReplayPosition | undefined;
  /** The minute asked for; undefined while the map is live. */
  at: Date | undefined;
  /** The present the bar measures from: the server's, when this browser's clock is off. */
  now: Date;
  /** Shows the frame at `position` of the open range. */
  show: (position: number) => void;
  setRange: (range: ReplayRange) => void;
  /** Starts replay, on the map if another section is open, or goes back to live. */
  toggle: () => void;
  /** Back to live. */
  close: () => void;
}

const ReplayContext = createContext<Replay | undefined>(undefined);

function useReplay(): Replay {
  const value = use(ReplayContext);
  if (value === undefined) {
    throw new Error("useReplay needs a ReplayProvider above it");
  }
  return value;
}

export type { Replay };
export { ReplayContext, useReplay };
