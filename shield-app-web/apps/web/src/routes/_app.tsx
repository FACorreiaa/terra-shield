import { createFileRoute, Outlet, useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback } from "react";
import { z } from "zod";

import { AppFrame } from "@/app/shell/AppFrame.tsx";
import { LiveMapProvider } from "@/app/shell/LiveMapProvider.tsx";
import { MapSearchProvider } from "@/app/shell/MapSearchProvider.tsx";
import { usePage } from "@/app/shell/usePage.ts";
import { AlertAnnouncer } from "@/features/alerts/AlertAnnouncer.tsx";
import { useAlertWatch } from "@/features/alerts/useAlertWatch.ts";
import { ReplayProvider } from "@/features/replay/ReplayProvider.tsx";

/**
 * The app's pathless layout. Every map-backed section (`/map`, later `/c/$iso2`, `/sources`, …)
 * renders inside it, so the map and its state stay put while the section changes.
 */
function AppLayout(): ReactElement {
  useAlertWatch();
  const { onMap } = usePage();
  const navigate = useNavigate();
  const goToMap = useCallback(() => {
    void navigate({ to: "/map", search: (previous) => ({ event: previous.event }) });
  }, [navigate]);
  return (
    <ReplayProvider onMap={onMap} goToMap={goToMap}>
      <LiveMapProvider>
        <MapSearchProvider>
          <AppFrame>
            <Outlet />
          </AppFrame>
          <AlertAnnouncer />
        </MapSearchProvider>
      </LiveMapProvider>
    </ReplayProvider>
  );
}

/** Longer than any id the server issues; a longer one is not an id. */
const MAX_ID_LENGTH = 64;
const EventId = z.string().min(1).max(MAX_ID_LENGTH);

interface AppSearch {
  event?: string | undefined;
}

/** `?event=<id>`: the selected event, on any section. Anything malformed is dropped, never an error. */
function appSearch(search: Readonly<Record<string, unknown>>): AppSearch {
  const parsed = EventId.safeParse(search["event"]);
  return parsed.success ? { event: parsed.data } : {};
}

export const Route = createFileRoute("/_app")({ component: AppLayout, validateSearch: appSearch });
