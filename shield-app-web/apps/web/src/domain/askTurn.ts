import { z } from "zod";

/**
 * One Ask turn as the panel shows it (docs/agent.md "Stream events"), built from the stream's events
 * by `applyEvent`. Pure, so the order rules are tested without a server.
 */

type TurnStatus = "running" | "done" | "error" | "stopped";

interface AskTurn {
  /** Local key: the question's place in the conversation. */
  id: number;
  question: string;
  /** The answer so far; `reset` empties it, and later text starts it again. */
  answer: string;
  status: TurnStatus;
  /** The lookup running now, by tool name; undefined between lookups. */
  tool: string | undefined;
  /** The provider that took over after a failure (`notice`), by id. */
  failover: string | undefined;
  /** The events the answer is about, from `done`. */
  citations: readonly string[];
  /** Why the turn ended without an answer, as a code (`unavailable`, `turn_limit`, …). */
  error: string | undefined;
  /** Seconds until a spent turn limit comes back, when the server said. */
  retryAfter: number | undefined;
  /** A client action moved the map, so an answer with no text still did something. */
  moved: boolean;
}

const actionSchema = z.looseObject({ type: z.string() });

const eventSchemas = {
  conversation: z.object({ id: z.string(), provider: z.string(), model: z.string() }),
  text: z.object({ delta: z.string() }),
  tool: z.object({ name: z.string(), status: z.enum(["started", "done", "error"]) }),
  action: actionSchema,
  notice: z.object({ kind: z.string(), provider: z.string() }),
  reset: z.object({}),
  done: z.object({ citations: z.array(z.string()), provider: z.string() }),
  error: z.object({ code: z.string(), message: z.string() }),
} as const;

type EventName = keyof typeof eventSchemas;
type StreamEvent = {
  [Name in EventName]: { name: Name; data: z.infer<(typeof eventSchemas)[Name]> };
}[EventName];
type AskAction = z.infer<typeof actionSchema>;

function isEventName(name: string): name is EventName {
  return Object.hasOwn(eventSchemas, name);
}

function parseJson(data: string): unknown {
  try {
    return JSON.parse(data);
  } catch {
    return undefined;
  }
}

/** One event off the wire, or undefined for a name or shape this client doesn't know. */
function parseEvent(name: string, data: string): StreamEvent | undefined {
  if (!isEventName(name)) {
    return undefined;
  }
  const parsed = eventSchemas[name].safeParse(parseJson(data));
  // The schema checked the data against the event's own name, so the pair is one member of the union.
  // eslint-disable-next-line typescript/no-unsafe-type-assertion
  return parsed.success ? ({ name, data: parsed.data } as StreamEvent) : undefined;
}

function startTurn(id: number, question: string): AskTurn {
  return {
    id,
    question,
    answer: "",
    status: "running",
    tool: undefined,
    failover: undefined,
    citations: [],
    error: undefined,
    retryAfter: undefined,
    moved: false,
  };
}

type Handlers = {
  [Name in EventName]: (turn: AskTurn, data: Extract<StreamEvent, { name: Name }>["data"]) => AskTurn;
};

const HANDLERS: Handlers = {
  // The conversation's id and the actions are the panel's to keep and apply; the turn's words don't change.
  conversation: (turn) => turn,
  action: (turn) => turn,
  text: (turn, { delta }) => ({ ...turn, answer: turn.answer + delta, tool: undefined }),
  tool: (turn, { name, status }) => ({ ...turn, tool: status === "started" ? name : undefined }),
  notice: (turn, { provider }) => ({ ...turn, failover: provider }),
  // Withdraws the text sent so far this turn, whether a failover or a second ask caused it.
  reset: (turn) => ({ ...turn, answer: "" }),
  done: (turn, { citations }) => ({ ...turn, status: "done", tool: undefined, citations }),
  error: (turn, { code }) => ({ ...turn, status: "error", tool: undefined, error: code }),
};

/** The turn after one event. A turn that has ended takes nothing more. */
function applyEvent(turn: AskTurn, event: StreamEvent): AskTurn {
  if (turn.status !== "running") {
    return turn;
  }
  // Each handler takes its own event's data, and `event` pairs a name with that data.
  // eslint-disable-next-line typescript/no-unsafe-type-assertion
  const handle = HANDLERS[event.name] as (turn: AskTurn, data: StreamEvent["data"]) => AskTurn;
  return handle(turn, event.data);
}

/** A turn the person stopped, or whose request failed before or during the stream. */
type Ending = { status: "stopped" } | { status: "error"; error: string; retryAfter?: number | undefined };

function endTurn(turn: AskTurn, how: Ending): AskTurn {
  if (turn.status !== "running") {
    return turn;
  }
  return { ...turn, ...how, tool: undefined };
}

export type { AskAction, AskTurn, StreamEvent, TurnStatus };
export { applyEvent, endTurn, parseEvent, startTurn };
