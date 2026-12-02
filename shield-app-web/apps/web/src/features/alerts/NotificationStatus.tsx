import type { ReactElement } from "react";

import { CHECKED_WHILE_OPEN } from "./alertWords.ts";
import type { NotifyPermission } from "./notifications.ts";
import { notifyPermission } from "./notifications.ts";

const WORDS: Readonly<Record<NotifyPermission, string>> = {
  granted: "Allowed in this browser. Each saved region chooses whether to notify, on its own page.",
  default: "Not asked yet. Switch them on for a saved region, on its page, and this browser will ask.",
  denied: "Blocked in this browser’s site settings for Aegis Terra.",
  unsupported: "This browser can’t show notifications.",
};

/** Settings' notifications row: where the browser stands, and that alerts need an open tab. */
function NotificationStatus(): ReactElement {
  // Read as the page opens: a change in the browser's site settings shows on the next visit.
  const permission = notifyPermission();
  return (
    <div className="flex flex-col gap-2 text-meta">
      <p className="text-ink">{WORDS[permission]}</p>
      <p className="text-muted">{CHECKED_WHILE_OPEN}</p>
    </div>
  );
}

export { NotificationStatus };
