import { useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { use, useCallback, useEffect } from "react";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { SheetDetentSetter } from "@/app/shell/sheetDetents.ts";
import { useIsWide } from "@/app/shell/useBreakpoint.ts";

import { AskConversation } from "./AskConversation.tsx";
import { useAsk } from "./askState.ts";

const HEADER_BUTTON =
  "min-h-11 shrink-0 rounded-sm px-2 text-body font-semibold text-accent hover:underline focus-visible:outline-2 focus-visible:outline-accent";

/** "Ask", with New conversation once there is one, and on a phone Close back to the map. */
function AskHeader({ onStartOver }: { onStartOver: (() => void) | undefined }): ReactElement {
  const wide = useIsWide();
  const navigate = useNavigate();
  const close = useCallback(() => {
    void navigate({ to: "/map", search: {} });
  }, [navigate]);
  return (
    <header className="flex items-center gap-2 px-4 pt-3">
      {/* On a phone the sheet's header carries the page's h1. */}
      {wide ? <h1 className="flex-1 text-title text-ink">Ask</h1> : <h2 className="flex-1 text-title text-ink">Ask</h2>}
      {onStartOver === undefined ? undefined : (
        <button type="button" onClick={onStartOver} className={HEADER_BUTTON}>
          New conversation
        </button>
      )}
      {wide ? undefined : (
        <button type="button" onClick={close} className={HEADER_BUTTON}>
          Close
        </button>
      )}
    </header>
  );
}

/**
 * Ask (`/ask`, ADR 40): a conversation about what is on the map, in the sidebar on a desktop and at
 * full height in the phone's sheet. The map stays live beside it, and answers can move it.
 */
function AskSection(): ReactElement {
  const ask = useAsk();
  const { now } = useLiveMap();
  const setDetent = use(SheetDetentSetter);
  useEffect(() => {
    setDetent?.("large");
  }, [setDetent]);
  return (
    <section aria-label="Ask" className="flex min-h-full flex-col">
      <AskHeader onStartOver={ask.turns.length === 0 ? undefined : ask.startOver} />
      {ask.info === undefined ? (
        <p className="px-4 py-4 text-body text-muted">Ask isn’t available right now.</p>
      ) : (
        <AskConversation info={ask.info} now={now} />
      )}
    </section>
  );
}

export { AskSection };
