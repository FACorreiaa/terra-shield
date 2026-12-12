import type { ReactElement } from "react";
import { useCallback } from "react";

import { useLiveMap } from "@/app/shell/liveMapContext.ts";
import { useCountryArrival } from "@/app/shell/useCountryArrival.ts";
import { countryName } from "@/domain/place.ts";
import { CountryView } from "@/features/countries/CountryView.tsx";
import { useCountries } from "@/features/countries/useCountries.ts";
import { useCountrySummary } from "@/features/countries/useCountrySummary.ts";

import { BackToAsk } from "./BackToAsk.tsx";

/**
 * A country an answer opened (`country.open`), stacked over the conversation in the same panel
 * (DESIGN.md §10.9, owner 2026-12-12). The map frames it as the Countries section would; "‹ Ask" and
 * its Close both go back to the conversation, which kept running underneath.
 */
function AskCountry({ iso2, onBack }: { iso2: string; onBack: () => void }): ReactElement {
  const { code, state, retry } = useCountrySummary(iso2);
  const known = useCountries(true).data?.find((country) => country.iso2 === code);
  const { sources, selectedId, choose, now } = useLiveMap();
  useCountryArrival(code ?? iso2, state, known);
  const back = useCallback(() => {
    onBack();
  }, [onBack]);
  const name = state.kind === "loaded" ? state.summary.country.name : (known?.name ?? countryName(code ?? iso2));
  return (
    <div className="flex flex-col pt-2">
      <BackToAsk onBack={back} />
      <CountryView
        name={name}
        code={code}
        state={state}
        sources={sources}
        selectedId={selectedId}
        now={now}
        onSelect={choose}
        onClose={back}
        onRetry={retry}
      />
    </div>
  );
}

export { AskCountry };
