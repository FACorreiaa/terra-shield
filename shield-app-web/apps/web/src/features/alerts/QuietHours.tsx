import type { ChangeEvent, ReactElement } from "react";
import { useCallback, useId } from "react";

import type { RegionPrefs } from "@/domain/regions.ts";
import { Switch } from "@/features/filters/Switch.tsx";

/** Quiet from 22:00 to 07:00 when first switched on: the usual night. */
const NIGHT = { from: "22:00", to: "07:00" } as const;

const FIELD =
  "h-11 rounded-sm bg-ink/8 px-3 tabular-nums text-[1rem] text-ink outline-none focus-visible:outline-2 focus-visible:outline-accent [color-scheme:dark]";

interface QuietHoursProps {
  prefs: RegionPrefs;
  onPrefs: (next: RegionPrefs) => void;
}

/** Hours when the browser stays silent for this region (this device's clock); alerts still land in the center. */
function QuietHours({ prefs, onPrefs }: QuietHoursProps): ReactElement {
  const fromId = useId();
  const toId = useId();
  const quiet = prefs.quietHours;
  const toggle = useCallback(() => {
    if (quiet === undefined) {
      onPrefs({ ...prefs, quietHours: NIGHT });
      return;
    }
    const { quietHours: _off, ...rest } = prefs;
    onPrefs({ ...rest, extremeBypass: false });
  }, [prefs, quiet, onPrefs]);
  const change = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      if (quiet !== undefined && event.target.value !== "") {
        const side = event.target.dataset["side"] === "to" ? "to" : "from";
        onPrefs({ ...prefs, quietHours: { ...quiet, [side]: event.target.value } });
      }
    },
    [prefs, quiet, onPrefs],
  );
  return (
    <div className="flex flex-col gap-2 pb-2">
      <Switch label="Quiet hours" icon="moon" checked={quiet !== undefined} onToggle={toggle} />
      {quiet === undefined ? undefined : (
        <fieldset className="flex flex-wrap items-center gap-3 pb-1">
          <legend className="sr-only">Quiet hours</legend>
          <label htmlFor={fromId} className="text-meta text-muted">
            From
          </label>
          <input id={fromId} type="time" data-side="from" value={quiet.from} onChange={change} className={FIELD} />
          <label htmlFor={toId} className="text-meta text-muted">
            To
          </label>
          <input id={toId} type="time" data-side="to" value={quiet.to} onChange={change} className={FIELD} />
        </fieldset>
      )}
    </div>
  );
}

export { QuietHours };
