import type { ReactElement } from "react";

import { ReplayBar } from "@/features/replay/ReplayBar.tsx";

import { useLiveMap } from "./liveMapContext.ts";

/** The time bar along the map's bottom, centred between the sidebar and the inspector. */
function DesktopReplay(): ReactElement {
  const { shown } = useLiveMap();
  return (
    <div className="pointer-events-none absolute right-[calc(var(--map-inset-right,0px)+0.75rem)] bottom-3 left-[calc(248px+0.75rem)] z-10 flex justify-center *:pointer-events-auto">
      <ReplayBar recordedSince={shown?.recordedSince} />
    </div>
  );
}

export { DesktopReplay };
