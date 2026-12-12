import { useNavigate, useSearch } from "@tanstack/react-router";
import { X } from "lucide-react";
import type { ReactElement } from "react";
import { use, useCallback, useEffect } from "react";

import { SheetDetentSetter } from "@/app/shell/sheetDetents.ts";
import { useIsWide } from "@/app/shell/useBreakpoint.ts";

import { AskConversation } from "./AskConversation.tsx";
import { AskCountry } from "./AskCountry.tsx";
import { AskNotice } from "./AskNotice.tsx";
import { useAsk } from "./askState.ts";

const NEW_CONVERSATION =
  "min-h-11 shrink-0 rounded-sm px-2 text-body font-semibold text-accent hover:underline focus-visible:outline-2 focus-visible:outline-accent";
const CLOSE =
  "flex size-11 shrink-0 items-center justify-center rounded-sm text-muted hover:bg-ink/8 hover:text-ink focus-visible:outline-2 focus-visible:outline-accent";

/** "Ask", New conversation once there is one, and ✕ back to the map (DESIGN.md §10.9 "Header"). */
function AskHeader({
  onStartOver,
  onClose,
}: {
  onStartOver: (() => void) | undefined;
  onClose: () => void;
}): ReactElement {
  const wide = useIsWide();
  return (
    <header className="flex items-center gap-2 px-4 pt-3">
      {/* On a phone the sheet's header carries the page's h1. */}
      {wide ? <h1 className="flex-1 text-title text-ink">Ask</h1> : <h2 className="flex-1 text-title text-ink">Ask</h2>}
      {onStartOver === undefined ? undefined : (
        <button type="button" onClick={onStartOver} className={NEW_CONVERSATION}>
          New conversation
        </button>
      )}
      <button type="button" onClick={onClose} aria-label="Close Ask" title="Close Ask" className={CLOSE}>
        <X aria-hidden className="size-4" />
      </button>
    </header>
  );
}

/**
 * Leaving Ask, by ✕ or for another section, stops a running answer: its actions would move a map
 * nobody is reading beside (DESIGN.md §10.9 "Closing"). The conversation stays for the next visit.
 * On a phone Ask opens at half height, so the map and every move Ask makes stay in view.
 */
function useAskVisit(stop: () => void): void {
  const setDetent = use(SheetDetentSetter);
  useEffect(() => {
    setDetent?.("medium");
  }, [setDetent]);
  useEffect(
    () => () => {
      stop();
    },
    [stop],
  );
}

/**
 * Ask (`/ask`, ADR 40): a conversation about what is on the map, in the sidebar on a desktop and in
 * the map's sheet on a phone. A country an answer opens stacks over it, the conversation kept below.
 */
function AskSection(): ReactElement {
  const ask = useAsk();
  const { country } = useSearch({ from: "/_app/ask" });
  const navigate = useNavigate();
  useAskVisit(ask.stop);
  const close = useCallback(() => {
    ask.stop();
    void navigate({ to: "/map", search: {} });
  }, [ask, navigate]);
  const retry = useCallback(() => {
    ask.retry();
  }, [ask]);
  const back = useCallback(() => {
    void navigate({ to: "/ask", search: (previous) => ({ ...previous, country: undefined }) });
  }, [navigate]);
  return (
    <section aria-label="Ask" className="flex min-h-full flex-col">
      {country === undefined ? undefined : <AskCountry iso2={country} onBack={back} />}
      <div hidden={country !== undefined} className="flex min-h-full flex-1 flex-col">
        <AskHeader onStartOver={ask.turns.length === 0 ? undefined : ask.startOver} onClose={close} />
        <AskNotice status={ask.status} onRetry={retry} />
        {ask.info === undefined ? undefined : <AskConversation info={ask.info} paused={ask.status !== "on"} />}
      </div>
    </section>
  );
}

export { AskSection };
