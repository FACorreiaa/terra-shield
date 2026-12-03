import { useMemo } from "react";

import type { StatCell } from "@/domain/statStrip.ts";
import { liveMapCells } from "@/domain/statStrip.ts";
import { useReplay } from "@/features/replay/replayContext.ts";

import { useLiveMap } from "./liveMapContext.ts";

/** The strip's cells for what the map shows; resolved events never count (StatStrip.swift), and replay has none. */
function useCells(): readonly StatCell[] {
  const { shown, query } = useLiveMap();
  const replaying = useReplay().at !== undefined;
  const includesResolved = query.includeResolved && !replaying;
  return useMemo(() => liveMapCells(shown, includesResolved), [shown, includesResolved]);
}

export { useCells };
