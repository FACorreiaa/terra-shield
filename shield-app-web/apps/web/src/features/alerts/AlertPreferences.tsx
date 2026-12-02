import type { ReactElement } from "react";
import { useCallback, useId, useMemo } from "react";

import type { EventQuery } from "@/domain/filters.ts";
import { DEFAULT_QUERY } from "@/domain/filters.ts";
import type { Region, RegionPrefs } from "@/domain/regions.ts";
import { KindSection, SeveritySection } from "@/features/filters/FilterSections.tsx";
import { Switch } from "@/features/filters/Switch.tsx";
import { updateRegion } from "@/features/regions/regionStore.ts";

import { CHECKED_WHILE_OPEN } from "./alertWords.ts";
import { NotifySwitch } from "./NotifySwitch.tsx";
import { QuietHours } from "./QuietHours.tsx";

/** The preferences' severity and kinds as the filter sections' query, so the same controls serve both. */
function prefsQuery(prefs: RegionPrefs): EventQuery {
  return { ...DEFAULT_QUERY, minimumSeverity: prefs.minimumSeverity, kinds: new Set(prefs.kinds) };
}

/**
 * When this region alerts (DESIGN.md §10.5), saved as it changes: minimum severity and kinds
 * (conservative by default, nothing below severe), the browser's notifications, and quiet hours,
 * which extreme alerts may come through (opt-in).
 */
function AlertPreferences({ region }: { region: Region }): ReactElement {
  const titleId = useId();
  const { prefs } = region;
  const query = useMemo(() => prefsQuery(prefs), [prefs]);
  const setPrefs = useCallback(
    (next: RegionPrefs) => {
      updateRegion({ ...region, prefs: next });
    },
    [region],
  );
  const onQuery = useCallback(
    (next: EventQuery) => {
      setPrefs({ ...prefs, minimumSeverity: next.minimumSeverity, kinds: [...next.kinds] });
    },
    [prefs, setPrefs],
  );
  const toggleBypass = useCallback(() => {
    setPrefs({ ...prefs, extremeBypass: !prefs.extremeBypass });
  }, [prefs, setPrefs]);
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-5 border-t border-hairline pt-4">
      <div className="flex flex-col gap-1">
        <h3 id={titleId} className="text-headline text-ink">
          Alerts
        </h3>
        <p className="text-meta text-muted">{`Which changes here become alerts. ${CHECKED_WHILE_OPEN}`}</p>
      </div>
      <SeveritySection query={query} onChange={onQuery} />
      <KindSection query={query} onChange={onQuery} detections={false} />
      <div className="flex flex-col divide-y divide-hairline rounded-md bg-ink/3 px-3">
        <NotifySwitch prefs={prefs} onPrefs={setPrefs} />
        <QuietHours prefs={prefs} onPrefs={setPrefs} />
        {prefs.quietHours === undefined ? undefined : (
          <Switch
            label="Extreme alerts come through quiet hours"
            icon="octagon-alert"
            checked={prefs.extremeBypass}
            onToggle={toggleBypass}
          />
        )}
      </div>
    </section>
  );
}

export { AlertPreferences };
