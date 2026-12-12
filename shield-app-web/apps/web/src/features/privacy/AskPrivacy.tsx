import type { ReactElement } from "react";

import { useAgentStatus } from "@/features/ask/agentStatus.ts";

/** Who runs each provider's model, by the provider's id (docs/agent.md "Providers"). */
const COMPANIES: Readonly<Record<string, string>> = { anthropic: "Anthropic", gemini: "Google", openai: "OpenAI" };

/** "Claude, from Anthropic", or the label alone for a provider added later. */
function named({ id, label }: { id: string; label: string }): string {
  const company = COMPANIES[id];
  return company === undefined ? label : `${label}, from ${company}`;
}

/**
 * Ask's part of the privacy page: every provider that is on, read from the server, so the page names
 * them in the same change that turns one on (ADR 40).
 */
function AskPrivacy(): ReactElement {
  const { status } = useAgentStatus();
  // Named while a model is on, resting or out of reach; once it is off, it says Ask is off.
  const info = status?.kind === "off" ? undefined : status?.info;
  if (info === undefined) {
    return <p>Ask, the question box, is off. When it is on, this page names the AI models that answer.</p>;
  }
  return (
    <>
      <p>
        When you ask Ask a question, the question and the map’s state (the view, the filters, the layers, what is open,
        and your saved regions’ names and boxes) go to our server, and on to the AI model that answers. Nothing that
        identifies you is sent with them.
      </p>
      <p>{`The models that answer: ${info.providers.map((each) => named(each)).join("; ")}. If one fails, the next answers.`}</p>
      <p>
        {`Our server keeps a conversation for ${info.limits.retentionHours} hours after its last question so you can carry on, and forgets it at once when you start a new one.`}
      </p>
    </>
  );
}

export { AskPrivacy };
