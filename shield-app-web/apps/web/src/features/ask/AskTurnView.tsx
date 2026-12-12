import type { ReactElement } from "react";
import { useCallback } from "react";

import type { AskTurn } from "@/domain/askTurn.ts";
import { emptyAnswerWords, errorWords, toolWords } from "@/domain/askWords.ts";
import { EventList } from "@/features/events/EventList.tsx";

import { FiltersChanged } from "./FiltersChanged.tsx";
import { useCitedEvents } from "./useCitedEvents.ts";

interface AskTurnViewProps {
  turn: AskTurn;
  /** The provider labels by id, for "Answered by …" after a failover. */
  labelOf: (provider: string) => string;
  disclaimer: string;
  selectedId: string | undefined;
  onSelect: (id: string) => void;
  onAskAgain: (question: string) => void;
  now: Date;
}

/** The events the answer is about, as rows that open them. */
type RowProps = Pick<AskTurnViewProps, "selectedId" | "onSelect" | "now">;

function Citations({
  ids,
  selectedId,
  onSelect,
  now,
}: { ids: readonly string[] } & RowProps): ReactElement | undefined {
  const { events, more } = useCitedEvents(ids);
  if (events.length === 0) {
    return undefined;
  }
  return (
    <section aria-label="Events in this answer" className="-mx-4 flex flex-col">
      <h3 className="px-4 pt-2 text-micro tracking-[0.08em] text-muted uppercase">Events in this answer</h3>
      <EventList events={events} selectedId={selectedId} onSelect={onSelect} now={now} />
      {more > 0 ? <p className="px-4 text-meta text-muted">{`${more} more not listed.`}</p> : undefined}
    </section>
  );
}

/** What the answer says, or why there is none. */
function Answer({ turn, onAskAgain }: Pick<AskTurnViewProps, "turn" | "onAskAgain">): ReactElement {
  const { question } = turn;
  const askAgain = useCallback(() => {
    onAskAgain(question);
  }, [onAskAgain, question]);
  if (turn.status === "error") {
    return (
      <div className="flex flex-col items-start gap-1">
        <p className="text-body text-warning">{errorWords(turn.error ?? "", turn.retryAfter)}</p>
        <button
          type="button"
          onClick={askAgain}
          className="min-h-11 rounded-sm text-body font-semibold text-accent hover:underline focus-visible:outline-2 focus-visible:outline-accent"
        >
          Ask again
        </button>
      </div>
    );
  }
  const empty = turn.answer.trim() === "";
  return (
    <div className="flex flex-col gap-1">
      {empty && turn.status === "done" ? <p className="text-body text-muted">{emptyAnswerWords(turn)}</p> : undefined}
      {empty ? undefined : <p className="text-body whitespace-pre-wrap text-ink">{turn.answer}</p>}
      {turn.status === "running" ? (
        <p className="text-meta text-muted motion-safe:animate-pulse">{toolWords(turn.tool)}</p>
      ) : undefined}
      {turn.status === "stopped" ? <p className="text-meta text-muted">Stopped.</p> : undefined}
    </div>
  );
}

/** One question and its answer, with the events it is about and the disclaimer beside it (ADR 40). */
function AskTurnView(props: AskTurnViewProps): ReactElement {
  const { turn, labelOf, disclaimer, onAskAgain, selectedId, onSelect, now } = props;
  return (
    <li className="flex flex-col gap-2" data-ask-turn={turn.status}>
      <p className="max-w-[85%] self-end rounded-lg bg-raised px-3 py-2 text-body whitespace-pre-wrap text-ink">
        <span className="sr-only">You asked: </span>
        {turn.question}
      </p>
      <Answer turn={turn} onAskAgain={onAskAgain} />
      {turn.filters === undefined ? undefined : <FiltersChanged change={turn.filters} />}
      {turn.failover === undefined ? undefined : (
        <p className="text-meta text-muted">{`Answered by ${labelOf(turn.failover)}`}</p>
      )}
      {turn.status === "done" ? (
        <>
          <Citations ids={turn.citations} selectedId={selectedId} onSelect={onSelect} now={now} />
          <p className="text-meta text-muted">{disclaimer}</p>
        </>
      ) : undefined}
    </li>
  );
}

export { AskTurnView };
