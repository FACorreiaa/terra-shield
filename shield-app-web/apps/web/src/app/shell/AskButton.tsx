import { Link } from "@tanstack/react-router";
import { MessageCircleQuestion } from "lucide-react";
import type { ReactElement } from "react";

import { useAsk } from "@/features/ask/askState.ts";

const NO_EVENT = {};

/** Opens Ask from the phone sheet's header, only while the server has a model on (ADR 40). */
function AskButton(): ReactElement | undefined {
  const { info } = useAsk();
  if (info === undefined) {
    return undefined;
  }
  return (
    <Link
      to="/ask"
      search={NO_EVENT}
      aria-label="Ask"
      title="Ask (6)"
      className="flex size-11 shrink-0 items-center justify-center rounded-sm text-muted hover:text-ink focus-visible:outline-2 focus-visible:outline-accent"
    >
      <MessageCircleQuestion aria-hidden className="size-5" />
    </Link>
  );
}

export { AskButton };
