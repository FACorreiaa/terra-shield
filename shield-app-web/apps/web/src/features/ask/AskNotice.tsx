import type { ReactElement } from "react";

import type { AgentStatus } from "./agentStatus.ts";

const NOTICE: Readonly<Record<Exclude<AgentStatus["kind"], "on">, string>> = {
  resting: "Ask is resting until midnight UTC.",
  unreachable: "Ask can’t be reached right now.",
  off: "Ask is off right now.",
};

interface AskNoticeProps {
  status: AgentStatus["kind"] | undefined;
  onRetry: () => void;
}

/**
 * Why Ask can't take a question now (DESIGN.md §10.9 "States"), over the conversation, which stays.
 * While it rests, or is off, the field is off; out of reach, Retry asks the server again.
 */
function AskNotice({ status, onRetry }: AskNoticeProps): ReactElement | undefined {
  if (status === undefined || status === "on") {
    return undefined;
  }
  return (
    <output className="mx-4 mt-3 flex flex-wrap items-center gap-x-2 rounded-md bg-raised px-3 py-2 text-body text-warning">
      {NOTICE[status]}
      {status === "unreachable" ? (
        <button
          type="button"
          onClick={onRetry}
          className="-my-2 min-h-11 rounded-sm font-semibold text-accent hover:underline focus-visible:outline-2 focus-visible:outline-accent"
        >
          Retry
        </button>
      ) : undefined}
    </output>
  );
}

export { AskNotice };
