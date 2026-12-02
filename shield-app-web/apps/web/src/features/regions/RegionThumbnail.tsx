import type { HazardEvent, Severity } from "@shield/api-client";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { longitudeSpan, unwrapped } from "@/domain/geo.ts";
import type { RegionArea } from "@/domain/regions.ts";
import { areaBox } from "@/domain/regions.ts";

import type { Frame } from "./thumbnailFrame.ts";
import { framePoint, thumbnailFrame } from "./thumbnailFrame.ts";
import { worldOutline } from "./worldOutline.ts";

const WORLD_ID = "shield-world-110m";
const FULL_TURN = 360;
/** A dot's radius as a share of the frame's width. */
const DOT = 0.014;

const DOT_FILL: Record<Severity, string> = {
  minor: "fill-severity-minor",
  moderate: "fill-severity-moderate",
  severe: "fill-severity-severe",
  extreme: "fill-severity-extreme",
};

/** The countries' outlines once per page, for every thumbnail to draw by reference. */
function WorldOutlineDefs(): ReactElement {
  return (
    <svg aria-hidden width="0" height="0" className="absolute">
      <defs>
        {/* Hairlines stay a hairline at any zoom: the view is in degrees. */}
        <path id={WORLD_ID} d={worldOutline()} vectorEffect="non-scaling-stroke" />
      </defs>
    </svg>
  );
}

/** The drawn shape; a country is shown by its framing alone. */
function AreaShape({ area, frame }: { area: RegionArea; frame: Frame }): ReactElement | undefined {
  if (area.kind === "country") {
    return undefined;
  }
  const className = "fill-accent/15 stroke-accent [vector-effect:non-scaling-stroke]";
  if (area.kind === "box") {
    const { left } = framePoint(frame, { longitude: area.box.west, latitude: area.box.north });
    const width = longitudeSpan(area.box);
    return (
      <rect
        x={left}
        y={-area.box.north}
        width={width}
        height={area.box.north - area.box.south}
        className={className}
        strokeWidth={1.5}
      />
    );
  }
  const [first] = area.ring;
  const anchor = first === undefined ? 0 : framePoint(frame, first).left;
  const points = unwrapped(area.ring, anchor).map((point) => `${point.longitude},${-point.latitude}`);
  return <polygon points={points.join(" ")} className={className} strokeWidth={1.5} />;
}

interface RegionThumbnailProps {
  area: RegionArea;
  /** The region's events, drawn as dots in their severity's colour, most severe on top. */
  events: readonly HazardEvent[];
}

/** A 2:1 map of the region from Natural Earth 1:110m (DESIGN.md §10.4); decorative, the card says it in words. */
function RegionThumbnail({ area, events }: RegionThumbnailProps): ReactElement {
  const frame = useMemo(() => thumbnailFrame(areaBox(area)), [area]);
  const radius = frame.width * DOT;
  return (
    <svg
      aria-hidden
      viewBox={`${frame.left} ${frame.top} ${frame.width} ${frame.height}`}
      preserveAspectRatio="xMidYMid slice"
      className="aspect-[2/1] w-full rounded-md bg-canvas"
    >
      <g className="fill-ink/8 stroke-hairline" strokeWidth={0.75}>
        <use href={`#${WORLD_ID}`} x={-FULL_TURN} />
        <use href={`#${WORLD_ID}`} />
        <use href={`#${WORLD_ID}`} x={FULL_TURN} />
      </g>
      <AreaShape area={area} frame={frame} />
      {events.map((event) => {
        const { left, top } = framePoint(frame, event.centroid);
        return (
          <circle
            key={event.id}
            cx={left}
            cy={top}
            r={radius}
            className={`${DOT_FILL[event.severity]} stroke-canvas`}
            strokeWidth={0.5}
          />
        );
      })}
    </svg>
  );
}

export { RegionThumbnail, WorldOutlineDefs };
