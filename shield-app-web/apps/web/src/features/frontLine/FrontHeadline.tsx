import { ChevronRight } from "lucide-react";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { headline } from "@/domain/frontLine.ts";

import { useFrontLine } from "./frontLineContext.ts";

interface FrontHeadlineProps {
  /** Opens the chosen day's detail (its date): the inspector on desktop, the sheet on a phone. */
  onOpen: (date: string) => void;
}

/**
 * The chosen day's headline (spec §6.1): places that changed hands, never area. A row of the
 * phone sheet's strip, and a card under the desktop's Summary. Nothing while the layer is off or
 * the week has no day.
 */
function FrontHeadline({ onOpen }: FrontHeadlineProps): ReactElement | undefined {
  const { shown, week, day } = useFrontLine();
  const chosen = day === undefined ? undefined : week?.days[day];
  const date = chosen?.date;
  const open = useCallback(() => {
    if (date !== undefined) {
      onOpen(date);
    }
  }, [date, onOpen]);
  if (!shown || chosen === undefined) {
    return undefined;
  }
  const { title, detail } = headline(chosen);
  return (
    <button
      type="button"
      // FRONT_HEADLINE: closing the detail hands focus back here.
      data-front-headline=""
      onClick={open}
      className="flex min-h-11 w-full items-center gap-3 rounded-sm text-left hover:bg-ink/5 focus-visible:outline-2 focus-visible:outline-accent"
    >
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="text-body text-ink">{title}</span>
        {detail === undefined ? undefined : <span className="text-meta text-muted">{detail}</span>}
      </span>
      <ChevronRight className="size-4 shrink-0 text-muted" aria-hidden />
    </button>
  );
}

export { FrontHeadline };
