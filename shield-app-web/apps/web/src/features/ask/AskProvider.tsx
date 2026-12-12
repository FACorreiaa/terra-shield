import type { ReactElement, ReactNode } from "react";
import { useMemo } from "react";

import { useAgentStatus } from "./agentStatus.ts";
import type { Ask } from "./askState.ts";
import { AskContext } from "./askState.ts";
import { useAskUpkeep } from "./useAskUpkeep.ts";
import { useConversation } from "./useConversation.ts";

/**
 * Ask's conversation, above the routes so it survives moving between sections. Kept in memory only:
 * a reload starts afresh, and the server forgets a conversation 24 hours after its last turn.
 */
function AskProvider({ children }: { children: ReactNode }): ReactElement {
  const { status, retry } = useAgentStatus();
  const conversation = useConversation();
  const { turns, running, provider, send, stop, startOver } = conversation;
  useAskUpkeep({ turns, stop, refresh: retry });
  const info = status?.info;
  const kind = status?.kind;
  const label = info?.providers.find((each) => each.id === provider)?.label;
  const value = useMemo<Ask>(
    () => ({
      status: kind,
      info,
      shown: kind !== undefined && kind !== "off",
      retry,
      turns,
      running,
      provider: label,
      send,
      stop,
      startOver,
    }),
    [kind, info, retry, turns, running, label, send, stop, startOver],
  );
  return <AskContext value={value}>{children}</AskContext>;
}

export { AskProvider };
