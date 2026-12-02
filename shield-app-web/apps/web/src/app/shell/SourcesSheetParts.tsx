import { Link, useCanGoBack, useNavigate, useRouter } from "@tanstack/react-router";
import { RadioTower, Settings } from "lucide-react";
import type { ReactElement } from "react";
import { use, useCallback, useEffect, useRef } from "react";

import { RestingDetent, SheetDetentSetter } from "./sheetDetents.ts";
import { focusLost } from "./useDetailFocus.ts";

const NO_EVENT = {};

type SheetTitle = "Sources" | "Settings";

/** The button that opens a page, found again when the page closes with Done. */
function opener(page: SheetTitle): HTMLElement | null {
  return document.querySelector<HTMLElement>(`[data-opens-sheet="${page}"]`);
}

// Set by Done until the opener has focus again; read by a button as it mounts (Sources, which
// comes back with the field once the page has gone) or in the next frame (Settings, which stayed).
let returning: SheetTitle | undefined = undefined;

/** Done gives keyboard focus back to the button that opened the page, whenever it is there. */
function returnFocus(page: SheetTitle): void {
  returning = page;
  requestAnimationFrame(() => {
    const button = opener(page);
    if (returning === page && button !== null) {
      returning = undefined;
      button.focus();
    }
  });
}

/** Opens Sources at full height; an open event closes, or the sheet would keep showing it. */
function SourcesButton(): ReactElement {
  const button = useRef<HTMLAnchorElement>(null);
  useEffect(() => {
    if (returning === "Sources") {
      returning = undefined;
      button.current?.focus();
    }
  }, []);
  return (
    <Link
      ref={button}
      data-opens-sheet="Sources"
      to="/sources"
      search={NO_EVENT}
      aria-label="Sources"
      title="Sources (5)"
      className="flex size-11 shrink-0 items-center justify-center rounded-sm text-muted hover:text-ink focus-visible:outline-2 focus-visible:outline-accent"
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
 * Sources and Settings take the sheet at full height, as the apps' Sources sheet does, and gives back the
 * height it found when it closes, unless the person has moved the sheet since.
 */
function useSheetAtLarge(): void {
  const setDetent = use(SheetDetentSetter);
  const resting = use(RestingDetent);
  const found = useRef(resting);
  const latest = useRef(resting);
  useEffect(() => {
    latest.current = resting;
  }, [resting]);
  useEffect(() => {
    setDetent?.("large");
    const was = found.current;
    const current = latest;
    return () => {
      if (current.current === "large") {
        setDetent?.(was);
      }
    };
  }, [setDetent]);
}

/**
 * The phone's Sources or Settings title in the sheet's pinned header, with Done. Done goes back
 * where the page was opened from (an event, a country), as the iPhone's Done dismisses its sheet;
 * opened from a link, it goes to the map.
 */
function SheetPageTitle({ title }: { title: SheetTitle }): ReactElement {
  useSheetAtLarge();
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    // Keyboard focus starts on the title: the button that opened it has gone with the field
    // (Sources), or stays behind in the capsule (Settings).
    if (focusLost() || document.activeElement === opener(title)) {
      heading.current?.focus();
    }
  }, [title]);
  const router = useRouter();
  const canGoBack = useCanGoBack();
  const navigate = useNavigate();
  const done = useCallback(() => {
    returnFocus(title);
    if (canGoBack) {
      router.history.back();
      return;
    }
    void navigate({ to: "/map", search: NO_EVENT });
  }, [canGoBack, router, navigate, title]);
  return (
    <div className="flex items-center justify-between">
      <h1 ref={heading} tabIndex={-1} className="text-title text-ink outline-none">
        {title}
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

export { SettingsButton, SheetPageTitle, SourcesButton };
