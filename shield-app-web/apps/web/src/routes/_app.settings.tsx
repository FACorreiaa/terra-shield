import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { useIsWide } from "@/app/shell/useBreakpoint.ts";
import { useSheetPage } from "@/app/shell/useSheetPage.ts";
import { SettingsView } from "@/features/settings/SettingsView.tsx";

/** Settings (`/settings`, key `,`): in the sidebar on a desktop, the sheet at full height on a phone. */
function SettingsSection(): ReactElement {
  useSheetPage();
  const wide = useIsWide();
  return (
    <section aria-label="Settings">
      {/* On a phone the title, with Done, sits in the sheet's pinned header. */}
      {wide ? <h1 className="px-4 pt-3 text-title text-ink">Settings</h1> : undefined}
      <SettingsView />
    </section>
  );
}

export const Route = createFileRoute("/_app/settings")({ component: SettingsSection });
