import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback } from "react";

const EXAMPLES = [
  "What is happening in this view?",
  "What changed in the last 24 hours?",
  "Are there severe storms right now?",
] as const;

function Example({ question, onAsk }: { question: string; onAsk: (question: string) => void }): ReactElement {
  const ask = useCallback(() => {
    onAsk(question);
  }, [onAsk, question]);
  return (
    <li>
      <button
        type="button"
        onClick={ask}
        className="min-h-11 w-full rounded-md border border-hairline px-3 py-2 text-left text-body text-ink hover:bg-ink/5 focus-visible:outline-2 focus-visible:outline-accent"
      >
        {question}
      </button>
    </li>
  );
}

interface AskIntroProps {
  onAsk: (question: string) => void;
  /** Who answers by default, by label: "Claude (Anthropic)". */
  provider: string | undefined;
  disclaimer: string;
}

/** Before the first question: what Ask is, a few questions to start with, and where the question goes. */
function AskIntro({ onAsk, provider, disclaimer }: AskIntroProps): ReactElement {
  return (
    <div className="flex flex-col gap-4 px-4 py-4">
      <p className="text-body text-ink">
        Ask about the hazards on the map. Answers come from Shield’s sources and list the events they are about.
      </p>
      <ul aria-label="Questions to start with" className="flex flex-col gap-2">
        {EXAMPLES.map((question) => (
          <Example key={question} question={question} onAsk={onAsk} />
        ))}
      </ul>
      <p className="text-meta text-muted">
        {`Your question and the map’s state (the view, filters, layers and what is open) go to Shield’s server and on to ${provider ?? "an AI model"}. Nothing that identifies you is sent. `}
        <Link to="/privacy" className="text-accent underline">
          Privacy
        </Link>
      </p>
      <p className="text-meta text-muted">{disclaimer}</p>
    </div>
  );
}

export { AskIntro };
