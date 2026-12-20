import type { Feature, FeatureCollection } from "geojson";
import { X } from "lucide-react";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import type { Direction, FrontAttribution, FrontDay } from "@/domain/frontLine.ts";
import { FRONT_AREA_NOTE, FRONT_REVISION_NOTE, FRONT_SOURCE_LINE, areaWords, dayLabel } from "@/domain/frontLine.ts";
import type { Coordinate, GeoBox } from "@/domain/geo.ts";
import { eventShape, frame } from "@/domain/geo.ts";

import { useFrontLine } from "./frontLineContext.ts";

interface FrontDetailProps {
  /** The published day it opened on, `YYYY-MM-DD`. */
  date: string;
  onClose: () => void;
  /** Frames a place's shape on the main map. */
  onCentre: (box: GeoBox) => void;
}

/** A place is framed this many degrees across at least: about 10 km, a village and its fields. */
const PLACE_SPAN_DEG = 0.1;
const UNNAMED = "Unnamed place";
const GROUPS: readonly { direction: Direction; label: string }[] = [
  { direction: "toRussia", label: "To Russia" },
  { direction: "toUkraine", label: "To Ukraine" },
];

interface Place {
  id: number;
  name: string;
  /** Where to frame it; none when its shape didn't come with the cells. */
  box: GeoBox | undefined;
}

/** The place's frame from its cell: polygons only, as the cells file holds. */
function boxOf(feature: Feature): GeoBox | undefined {
  const { geometry } = feature;
  if (geometry.type !== "Polygon" && geometry.type !== "MultiPolygon") {
    return undefined;
  }
  const shape = eventShape({ type: geometry.type, coordinates: geometry.coordinates });
  if (shape?.kind !== "polygons") {
    return undefined;
  }
  const corner: Coordinate | undefined = shape.polygons[0]?.[0]?.[0];
  return corner === undefined ? undefined : frame(shape, corner, PLACE_SPAN_DEG);
}

/** The day's places in one direction, named from the cells, by name with the unnamed last. */
function placesOf(ids: readonly number[], cells: FeatureCollection | undefined): Place[] {
  const byId = new Map(cells?.features.map((feature) => [feature.id, feature]));
  const found = ids.map((id) => {
    const feature = byId.get(id);
    const name: unknown = feature?.properties?.["name"];
    return {
      id,
      name: typeof name === "string" && name !== "" ? name : UNNAMED,
      box: feature === undefined ? undefined : boxOf(feature),
    };
  });
  return found.toSorted((first, second) => {
    if ((first.name === UNNAMED) !== (second.name === UNNAMED)) {
      return first.name === UNNAMED ? 1 : -1;
    }
    return first.name.localeCompare(second.name);
  });
}

function PlaceRow({ place, onCentre }: { place: Place; onCentre: (box: GeoBox) => void }): ReactElement {
  const { box } = place;
  const centre = useCallback(() => {
    if (box !== undefined) {
      onCentre(box);
    }
  }, [box, onCentre]);
  if (box === undefined) {
    // Nothing to frame: a plain row, not a button that does nothing (spec Review Focus 4).
    return <li className="flex min-h-11 items-center text-body text-muted">{place.name}</li>;
  }
  return (
    <li>
      <button
        type="button"
        onClick={centre}
        className="flex min-h-11 w-full items-center rounded-sm text-left text-body text-ink hover:bg-ink/5 focus-visible:outline-2 focus-visible:outline-accent"
      >
        {place.name}
      </button>
    </li>
  );
}

