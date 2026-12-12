import { useMatch, useNavigate } from "@tanstack/react-router";
import { useCallback, useSyncExternalStore } from "react";

/** The buttons that open a sheet page, given focus back when it closes. */
type Opener = "Sources" | "Settings" | "Saved" | "Alerts";

interface SheetPage {
  /** The page's title, beside Done. */
  title: string;
  opener: Opener;
  /** How high the phone's sheet opens for it. */
  detent: "large" | "medium";
}

interface Page {
  /** The Monitor's map and list. */
  onMap: boolean;
  /** The Countries list. */
  listing: boolean;
  /** The open country's code as written in the address, on its overview. */
  country: string | undefined;
  /** Sources & attribution. */
  sources: boolean;
  /** Settings. */
  settings: boolean;
  /** The saved regions' list. */
  savedList: boolean;
  /** Adding a region. */
  newRegion: boolean;
  /** The open saved region's id, on its page. */
  regionId: string | undefined;
  /** The alert center. */
  alerts: boolean;
  /** Ask, the agent (ADR 40). */
  ask: boolean;
  /** A page that takes the phone's sheet with its title and Done, and the button that opened it. */
  sheetPage: SheetPage | undefined;
  /** A page with no use for the map's search field: the Countries list (its own filter) and the sheet pages. */
  fieldless: boolean;
}

type SheetFlags = Pick<Page, "sources" | "settings" | "savedList" | "newRegion" | "alerts">;

/**
 * Sources, Settings and the regions' list take the sheet at full height; a new region keeps the map
 * in view to draw on. A saved region opens as a country does, with its own header and Close.
 */
function sheetPageOf(flags: SheetFlags): SheetPage | undefined {
  if (flags.sources) {
    return { title: "Sources", opener: "Sources", detent: "large" };
  }
  if (flags.settings) {
    return { title: "Settings", opener: "Settings", detent: "large" };
  }
  if (flags.savedList) {
    return { title: "Saved regions", opener: "Saved", detent: "large" };
  }
  if (flags.alerts) {
    return { title: "Alerts", opener: "Alerts", detent: "large" };
  }
  return flags.newRegion ? { title: "New region", opener: "Saved", detent: "medium" } : undefined;
}

/** Which section the address shows, by route rather than by path text (a trailing slash, a case). */
function usePage(): Page {
  const onMap = useMatch({ from: "/_app/map", shouldThrow: false }) !== undefined;
  const listing = useMatch({ from: "/_app/countries/", shouldThrow: false }) !== undefined;
  const country = useMatch({
    from: "/_app/countries/$iso2",
    shouldThrow: false,
    select: (match) => match.params.iso2,
  });
  const sources = useMatch({ from: "/_app/sources", shouldThrow: false }) !== undefined;
  const settings = useMatch({ from: "/_app/settings", shouldThrow: false }) !== undefined;
  const savedList = useMatch({ from: "/_app/saved/", shouldThrow: false }) !== undefined;
  const newRegion = useMatch({ from: "/_app/saved/new", shouldThrow: false }) !== undefined;
  const regionId = useMatch({
    from: "/_app/saved/$regionId",
    shouldThrow: false,
    select: (match) => match.params.regionId,
  });
  const alerts = useMatch({ from: "/_app/alerts", shouldThrow: false }) !== undefined;
  const ask = useMatch({ from: "/_app/ask", shouldThrow: false }) !== undefined;
  const sheetPage = sheetPageOf({ sources, settings, savedList, newRegion, alerts });
  return {
    onMap,
    listing,
    country,
    sources,
    settings,
    savedList,
    newRegion,
    regionId,
    alerts,
    ask,
    sheetPage,
    fieldless: listing || ask || sheetPage !== undefined,
  };
}

/** Keyboard focus after a country closes: its row in the list, else the list's filter. */
function focusCountryRow(code: string | undefined): void {
  const row = code === undefined ? undefined : document.querySelector<HTMLElement>(`[data-country-row="${code}"]`);
  (row ?? document.querySelector<HTMLElement>("[data-country-filter]"))?.focus();
}

/** Closes a country's overview up to the Countries list, and puts keyboard focus on its row there. */
function useCloseCountry(): (code: string | undefined) => void {
  const navigate = useNavigate();
  return useCallback(
    (code: string | undefined) => {
      const close = async (): Promise<void> => {
        await navigate({ to: "/countries" });
        requestAnimationFrame(() => {
          focusCountryRow(code);
        });
      };
      void close();
    },
    [navigate],
  );
}

/** Closes a saved region up to the regions' list, and puts keyboard focus on its card there. */
function useCloseRegion(): (id: string) => void {
  const navigate = useNavigate();
  return useCallback(
    (id: string) => {
      const close = async (): Promise<void> => {
        await navigate({ to: "/saved", search: {} });
        requestAnimationFrame(() => {
          document.querySelector<HTMLElement>(`[data-region-card="${CSS.escape(id)}"]`)?.focus();
        });
      };
      void close();
    },
    [navigate],
  );
}

// Choosing the country already open (from search) opens it afresh: framed again, focus on its name.
// The address doesn't change, so the open country counts these instead.
let reopens = 0;
const listeners = new Set<() => void>();

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function reopenCountry(): void {
  reopens += 1;
  for (const listener of listeners) {
    listener();
  }
}

function currentReopens(): number {
  return reopens;
}

/** How many times the open country was chosen again; part of what makes an arrival new. */
function useReopens(): number {
  return useSyncExternalStore(subscribe, currentReopens);
}

export type { Opener, Page, SheetPage };
export { reopenCountry, useCloseCountry, useCloseRegion, usePage, useReopens };
