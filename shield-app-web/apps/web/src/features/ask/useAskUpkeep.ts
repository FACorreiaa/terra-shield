import { useEffect, useRef } from "react";

import { usePage } from "@/app/shell/usePage.ts";
import type { AskTurn } from "@/domain/askTurn.ts";
import { clearHighlight } from "@/features/map/highlight.ts";

/** A turn refused for one of these says something about Ask itself: its status is asked again. */
const STATUS_CODES = new Set(["agent_resting", "agent_off", "unreachable", "offline"]);

interface Upkeep {
  turns: readonly AskTurn[];
  stop: () => void;
  refresh: () => void;
}

/**
 * What Ask keeps in step outside its panel (DESIGN.md §10.9):
 * - Leaving `/ask`, by ✕ or for another section, stops a running answer (its actions would move a
 *   map nobody is reading beside) and clears its ring. It follows the route, not the panel, so the
 *   panel moving between the sidebar and the sheet (a window resized across 1024 px) changes nothing.
 * - A turn refused because Ask is resting, off or out of reach asks for Ask's status at once, so the
 *   field and the entry follow without waiting for the next check.
 */
function useAskUpkeep({ turns, stop, refresh }: Upkeep): void {
  const { ask } = usePage();
  const was = useRef(ask);
  useEffect(() => {
    if (was.current && !ask) {
      stop();
      clearHighlight();
    }
    was.current = ask;
  }, [ask, stop]);
  const last = turns.at(-1);
  const refused = last?.status === "error" && STATUS_CODES.has(last.error ?? "") ? last.id : undefined;
  useEffect(() => {
    if (refused !== undefined) {
      refresh();
    }
  }, [refused, refresh]);
}

export { useAskUpkeep };
