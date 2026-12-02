import type { Map as MapLibreMap } from "maplibre-gl";
import { useEffect, useEffectEvent } from "react";
import { TerraDraw, TerraDrawPolygonMode, TerraDrawRectangleMode } from "terra-draw";
import type { HexColor } from "terra-draw";
import { TerraDrawMapLibreGLAdapter } from "terra-draw-maplibre-gl-adapter";

import { colorTokens } from "@/design/tokens.gen.ts";
import type { Coordinate, GeoBox } from "@/domain/geo.ts";
import { longitudeSpan, wrapLongitude } from "@/domain/geo.ts";
import type { RegionArea } from "@/domain/regions.ts";
import { areaBox } from "@/domain/regions.ts";

import type { Drawing } from "./regionOverlay.ts";
import { rejectDrawing } from "./regionOverlay.ts";

const ACCENT = colorTokens.accent as HexColor;
const CANVAS = colorTokens.canvas as HexColor;
const FILL_OPACITY = 0.12;
const OUTLINE = 2;
const POINT = 6;

const MODE = { box: "rectangle", polygon: "polygon" } as const;
/** A closed shape has at least three corners. */
const MODE_POINTS = 3;
/** Narrower than this (a tap, or taps off the globe's edge) is no area at all. */
const MIN_DEGREES = 0.01;
const FULL_TURN = 360;
const HALF_TURN = 180;

function modes(): [TerraDrawRectangleMode, TerraDrawPolygonMode] {
  const shape = { fillColor: ACCENT, fillOpacity: FILL_OPACITY, outlineColor: ACCENT, outlineWidth: OUTLINE };
  const point = { closingPointColor: ACCENT, closingPointWidth: POINT, closingPointOutlineColor: CANVAS };
  return [
    // Dragged with a mouse, or tapped corner to corner on a touch screen.
    new TerraDrawRectangleMode({ drawInteraction: "click-move-or-drag", styles: shape }),
    new TerraDrawPolygonMode({
      styles: { ...shape, ...point, coordinatePointColor: ACCENT, coordinatePointWidth: POINT },
      // Enter closes the shape; Escape is the app's, and ends the whole drawing (RegionOnMap).
    }),
  ];
}

/** Terra-draw's positions as they came, longitudes not yet wrapped: a box may run past ±180°. */
function positionsOf(coordinates: unknown): Coordinate[] {
  const [outer] = Array.isArray(coordinates) ? (coordinates as unknown[]) : [];
  if (!Array.isArray(outer)) {
    return [];
  }
  return (outer as unknown[]).flatMap((value) => {
    const [longitude, latitude] = Array.isArray(value) ? (value as unknown[]) : [];
    return typeof longitude === "number" && typeof latitude === "number" ? [{ longitude, latitude }] : [];
  });
}

/** The closed ring without its repeated first point; nothing when the ring doesn't close. */
function ringOf(positions: readonly Coordinate[]): Coordinate[] {
  const first = positions.at(0);
  const last = positions.at(-1);
  if (first === undefined || last?.longitude !== first.longitude || last.latitude !== first.latitude) {
    return [];
  }
  return positions.slice(0, -1).map(({ longitude, latitude }) => ({ longitude: wrapLongitude(longitude), latitude }));
}

/**
 * A box from its corners as drawn: wider than 180° stays wide (from the corners, not the shorter
 * way round), and a box once round the world or more is the whole world.
 */
function boxOf(positions: readonly Coordinate[]): GeoBox {
  const longitudes = positions.map((point) => point.longitude);
  const latitudes = positions.map((point) => point.latitude);
  const [south, north] = [Math.min(...latitudes), Math.max(...latitudes)];
  const [west, east] = [Math.min(...longitudes), Math.max(...longitudes)];
  if (east - west >= FULL_TURN) {
    return { west: -HALF_TURN, south, east: HALF_TURN, north };
  }
  return { west: wrapLongitude(west), south, east: wrapLongitude(east), north };
}

/** The drawn shape as a region's area: a box by its corners, a shape by its points. */
function drawnArea(mode: Drawing["mode"], coordinates: unknown): RegionArea | undefined {
  const positions = positionsOf(coordinates);
  const ring = ringOf(positions);
  if (ring.length < MODE_POINTS) {
    return undefined;
  }
  const area: RegionArea = mode === "box" ? { kind: "box", box: boxOf(positions) } : { kind: "polygon", ring };
  const box = areaBox(area);
  if (longitudeSpan(box) < MIN_DEGREES || box.north - box.south < MIN_DEGREES) {
    return undefined;
  }
  return area;
}

/** Stops terra-draw; after a style swap its sources are already gone and clearing them throws. */
function stopQuietly(draw: TerraDraw): void {
  try {
    draw.stop();
  } catch {
    // Nothing left to remove.
  }
}

/**
 * Drawing on the map with terra-draw while `drawing` is set. The shape is handed over once closed
 * and the drawing layers go; the region's own layer shows it from then on.
 */
function useRegionDraw(map: MapLibreMap, styleEpoch: number, drawing: Drawing | undefined): void {
  const done = useEffectEvent((area: RegionArea) => {
    drawing?.onDone(area);
  });
  const mode = drawing?.mode;
  useEffect(() => {
    if (mode === undefined || styleEpoch === 0) {
      return undefined;
    }
    const draw = new TerraDraw({ adapter: new TerraDrawMapLibreGLAdapter({ map }), modes: modes() });
    draw.start();
    draw.setMode(MODE[mode]);
    let handOver: ReturnType<typeof setTimeout> | undefined = undefined;
    draw.on("finish", (id) => {
      const area = drawnArea(mode, draw.getSnapshotFeature(id)?.geometry.coordinates);
      // After terra-draw has finished with the shape: handing it over ends the drawing.
      handOver = setTimeout(() => {
        if (area === undefined) {
          // Too small, or off the globe: gone from the map, and the notice says why.
          draw.clear();
          rejectDrawing();
          return;
        }
        done(area);
      }, 0);
    });
    return () => {
      clearTimeout(handOver);
      stopQuietly(draw);
    };
    // A new style (the projection, the fallback basemap) drops terra-draw's layers: it starts again.
  }, [map, styleEpoch, mode]);
}

export { drawnArea, useRegionDraw };
