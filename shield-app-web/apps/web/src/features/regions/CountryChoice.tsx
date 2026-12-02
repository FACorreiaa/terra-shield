import type { ChangeEvent, ReactElement } from "react";
import { useCallback, useRef, useState } from "react";

import type { Country } from "@/domain/countries.ts";
import { mapBox, matching } from "@/domain/countries.ts";
import type { RegionArea } from "@/domain/regions.ts";
import { useCountries } from "@/features/countries/useCountries.ts";

const FIELD =
  "flex h-11 items-center rounded-sm bg-ink/8 px-3 text-body focus-within:outline-2 focus-within:outline-accent";

interface CountryChoiceProps {
  onChoose: (area: RegionArea, name: string) => void;
}

function CountryButton({
  country,
  onChoose,
}: {
  country: Country;
  onChoose: (country: Country) => void;
}): ReactElement {
  const click = useCallback(() => {
    onChoose(country);
  }, [country, onChoose]);
  return (
    <button
      type="button"
      onClick={click}
      className="flex min-h-11 w-full items-center justify-between rounded-sm px-2 text-left text-body text-ink hover:bg-ink/5 focus-visible:outline-2 focus-visible:outline-accent"
    >
      {country.name}
      <span className="font-mono text-meta text-muted">{country.iso2}</span>
    </button>
  );
}

/** A country by name or ISO code, from the countries the server covers (the map's search rule). */
function CountryChoice({ onChoose }: CountryChoiceProps): ReactElement {
  const [text, setText] = useState("");
  const field = useRef<HTMLInputElement>(null);
  const countries = useCountries(true);
  const found = matching(text, countries.data ?? []);
  const change = useCallback((event: ChangeEvent<HTMLInputElement>) => {
    setText(event.target.value);
  }, []);
  const choose = useCallback(
    (country: Country) => {
      onChoose({ kind: "country", iso2: country.iso2, box: mapBox(country, []) }, country.name);
      // Chosen: the line above says so, and the list has done its job. Focus was on the row that
      // goes with it: it comes back to the field.
      setText("");
      field.current?.focus();
    },
    [onChoose],
  );
  return (
    <div className="flex flex-col gap-2">
      <div className={FIELD}>
        <input
          ref={field}
          type="search"
          value={text}
          onChange={change}
          placeholder="Country name or code"
          aria-label="Country"
          autoComplete="off"
          className="h-full min-w-0 flex-1 bg-transparent text-[1rem] text-ink outline-none placeholder:text-muted [&::-webkit-search-cancel-button]:appearance-none"
        />
      </div>
      {countries.isError ? <p className="text-meta text-muted">Couldn’t load the countries.</p> : undefined}
      {found.length === 0 ? undefined : (
        <ul aria-label="Matching countries" className="-mx-2 flex flex-col">
          {found.map((country) => (
            <li key={country.iso2}>
              <CountryButton country={country} onChoose={choose} />
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

export { CountryChoice };
