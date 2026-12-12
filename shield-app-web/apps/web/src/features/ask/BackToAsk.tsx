import { ChevronLeft } from "lucide-react";
import type { ReactElement } from "react";

/** "‹ Ask" over what an answer opened (an event, a country), back to the conversation as it was. */
function BackToAsk({ onBack }: { onBack: () => void }): ReactElement {
  return (
    <button
      type="button"
      onClick={onBack}
      aria-label="Back to Ask"
      className="flex min-h-11 items-center gap-1 self-start rounded-sm px-2 text-body font-semibold text-accent hover:underline focus-visible:outline-2 focus-visible:outline-accent"
    >
      <ChevronLeft aria-hidden className="size-4" />
      Ask
    </button>
  );
}

export { BackToAsk };
