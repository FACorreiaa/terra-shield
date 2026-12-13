import { use, useCallback } from "react";

import { SheetDetentSetter } from "@/app/shell/sheetDetents.ts";
import { clearHighlight } from "@/features/map/highlight.ts";

import { useAsk } from "./askState.ts";
import { useAskActions } from "./useAskActions.ts";
import { useAskContext } from "./useAskContext.ts";

/**
 * Asks a question from the field or an example: with the map's state, the answer's actions applied,
 * the last answer's highlight cleared, and on a phone the sheet back at half height so the map and
 * Ask's moves show (DESIGN.md §10.9). Does nothing while `paused` (Ask resting or out of reach).
 */
function useAskQuestion(paused: boolean): (question: string) => void {
  const { send, running } = useAsk();
  const setDetent = use(SheetDetentSetter);
  const context = useAskContext();
  const apply = useAskActions();
  return useCallback(
    (question: string) => {
      // One answer at a time: an older turn's "Ask again" mid-answer would clear the live ring.
      if (paused || running) {
        return;
      }
      clearHighlight();
      send(question, { context: context(), apply });
      setDetent?.("medium");
    },
    [paused, running, send, context, apply, setDetent],
  );
}

export { useAskQuestion };
