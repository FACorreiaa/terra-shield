import type { ReactElement } from "react";
import { useCallback } from "react";

import { toggling } from "@/domain/filters.ts";
import type { StatFilter } from "@/domain/statStrip.ts";
import { StatStrip } from "@/features/monitor/StatStrip.tsx";

import { useLiveMap } from "./liveMapContext.ts";
import { useCells } from "./useCells.ts";

/** The stat strip for what the map shows; its high-severity and warnings cells filter the map. */
function MapStatStrip(): ReactElement {
  const { query, setQuery } = useLiveMap();
  const cells = useCells();
  const toggle = useCallback(
    (filter: StatFilter) => {
      setQuery(toggling(query, filter));
    },
    [query, setQuery],
  );
  return <StatStrip cells={cells} query={query} onToggle={toggle} />;
}

export { MapStatStrip };
