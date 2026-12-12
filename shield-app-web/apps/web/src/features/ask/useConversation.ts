import type { Dispatch, SetStateAction } from "react";
import { useCallback, useRef, useState } from "react";

import type { AskTurn, StreamEvent } from "@/domain/askTurn.ts";
import { applyEvent, endTurn, startTurn, withEffect } from "@/domain/askTurn.ts";

import type { AgentMessage, TurnEnd } from "./askApi.ts";
import { askTurn, clearConversation } from "./askApi.ts";
import type { SendOptions } from "./askState.ts";

/** The capabilities this panel applies (docs/agent.md "Client actions"); the model offers no others. */
const CAPABILITIES = [
  "map.fit",
  "map.flyTo",
  "filters.set",
  "layer.set:detections",
  "layer.set:conflicts",
  "layer.set:flights",
  "event.open",
  "country.open",
  "events.highlight",
];

type Update = (turn: AskTurn) => AskTurn;

function updater(setTurns: Dispatch<SetStateAction<readonly AskTurn[]>>, id: number): (update: Update) => void {
  return (update) => {
    setTurns((turns) => turns.map((turn) => (turn.id === id ? update(turn) : turn)));
  };
}

/** How the request ended, on a turn the stream hasn't already ended. */
function ended(end: TurnEnd): Update {
  // A stream that closed without `done` or `error` was cut off.
  const how = end.ok
    ? { status: "error" as const, error: "cut_off" }
    : { status: "error" as const, error: end.code, retryAfter: end.retryAfter };
  return (turn) => endTurn(turn, how);
}

interface Run {
  body: AgentMessage;
  signal: AbortSignal;
  onEvent: (event: StreamEvent) => void;
  update: (update: Update) => void;
  /** Called once the request is over, however it ended. */
  after: () => void;
}

/**
 * Runs one request to its end. A Stop (an abort) ends the turn as stopped; a stream that breaks for
 * any other reason mid-answer (the connection dropped) was cut off, and says so with "Ask again".
 */
async function run({ body, signal, onEvent, update, after }: Run): Promise<void> {
  try {
    update(ended(await askTurn({ body, signal, onEvent })));
  } catch {
    const how = signal.aborted ? { status: "stopped" as const } : { status: "error" as const, error: "cut_off" };
    update((turn) => endTurn(turn, how));
  }
  after();
}

interface Conversation {
  turns: readonly AskTurn[];
  running: boolean;
  /** The provider id the conversation's first turn reported. */
  provider: string | undefined;
  send: (question: string, options: SendOptions) => void;
  stop: () => void;
  startOver: () => void;
}

/** The conversation's turns and the one request running, with Stop and starting over. */
function useConversation(): Conversation {
  const [turns, setTurns] = useState<readonly AskTurn[]>([]);
  const [running, setRunning] = useState(false);
  const [provider, setProvider] = useState<string>();
  const conversation = useRef<string>(undefined);
  const request = useRef<AbortController>(undefined);
  /** A conversation New conversation forgot while its turn was still running: deleted once that turn ends. */
  const forgotten = useRef<string>(undefined);

  const send = useCallback((question: string, { context, apply }: SendOptions) => {
    if (request.current !== undefined) {
      return;
    }
    const controller = new AbortController();
    request.current = controller;
    const id = Date.now();
    const update = updater(setTurns, id);
    setTurns((all) => [...all, startTurn(id, question)]);
    setRunning(true);
    const onEvent = (event: StreamEvent): void => {
      // A chunk read before Stop or New conversation can still hold events: none of them count.
      if (controller.signal.aborted) {
        return;
      }
      if (event.name === "conversation") {
        conversation.current = event.data.id;
        setProvider((was) => was ?? event.data.provider);
      }
      const effect = event.name === "action" ? apply(event.data) : undefined;
      if (effect !== undefined) {
        update((turn) => withEffect(turn, effect));
      }
      update((turn) => applyEvent(turn, event));
    };
    const body: AgentMessage = {
      ...(conversation.current === undefined ? {} : { conversationId: conversation.current }),
      message: question,
      context,
      capabilities: CAPABILITIES,
    };
    const after = (): void => {
      request.current = undefined;
      setRunning(false);
      // The server may still be saving the stopped turn: deleting before it ends could leave it kept.
      const gone = forgotten.current;
      forgotten.current = undefined;
      if (gone !== undefined) {
        void clearConversation(gone);
      }
    };
    void run({ body, signal: controller.signal, onEvent, update, after });
  }, []);

  const stop = useCallback(() => {
    request.current?.abort();
  }, []);

  const startOver = useCallback(() => {
    const id = conversation.current;
    conversation.current = undefined;
    if (request.current === undefined) {
      if (id !== undefined) {
        void clearConversation(id);
      }
    } else {
      forgotten.current = id;
      request.current.abort();
    }
    setTurns([]);
    setProvider(undefined);
  }, []);

  return { turns, running, provider, send, stop, startOver };
}

export { useConversation };
