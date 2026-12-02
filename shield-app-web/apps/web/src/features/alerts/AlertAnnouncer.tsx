import type { ReactElement } from "react";

import { alertState, useAlertState } from "./alertStore.ts";

/** The newest alert when the app opened: it and anything older are not news. */
const OPENED_WITH = alertState().alerts.at(0)?.id;

/**
 * Says a new alert out loud to screen readers, politely, on any page: the bell's dot and count are
 * silent. Alerts already there when the page opened are not news.
 */
function AlertAnnouncer(): ReactElement {
  const { alerts } = useAlertState();
  const newest = alerts.at(0);
  const news = newest !== undefined && newest.id !== OPENED_WITH && !newest.read;
  return (
    <output aria-live="polite" className="sr-only">
      {news ? `New alert: ${newest.title}, ${newest.regionName}` : ""}
    </output>
  );
}

export { AlertAnnouncer };
