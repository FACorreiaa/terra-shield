import type { QueryClient } from "@tanstack/react-query";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";
import { z } from "zod";

import { api } from "@/lib/api/client.ts";

import type { AgentInfo } from "./askApi.ts";

/**
 * Whether Ask can answer (`GET /v1/agent`, DESIGN.md §10.9 "Entry", "States"):
 * - `on`: the providers, limits and disclaimer.
 * - `resting`: today's budget is spent (503 `agent_resting`). The panel opens and says so.
 * - `off`: no model is on (503 `agent_off`, or a server without Ask). The app shows none of Ask.
 * - `unreachable`: the request failed. The panel says so, with Retry.
 * `info` is the last answer while it was on, so a conversation keeps its limits and disclaimer when
 * Ask rests or can't be reached for a while.
 */
interface AgentStatus {
  kind: "on" | "resting" | "off" | "unreachable";
  info: AgentInfo | undefined;
}

const KEY = ["agent"] as const;
/** Asked again this often: a budget spent today comes back at midnight UTC, a key set later turns Ask on. */
const INFO_MS = 600_000;
const NOT_FOUND = 404;
/** Asked again this often while Ask is not on: a phone waking with no signal finds it again soon. */
const NOT_ON_MS = 60_000;

const refusalSchema = z.object({ code: z.string() });

function codeOf(error: unknown): string | undefined {
  return refusalSchema.safeParse(error).data?.code;
}

async function request(client: QueryClient, signal: AbortSignal): Promise<AgentStatus> {
  const last = client.getQueryData<AgentStatus>(KEY)?.info;
  try {
    const { data, error, response } = await api.GET("/v1/agent", { signal });
    if (data !== undefined) {
      return { kind: "on", info: data };
    }
    const code = codeOf(error);
    if (code === "agent_resting") {
      return { kind: "resting", info: last };
    }
    // Off only when the server says so, or has no Ask at all; a refusal of any other kind (a rate
    // limit, a proxy's error) is out of reach for now, with Retry.
    const off = code === "agent_off" || response.status === NOT_FOUND;
    return { kind: off ? "off" : "unreachable", info: last };
  } catch {
    // Offline, or the server didn't answer.
    return { kind: "unreachable", info: last };
  }
}

/** Ask's status, undefined until the first answer; `retry` asks again at once. */
function useAgentStatus(): { status: AgentStatus | undefined; retry: () => void } {
  const client = useQueryClient();
  const { data, refetch } = useQuery({
    queryKey: KEY,
    queryFn: ({ signal }) => request(client, signal),
    staleTime: INFO_MS,
    refetchInterval: (query) => (query.state.data?.kind === "on" ? INFO_MS : NOT_ON_MS),
    retry: false,
  });
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  return { status: data, retry };
}

export type { AgentStatus };
export { useAgentStatus };
