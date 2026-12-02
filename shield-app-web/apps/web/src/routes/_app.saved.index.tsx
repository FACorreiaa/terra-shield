import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { useIsWide } from "@/app/shell/useBreakpoint.ts";
import { useSheetPage } from "@/app/shell/useSheetPage.ts";
import { SavedRegionsView } from "@/features/regions/SavedRegionsView.tsx";

/** Saved regions (`/saved`, key 3): in the sidebar on a desktop, the sheet at full height on a phone. */
function SavedSection(): ReactElement {
  useSheetPage();
  const wide = useIsWide();
  const { now } = useLiveMap();
  return (
    <section aria-label="Saved regions">
      {/* On a phone the title, with Done, sits in the sheet's pinned header. */}
      {wide ? <h1 className="px-4 pt-3 text-title text-ink">Saved regions</h1> : undefined}
      <SavedRegionsView now={now} />
    </section>
  );
}

export const Route = createFileRoute("/_app/saved/")({ component: SavedSection });
