import { Clock, Gauge } from "lucide-react";
import type { ReactElement } from "react";

import type { Alert } from "@/domain/alerts.ts";
import { KindChip } from "@/features/events/KindChip.tsx";
import { SeverityBadge } from "@/features/events/SeverityBadge.tsx";

/** Never invented: a source without CAP axes says so (DESIGN.md §10.5). */
const NOT_GIVEN = "Not given by source";

function Axis({
  icon: AxisIcon,
  name,
  value,
}: {
  icon: typeof Clock;
  name: string;
  value: string | undefined;
}): ReactElement {
  return (
    <div className="flex items-center gap-1.5">
      <AxisIcon aria-hidden className="size-3.5 shrink-0 text-muted" />
      <dt className="text-muted">{name}</dt>
      <dd className={value === undefined ? "text-muted" : "text-ink"}>{value ?? NOT_GIVEN}</dd>
    </div>
  );
}

/**
 * The alert's three CAP axes as separate, labelled fields (DESIGN.md §10.5), never folded into one
 * colour: the severity badge (colour, shape, word), then urgency and certainty, and the kind.
 */
function AlertFacts({ alert }: { alert: Alert }): ReactElement {
  return (
    <>
      <div className="flex flex-wrap items-center gap-2">
        <SeverityBadge severity={alert.severity} sourceSeverity={alert.sourceSeverity} />
        <KindChip kind={alert.kind} />
      </div>
      <dl className="flex flex-wrap gap-x-4 gap-y-1 text-meta">
        <Axis icon={Clock} name="Urgency" value={alert.urgency} />
        <Axis icon={Gauge} name="Certainty" value={alert.certainty} />
      </dl>
    </>
  );
}

export { AlertFacts };
