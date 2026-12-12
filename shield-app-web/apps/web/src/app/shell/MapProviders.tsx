import type { ReactElement, ReactNode } from "react";

import { AskProvider } from "@/features/ask/AskProvider.tsx";

import { MapSearchProvider } from "./MapSearchProvider.tsx";

/** What the map's sections share beside the live map itself: the search, and Ask's conversation. */
function MapProviders({ children }: { children: ReactNode }): ReactElement {
  return (
    <MapSearchProvider>
      <AskProvider>{children}</AskProvider>
    </MapSearchProvider>
  );
}

export { MapProviders };
