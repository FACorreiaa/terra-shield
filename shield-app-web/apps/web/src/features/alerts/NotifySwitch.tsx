import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import type { RegionPrefs } from "@/domain/regions.ts";
import { Switch } from "@/features/filters/Switch.tsx";

import type { NotifyPermission } from "./notifications.ts";
import { askToNotify, notifyPermission } from "./notifications.ts";

/** What stands between this switch and a notification, in words; nothing when it would show. */
function blocker(permission: NotifyPermission): string | undefined {
  if (permission === "unsupported") {
    return "This browser can’t show notifications.";
  }
  return permission === "denied"
    ? "This browser blocks notifications from Aegis Terra. Allow them in its site settings to get them."
    : undefined;
}

/**
 * The browser's own notifications for this region. Permission is asked only when a person switches
 * them on (DESIGN.md §10.5), never on arrival; a refusal leaves the switch off and says why.
 */
function NotifySwitch({ prefs, onPrefs }: { prefs: RegionPrefs; onPrefs: (next: RegionPrefs) => void }): ReactElement {
  const [permission, setPermission] = useState(notifyPermission);
  // The switch shows what would happen: on only when the region asks and the browser allows.
  const on = prefs.notify && permission === "granted";
  const toggle = useCallback(() => {
    if (on) {
      onPrefs({ ...prefs, notify: false });
      return;
    }
    const ask = async (): Promise<void> => {
      const answer = await askToNotify();
      setPermission(answer);
      if (answer === "granted") {
        onPrefs({ ...prefs, notify: true });
      }
    };
    void ask();
  }, [on, prefs, onPrefs]);
  const why = blocker(permission);
  return (
    <div className="flex flex-col pb-2">
      <Switch
        label="Browser notifications"
        icon="bell"
        checked={on}
        disabled={permission === "unsupported"}
        onToggle={toggle}
      />
      {why === undefined ? undefined : <p className="text-meta text-muted">{why}</p>}
    </div>
  );
}

export { NotifySwitch };
