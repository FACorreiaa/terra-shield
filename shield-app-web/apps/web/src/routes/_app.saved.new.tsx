import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { useIsWide } from "@/app/shell/useBreakpoint.ts";
import { useSheetPage } from "@/app/shell/useSheetPage.ts";
import { RegionEditor } from "@/features/regions/RegionEditor.tsx";

/** A new saved region (`/saved/new`): the sidebar on a desktop, the sheet at half height on a phone, the map above it. */
function NewRegionSection(): ReactElement {
  useSheetPage();
  const wide = useIsWide();
  return (
    <section aria-label="New region">
      {wide ? <h1 className="px-4 pt-3 text-title text-ink">New region</h1> : undefined}
      <RegionEditor />
    </section>
  );
}

export const Route = createFileRoute("/_app/saved/new")({ component: NewRegionSection });
