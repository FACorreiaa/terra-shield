import type { Alert } from "@/domain/alerts.ts";
import { shouldNotify } from "@/domain/alerts.ts";
import type { Region } from "@/domain/regions.ts";
import { kindLabel, severityLabel } from "@/domain/taxonomy.ts";
import { readRawStored, writeRawStored } from "@/lib/storage.ts";

type NotifyPermission = NotificationPermission | "unsupported";

/**
 * Set once a page's `new Notification` has thrown: some browsers (Chrome on Android) have the API
 * and grant it, yet show notifications only through a service worker. Kept for the browser, since
 * it is a fact about it, not a choice.
 */
const REFUSED_KEY = "shield.notificationsRefused";

function notificationsSupported(): boolean {
  return typeof globalThis.Notification === "function" && readRawStored(REFUSED_KEY) === undefined;
}

/** Where the browser stands: "default" means never asked. */
function notifyPermission(): NotifyPermission {
  return notificationsSupported() ? Notification.permission : "unsupported";
}

/** Asks only when a person switches notifications on for a region (DESIGN.md §10.5). */
function askToNotify(): Promise<NotifyPermission> {
  const now = notifyPermission();
  return now === "default" ? Notification.requestPermission() : Promise.resolve(now);
}

/** The notification's one line under the title: severity, kind, region. */
function alertBody(alert: Pick<Alert, "severity" | "kind" | "regionName">): string {
  return `${severityLabel(alert.severity)} · ${kindLabel(alert.kind)} · ${alert.regionName}`;
}

/** The notification, shown; undefined when the browser refuses the page one (it then reads as unsupported). */
function shown(alert: Alert): Notification | undefined {
  try {
    return new Notification(alert.title, { body: alertBody(alert), tag: alert.id });
  } catch {
    writeRawStored(REFUSED_KEY, "1");
    return undefined;
  }
}

/** Shows the browser's notification when the region asks for one now; a click opens the event. */
function announce(alert: Alert, region: Region, open: (eventId: string) => void): void {
  if (notifyPermission() !== "granted" || !shouldNotify(region.prefs, alert, new Date())) {
    return;
  }
  const note = shown(alert);
  if (note === undefined) {
    return;
  }
  note.addEventListener("click", () => {
    globalThis.focus();
    open(alert.eventId);
    note.close();
  });
}

export type { NotifyPermission };
export { alertBody, announce, askToNotify, notificationsSupported, notifyPermission };
