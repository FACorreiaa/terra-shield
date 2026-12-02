import { Link, useCanGoBack, useNavigate, useRouter } from "@tanstack/react-router";
import { Bell, Bookmark, RadioTower, Settings } from "lucide-react";
import type { ReactElement, RefObject } from "react";
import { use, useCallback, useEffect, useRef } from "react";

import { unreadCount, useAlertState } from "@/features/alerts/alertStore.ts";

import { RestingDetent, SheetDetentSetter } from "./sheetDetents.ts";
import { focusLost } from "./useDetailFocus.ts";
import type { Opener, SheetPage } from "./usePage.ts";

const NO_EVENT = {};

/** The button that opens a page, found again when the page closes with Done. */
function opener(page: Opener): HTMLElement | null {
  return document.querySelector<HTMLElement>(`[data-opens-sheet="${page}"]`);
}

// Set by Done until the opener has focus again; read by a button as it mounts (Sources, which
// comes back with the field once the page has gone) or in the next frame (Settings, which stayed).
let returning: Opener | undefined = undefined;

/** Done gives keyboard focus back to the button that opened the page, whenever it is there. */
function returnFocus(page: Opener): void {
  returning = page;
  requestAnimationFrame(() => {
    const button = opener(page);
    if (returning === page && button !== null) {
      returning = undefined;
      button.focus();
    }
  });
}

/** A sheet header button that comes back as its page closes: focus goes to it as it mounts. */
function useReturnedTo(page: Opener): RefObject<HTMLAnchorElement | null> {
  const button = useRef<HTMLAnchorElement>(null);
  useEffect(() => {
    if (returning === page) {
      returning = undefined;
      button.current?.focus();
    }
  }, [page]);
  return button;
}

const HEADER_BUTTON =
  "flex size-11 shrink-0 items-center justify-center rounded-sm text-muted hover:text-ink focus-visible:outline-2 focus-visible:outline-accent";

/** Saved regions, from the sheet header's bookmark (DESIGN.md §10.4), at full height. */
function SavedButton(): ReactElement {
  const button = useReturnedTo("Saved");
  return (
    <Link
      ref={button}
      data-opens-sheet="Saved"
      to="/saved"
      search={NO_EVENT}
      aria-label="Saved regions"
      title="Saved regions (3)"
      className={HEADER_BUTTON}
    >
      <Bookmark aria-hidden className="size-5" />
    </Link>
  );
}

/** Opens the alert center at full height; a dot when something is unread. */
function AlertsButton(): ReactElement {
  const button = useReturnedTo("Alerts");
  const unread = unreadCount(useAlertState().alerts);
  return (
    <Link
      ref={button}
      data-opens-sheet="Alerts"
      to="/alerts"
      search={NO_EVENT}
      aria-label={unread === 0 ? "Alerts" : `Alerts, ${unread} unread`}
      title="Alerts (4)"
      className={`${HEADER_BUTTON} relative`}
    >
      <Bell aria-hidden className="size-5" />
      {unread === 0 ? undefined : (
        <span aria-hidden className="absolute top-2.5 right-2.5 size-2 rounded-full bg-accent" />
      )}
    </Link>
  );
}

/** Opens Sources at full height; an open event closes, or the sheet would keep showing it. */
function SourcesButton(): ReactElement {
  const button = useReturnedTo("Sources");
  return (
    <Link
      ref={button}
      data-opens-sheet="Sources"
      to="/sources"
      search={NO_EVENT}
      aria-label="Sources"
      title="Sources (5)"
      className={HEADER_BUTTON}
    >
      <RadioTower aria-hidden className="size-5" />
    </Link>
  );
}

/** Settings, from the capsule on a phone (DESIGN.md §10 shells); `,` anywhere, as the Mac's ⌘,. */
function SettingsButton(): ReactElement {
  return (
    <Link
      data-opens-sheet="Settings"
      to="/settings"
      search={NO_EVENT}
      aria-label="Settings"
      title="Settings (,)"
      className="-my-1.5 flex size-11 shrink-0 items-center justify-center rounded-pill text-muted hover:text-ink focus-visible:outline-2 focus-visible:outline-accent aria-[current=page]:text-ink"
    >
      <Settings aria-hidden className="size-5" />
    </Link>
  );
}

/**
 * A sheet page takes the height it asks for (Sources at full height, as the apps' Sources sheet
 * does) and gives back the height it found when it closes, unless the person has moved the sheet since.
 */
function useSheetAt(detent: SheetPage["detent"]): void {
  const setDetent = use(SheetDetentSetter);
  const resting = use(RestingDetent);
  const found = useRef(resting);
  const latest = useRef(resting);
  useEffect(() => {
    latest.current = resting;
  }, [resting]);
  useEffect(() => {
    setDetent?.(detent);
    const was = found.current;
    const current = latest;
    return () => {
      if (current.current === detent) {
        setDetent?.(was);
      }
    };
  }, [setDetent, detent]);
}

/**
 * A sheet page’s title (Sources, Settings, Saved regions, New region) in the phone sheet’s pinned header, with Done. Done goes back
 * where the page was opened from (an event, a country), as the iPhone's Done dismisses its sheet;
 * opened from a link, it goes to the map.
 */
function SheetPageTitle({ page }: { page: SheetPage }): ReactElement {
  useSheetAt(page.detent);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    // Keyboard focus starts on the title: the button that opened it has gone with the field
    // (Sources), or stays behind in the capsule (Settings).
    if (focusLost() || document.activeElement === opener(page.opener)) {
      heading.current?.focus();
    }
  }, [page.opener]);
  const router = useRouter();
  const canGoBack = useCanGoBack();
  const navigate = useNavigate();
  const done = useCallback(() => {
    returnFocus(page.opener);
    if (canGoBack) {
      router.history.back();
      return;
    }
    void navigate({ to: "/map", search: NO_EVENT });
  }, [canGoBack, router, navigate, page.opener]);
  return (
    <div className="flex items-center justify-between">
      <h1 ref={heading} tabIndex={-1} className="min-w-0 truncate text-title text-ink outline-none">
        {page.title}
      </h1>
      <button
        type="button"
        onClick={done}
        className="inline-flex min-h-11 items-center rounded-sm px-1 text-body font-semibold text-accent hover:underline focus-visible:outline-2 focus-visible:outline-accent"
      >
        Done
      </button>
    </div>
  );
}

export { AlertsButton, SavedButton, SettingsButton, SheetPageTitle, SourcesButton };
