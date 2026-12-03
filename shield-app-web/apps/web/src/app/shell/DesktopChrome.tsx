import type { ReactElement, ReactNode } from "react";
import { useLayoutEffect } from "react";

import { REPLAY_BAR_HEIGHT } from "@/features/replay/ReplayBar.tsx";
import { useReplay } from "@/features/replay/replayContext.ts";

import { DesktopReplay } from "./DesktopReplay.tsx";
import type { Insets } from "./insets.ts";
import { MAP_CONTROLS, INSPECTOR_WIDTH, MAP_GAP, SIDEBAR_WIDTH_CLASS } from "./insets.ts";
import { MonitorHud } from "./MonitorHud.tsx";
import { SectionNav } from "./SectionNav.tsx";
import { SelectedDetail } from "./SelectedDetail.tsx";
import { SidebarBody } from "./SidebarBody.tsx";
import { SourcesNavRow } from "./SourcesNavRow.tsx";

interface DesktopChromeProps {
  /** The open section's body (the route), shown under the navigation. */
  children: ReactNode;
  inspectorOpen: boolean;
  onInsets: (insets: Insets) => void;
}

function Inspector(): ReactElement {
  return (
    <aside
      aria-label="Inspector"
      data-detail-scroller
      className="absolute top-3 right-3 bottom-3 z-10 w-[352px] overflow-y-auto rounded-lg border border-hairline-strong shadow-floating material-floating contrast-more:bg-panel contrast-more:backdrop-filter-none"
    >
      <SelectedDetail />
    </aside>
  );
}

/**
 * The desktop shell's chrome (≥ 1024 px, DESIGN.md §10 shells after Mac.dc.html): the sidebar with
 * the sections and the open section's body, and the inspector floating over the map's right edge.
 * The map itself is drawn by the frame, so it survives a change of shell.
 */
function DesktopChrome({ children, inspectorOpen, onInsets }: DesktopChromeProps): ReactElement {
  const replaying = useReplay().at !== undefined;
  useLayoutEffect(() => {
    onInsets({
      top: 0,
      right: inspectorOpen ? INSPECTOR_WIDTH + 2 * MAP_GAP : 0,
      bottom: replaying ? REPLAY_BAR_HEIGHT + MAP_GAP : 0,
      left: 0,
      controls: MAP_CONTROLS,
    });
  }, [inspectorOpen, replaying, onInsets]);

  return (
    <>
      <aside
        aria-label="Sidebar"
        className={`absolute inset-y-0 left-0 z-10 flex ${SIDEBAR_WIDTH_CLASS} flex-col border-r border-hairline bg-panel`}
      >
        {/* The nav mark is in the site's header above (owner, 2026-11-26). */}
        <div className="pt-3">
          <SectionNav />
        </div>
        <SidebarBody>{children}</SidebarBody>
        <SourcesNavRow />
      </aside>
      <MonitorHud />
      <DesktopReplay />
      {inspectorOpen ? <Inspector /> : undefined}
    </>
  );
}

export { DesktopChrome };
