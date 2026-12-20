import type { ReactElement, ReactNode } from "react";
import { use, useCallback } from "react";

import { DisclaimerBanner } from "@/components/DisclaimerBanner.tsx";
import { BackToAsk } from "@/features/ask/BackToAsk.tsx";

import { closeSelection, useLiveMap } from "./liveMapContext.ts";
import { useMapSearch } from "./mapSearchContext.ts";
import { SearchPanel } from "./SearchPanel.tsx";
import { SelectedDetail } from "./SelectedDetail.tsx";
import { RestingDetent } from "./sheetDetents.ts";
import { SheetStrip } from "./SheetStrip.tsx";
import { usePage } from "./usePage.ts";

/** The section, under the map's full strip from half height up; Countries has its own numbers. */
function SectionBody({ children }: { children: ReactNode }): ReactElement {
  const detent = use(RestingDetent);
  const { onMap } = usePage();
  return (
    <>
      {detent === "peek" || !onMap ? undefined : <SheetStrip />}
      {children}
    </>
  );
}

/**
 * What the sheet's body shows: search's results while searching (they win over a selection, as in
 * MapSheet.swift), else the selected event, else the section. The section stays mounted under
 * them, so a country keeps its filter and camera. The disclaimer closes it, so it is always one
 * scroll away; the event's detail carries its own.
 */
function SheetBody({ children }: { children: ReactNode }): ReactElement {
  const live = useLiveMap();
  const { inspecting } = live;
  const { active } = useMapSearch();
  const detail = !active && inspecting;
  // Sources carries the disclaimer at its top, as in the apps; once is enough.
  const { sources, ask } = usePage();
  // An event, an aircraft or a front line day: whichever is open closes, back to the conversation.
  const back = useCallback(() => {
    closeSelection(live);
  }, [live]);
  return (
    <>
      {active ? <SearchPanel /> : undefined}
      {/* An event opened from Ask stacks over the conversation, with the way back above it. */}
      {detail && ask ? (
        <div className="flex px-2 pt-2">
          <BackToAsk onBack={back} />
        </div>
      ) : undefined}
      {detail ? <SelectedDetail /> : undefined}
      <div hidden={active || detail}>
        <SectionBody>{children}</SectionBody>
      </div>
      {detail || sources ? undefined : (
        <footer className="border-t border-hairline px-4 py-4">
          <DisclaimerBanner variant="footer" />
        </footer>
      )}
    </>
  );
}

export { SheetBody };
