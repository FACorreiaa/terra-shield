import { createContext, use } from "react";

import type { AskAction, AskEffect, AskTurn } from "@/domain/askTurn.ts";

import type { AgentStatus } from "./agentStatus.ts";
import type { AgentInfo } from "./askApi.ts";

/** What one message carries from the panel: the app's state, and how to apply the answer's actions. */
interface SendOptions {
  context: Record<string, unknown>;
  /** Applies a client action; true when it did something the person can see. */
  apply: (action: AskAction) => AskEffect | undefined;
}

/** Ask (ADR 40): whether it is on, the conversation so far, and the ways to change it. In memory only. */
interface Ask {
  /** Whether Ask can answer; undefined until the server has said. */
  status: AgentStatus["kind"] | undefined;
  /** The providers, limits and disclaimer, as last seen while Ask was on. */
  info: AgentInfo | undefined;
  /** Ask is offered: on, resting, or not reachable just now; never while it is off. */
  shown: boolean;
  /** Asks the server again at once ("Ask can’t be reached right now." · Retry). */
  retry: () => void;
  turns: readonly AskTurn[];
  /** A turn is streaming. */
  running: boolean;
  /** The provider of the conversation's first turn, by label, once it is known. */
  provider: string | undefined;
  send: (question: string, options: SendOptions) => void;
  /** Ends the running turn; the server keeps the conversation as it was before it. */
  stop: () => void;
  /** Stops any turn, forgets the conversation here and on the server, and starts afresh. */
  startOver: () => void;
}

const AskContext = createContext<Ask | undefined>(undefined);

function useAsk(): Ask {
  const value = use(AskContext);
  if (value === undefined) {
    throw new Error("useAsk needs an AskProvider above it");
  }
  return value;
}

export type { Ask, SendOptions };
export { AskContext, useAsk };
