import type { ReactElement, ReactNode } from "react";
import { useMemo } from "react";

import { useAgentInfo } from "./askApi.ts";
import type { Ask } from "./askState.ts";
import { AskContext } from "./askState.ts";
import { useConversation } from "./useConversation.ts";

/**
 * Ask's conversation, above the routes so it survives moving between sections. Kept in memory only:
 * a reload starts afresh, and the server forgets a conversation 24 hours after its last turn.
 */
function AskProvider({ children }: { children: ReactNode }): ReactElement {
  const { data: info } = useAgentInfo();
  const conversation = useConversation();
  const { turns, running, provider, send, stop, startOver } = conversation;
  const label = info?.providers.find((each) => each.id === provider)?.label;
  const value = useMemo<Ask>(
    () => ({ info, turns, running, provider: label, send, stop, startOver }),
    [info, turns, running, label, send, stop, startOver],
  );
  return <AskContext value={value}>{children}</AskContext>;
}

export { AskProvider };
