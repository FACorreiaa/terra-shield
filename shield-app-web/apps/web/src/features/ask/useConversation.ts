import type { Dispatch, SetStateAction } from "react";
import { useCallback, useRef, useState } from "react";

import type { AskTurn, StreamEvent } from "@/domain/askTurn.ts";
import { applyEvent, endTurn, startTurn } from "@/domain/askTurn.ts";

import type { AgentMessage, TurnEnd } from "./askApi.ts";
import { askTurn, clearConversation } from "./askApi.ts";
import type { SendOptions } from "./askState.ts";

/** The capabilities this panel applies (docs/agent.md "Client actions"); the model offers no others. */
const CAPABILITIES = ["map.fit", "map.flyTo", "event.open", "country.open"];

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
    ? { status: "error" as const, error: "unreachable" }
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

/** Runs one request to its end; a Stop (an abort) ends the turn as stopped. */
async function run({ body, signal, onEvent, update, after }: Run): Promise<void> {
  try {
    update(ended(await askTurn({ body, signal, onEvent })));
  } catch {
    update((turn) => endTurn(turn, { status: "stopped" }));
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
      if (event.name === "action" && apply(event.data)) {
        update((turn) => ({ ...turn, moved: true }));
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
    };
    void run({ body, signal: controller.signal, onEvent, update, after });
  }, []);

  const stop = useCallback(() => {
    request.current?.abort();
  }, []);

  const startOver = useCallback(() => {
    request.current?.abort();
    const id = conversation.current;
    conversation.current = undefined;
    if (id !== undefined) {
      void clearConversation(id);
    }
    setTurns([]);
    setProvider(undefined);
  }, []);

  return { turns, running, provider, send, stop, startOver };
}

export { useConversation };
