import type { Position } from "geojson";

import { countriesGeoJSON } from "@/features/map/fallbackStyle.ts";

/** Tenths of a degree are finer than a thumbnail's pixel. */
const PRECISION = 10;

function ringPath(ring: readonly Position[]): string {
  const points = ring.map(
    ([lon = 0, lat = 0]) => `${Math.round(lon * PRECISION) / PRECISION} ${Math.round(-lat * PRECISION) / PRECISION}`,
  );
  return `M${points.join("L")}Z`;
}

let cached: string | undefined = undefined;

/**
 * Every country's outline from Natural Earth 1:110m as one SVG path in degrees (x = longitude,
 * y = −latitude), drawn once per page and reused by each region's thumbnail.
 */
function worldOutline(): string {
  if (cached === undefined) {
    const parts: string[] = [];
    for (const country of countriesGeoJSON().features) {
      const { geometry } = country;
      if (geometry.type === "Polygon") {
        parts.push(...geometry.coordinates.map((ring) => ringPath(ring)));
      } else if (geometry.type === "MultiPolygon") {
        parts.push(...geometry.coordinates.flat().map((ring) => ringPath(ring)));
      }
    }
    cached = parts.join("");
  }
  return cached;
}

export { worldOutline };
