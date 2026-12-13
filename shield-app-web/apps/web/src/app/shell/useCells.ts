import { useMemo } from "react";

import { counted } from "@/domain/replay.ts";
import type { StatCell } from "@/domain/statStrip.ts";
import { liveMapCells } from "@/domain/statStrip.ts";
import { useReplay } from "@/features/replay/replayContext.ts";

import { useLiveMap } from "./liveMapContext.ts";

/**
 * The strip's cells for what the map shows; resolved events never count (StatStrip.swift), and replay
 * has none. Before Shield's record the counts are unknown, not zero.
 */
function useCells(): readonly StatCell[] {
  const { shown, query } = useLiveMap();
  const replaying = useReplay().at !== undefined;
  const includesResolved = query.includeResolved && !replaying;
  return useMemo(() => liveMapCells(counted(shown), includesResolved), [shown, includesResolved]);
}

export { useCells };