function Groups({ day, onCentre }: { day: FrontDay; onCentre: (box: GeoBox) => void }): ReactElement {
  const { places, loading } = useFrontLine();
  const shown = GROUPS.filter(({ direction }) => day.changes[direction].length > 0);
  if (shown.length === 0) {
    return <p className="text-body text-muted">No places changed hands</p>;
  }
  return (
    <>
      {shown.map(({ direction, label }) => (
        <section key={direction} className="flex flex-col gap-1">
          <h3 className="text-micro tracking-[0.08em] text-muted uppercase">
            {label} · {day.changes[direction].length}
          </h3>
          {/* Names come with the shapes: until then every row would read "Unnamed place". */}
          {loading ? (
            <p className="text-meta text-muted">Loading place names…</p>
          ) : (
            <ul aria-label={label} className="flex flex-col">
              {placesOf(day.changes[direction], places).map((place) => (
                <PlaceRow key={place.id} place={place} onCentre={onCentre} />
              ))}
            </ul>
          )}
        </section>
      ))}
    </>
  );
}

/** "Rough area", only for a day with some, its note always directly under the rows (spec §6.5). */
function RoughArea({ day }: { day: FrontDay }): ReactElement | undefined {
  const rows = GROUPS.flatMap(({ direction, label }) => {
    const words = areaWords(day.areaKm2[direction]);
    return words === undefined ? [] : [`${label} ${words}`];
  });
  if (rows.length === 0) {
    return undefined;
  }
  return (
    <section className="flex flex-col gap-1">
      <h3 className="text-micro tracking-[0.08em] text-muted uppercase">Rough area</h3>
      {rows.map((row) => (
        <p key={row} className="font-mono text-body text-ink tabular-nums">
          {row}
        </p>
      ))}
      <p className="text-meta text-muted">{FRONT_AREA_NOTE}</p>
    </section>
  );
}

function Credits({ attribution }: { attribution: FrontAttribution }): ReactElement {
  const link = "text-meta text-accent underline-offset-2 hover:underline";
  return (
    <footer className="flex flex-col gap-2 border-t border-hairline pt-4">
      <p className="text-meta text-muted">{FRONT_REVISION_NOTE}</p>
      <a href={attribution.licenseUrl} target="_blank" rel="noopener noreferrer" className={link}>
        {attribution.notice}
      </a>
      <a href={attribution.sourceUrl} target="_blank" rel="noopener noreferrer" className={link}>
        VIINA on GitHub
      </a>
      {attribution.namesCredit === undefined ? undefined : (
        <p className="text-meta text-muted">{attribution.namesCredit}</p>
      )}
    </footer>
  );
}

/**
 * One day's changes in the inspector or the sheet (spec §6.4): the places that changed hands by
 * direction, the rough area with its note, and the credits. Nothing once the day has left the week.
 */
function FrontDetail({ date, onClose, onCentre }: FrontDetailProps): ReactElement | undefined {
  const { week } = useFrontLine();
  const day = useMemo(() => week?.days.find((each) => each.date === date), [week, date]);
  if (week === undefined || day === undefined) {
    return undefined;
  }
  const title = `Changed hands, ${dayLabel(day.date)}`;
  return (
    <article aria-label={title} className="flex flex-col gap-5 p-4">
      <header className="flex items-start gap-3">
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <p className="text-micro tracking-[0.08em] text-muted uppercase">Front line changes</p>
          <h2 tabIndex={-1} data-detail-heading className="text-title text-ink outline-none">
            {title}
          </h2>
        </div>
        <button
          type="button"
          aria-label="Close"
          title="Close (Esc)"
          onClick={onClose}
          className="-mt-2 -mr-2 flex size-11 shrink-0 items-center justify-center rounded-sm text-muted hover:bg-ink/8 hover:text-ink focus-visible:outline-2 focus-visible:outline-accent"
        >
          <X className="size-4" aria-hidden />
        </button>
      </header>
      <div className="flex flex-col gap-1">
        <p className="text-meta text-muted">{FRONT_SOURCE_LINE}</p>
        <p className="text-meta text-muted">{week.attribution.uses}</p>
      </div>
      <Groups day={day} onCentre={onCentre} />
      <RoughArea day={day} />
      <Credits attribution={week.attribution} />
    </article>
  );
}

export { FrontDetail };
