import type { ReactElement } from "react";

import { FrontHeadline } from "@/features/frontLine/FrontHeadline.tsx";

import { useLiveMap } from "./liveMapContext.ts";
import { MapStatStrip } from "./MapStatStrip.tsx";

/** The sheet's strip from half height up: the stat strip, and the front line headline while that layer is on. */
function SheetStrip(): ReactElement {
  const { selectFront } = useLiveMap();
  return (
    <div className="flex flex-col gap-2 border-b border-hairline px-4 pb-3">
      <MapStatStrip />
      <FrontHeadline onOpen={selectFront} />
    </div>
  );
}

export { SheetStrip };
