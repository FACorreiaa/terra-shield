import type { ReactElement } from "react";
import { useCallback, useEffect, useRef } from "react";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { spokenEnding } from "@/domain/askWords.ts";

import type { AgentInfo } from "./askApi.ts";
import { AskComposer } from "./AskComposer.tsx";
import { AskIntro } from "./AskIntro.tsx";
import { useAsk } from "./askState.ts";
import { AskTurnView } from "./AskTurnView.tsx";
import { useAskQuestion } from "./useAskQuestion.ts";

/**
 * The questions and answers so far, or the intro, over the question field. `paused` while Ask rests or
 * can't be reached: earlier turns stay, and nothing new is asked.
 */
function AskConversation({ info, paused }: { info: AgentInfo; paused: boolean }): ReactElement {
  const { turns, running, provider, stop } = useAsk();
  const { selectedId, select, now } = useLiveMap();
  const onAsk = useAskQuestion(paused);
  const labelOf = useCallback(
    (id: string) => info.providers.find((each) => each.id === id)?.label ?? id,
    [info.providers],
  );
  const fallback = info.providers.find((each) => each.id === info.defaultProvider)?.label;
  const last = turns.at(-1);
  const list = useRef<HTMLOListElement>(null);
  // The newest turn stays in view above the field as it grows, as a chat does.
  const growth = `${turns.length}:${last?.answer.length ?? 0}:${last?.status ?? ""}`;
  const seen = useRef("");
  useEffect(() => {
    if (seen.current !== growth) {
      seen.current = growth;
      list.current?.lastElementChild?.scrollIntoView({ block: "end" });
    }
  }, [growth]);
  return (
    <>
      {turns.length === 0 ? (
        <AskIntro onAsk={onAsk} provider={provider ?? fallback} disclaimer={info.disclaimer} />
      ) : (
        <ol
          ref={list}
          aria-label="Conversation"
          className="flex flex-1 scroll-mb-28 flex-col gap-6 px-4 py-4 *:scroll-mb-28"
        >
          {turns.map((turn) => (
            <AskTurnView
              key={turn.id}
              turn={turn}
              labelOf={labelOf}
              disclaimer={info.disclaimer}
              selectedId={selectedId}
              onSelect={select}
              onAskAgain={onAsk}
              canAsk={!running && !paused}
              now={now}
            />
          ))}
        </ol>
      )}
      {/* How the turn ended is read once, never word by word as it streams. */}
      <output className="sr-only">{last === undefined ? "" : (spokenEnding(last) ?? "")}</output>
      <AskComposer running={running} disabled={paused} limit={info.limits.messageChars} onSend={onAsk} onStop={stop} />
    </>
  );
}

export { AskConversation };
