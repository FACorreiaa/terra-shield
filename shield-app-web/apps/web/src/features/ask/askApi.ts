import type { components } from "@shield/api-client";
import type { UseQueryResult } from "@tanstack/react-query";
import { useQuery } from "@tanstack/react-query";

import type { StreamEvent } from "@/domain/askTurn.ts";
import { parseEvent } from "@/domain/askTurn.ts";
import { sseReader } from "@/domain/sse.ts";
import { api } from "@/lib/api/client.ts";

type AgentInfo = components["schemas"]["AgentInfo"];
type AgentMessage = components["schemas"]["AgentMessage"];

/** Asked again this often: a budget spent today comes back at 00:00 UTC, a key set later turns Ask on. */
const INFO_MS = 600_000;

/**
 * `GET /v1/agent`: the providers that are on, the limits and the disclaimer. Undefined while Ask is
 * off (503 `agent_off`), resting, or unreachable: the app then shows no Ask at all.
 */
function useAgentInfo(): UseQueryResult<AgentInfo | undefined> {
  return useQuery({
    queryKey: ["agent"],
    queryFn: async ({ signal }) => {
      const { data } = await api.GET("/v1/agent", { signal });
      return data;
    },
    staleTime: INFO_MS,
    refetchInterval: INFO_MS,
    retry: false,
  });
}

/** How a turn's request ended: the stream ran to its end, or the server or network refused it. */
type TurnEnd = { ok: true } | { ok: false; code: string; retryAfter: number | undefined };

async function refusal(response: Response): Promise<TurnEnd> {
  const body: unknown = await response.json().catch(() => undefined);
  const code = typeof body === "object" && body !== null && "code" in body ? String(body.code) : "";
  const retry = Number(response.headers.get("Retry-After") ?? Number.NaN);
  return { ok: false, code, retryAfter: Number.isFinite(retry) ? retry : undefined };
}

async function readStream(body: ReadableStream<Uint8Array>, onEvent: (event: StreamEvent) => void): Promise<void> {
  const decoder = new TextDecoder();
  const feed = sseReader((name, data) => {
    const event = parseEvent(name, data);
    if (event !== undefined) {
      onEvent(event);
    }
  });
  const reader = body.getReader();
  for (;;) {
    // One chunk at a time is the point: each is shown as it comes.
    // eslint-disable-next-line no-await-in-loop
    const { done, value } = await reader.read();
    if (done) {
      feed(decoder.decode());
      return;
    }
    feed(decoder.decode(value, { stream: true }));
  }
}

interface TurnRequest {
  body: AgentMessage;
  signal: AbortSignal;
  onEvent: (event: StreamEvent) => void;
}

/**
 * One turn: `POST /v1/agent/messages`, read as Server-Sent Events. Stop is the signal aborting it,
 * which rejects with an `AbortError` for the caller to tell apart.
 */
async function post(body: AgentMessage, signal: AbortSignal): Promise<Response | TurnEnd> {
  try {
    return await fetch("/v1/agent/messages", {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
      body: JSON.stringify(body),
      signal,
    });
  } catch (error) {
    // `fetch` rejects with a TypeError when the host can't be reached; a Stop passes through.
    if (error instanceof TypeError) {
      return { ok: false, code: navigator.onLine ? "unreachable" : "offline", retryAfter: undefined };
    }
    throw error;
  }
}

async function askTurn({ body, signal, onEvent }: TurnRequest): Promise<TurnEnd> {
  const response = await post(body, signal);
  if (!(response instanceof Response)) {
    return response;
  }
  if (!response.ok || response.body === null) {
    return refusal(response);
  }
  await readStream(response.body, onEvent);
  return { ok: true };
}

/** Forgets a conversation on the server now (a new conversation); a failure leaves it to expire. */
async function clearConversation(id: string): Promise<void> {
  try {
    await api.DELETE("/v1/agent/conversations/{id}", { params: { path: { id } } });
  } catch {
    // It expires 24 hours after its last turn anyway.
  }
}

export type { AgentInfo, AgentMessage, TurnEnd };
export { askTurn, clearConversation, useAgentInfo };
