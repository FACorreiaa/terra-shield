import type { Coordinate, GeoBox } from "@/domain/geo.ts";
import { longitudeSpan } from "@/domain/geo.ts";

/** An SVG view in degrees: x = longitude (past ±180° when the box crosses it), y = −latitude. */
interface Frame {
  left: number;
  top: number;
  width: number;
  height: number;
}

const FULL_TURN = 360;
const HALF_TURN = 180;
const QUARTER_TURN = 90;
/** Room around the region, as a share of its size. */
const ROOM = 1.4;
/** Never closer than this many degrees across, so a city-sized box still shows its coast. */
const MIN_WIDTH = 8;
/** The thumbnail is twice as wide as it is tall (DESIGN.md §10.4). */
const ASPECT = 2;

/** A 2:1 view around the box, with room, held inside the poles. */
function thumbnailFrame(box: GeoBox): Frame {
  const span = longitudeSpan(box);
  const centerLon = box.west + span / ASPECT;
  const centerLat = (box.north + box.south) / ASPECT;
  const width = Math.min(FULL_TURN, Math.max(MIN_WIDTH, span * ROOM, (box.north - box.south) * ASPECT * ROOM));
  const height = width / ASPECT;
  const top = Math.min(Math.max(-(centerLat + height / ASPECT), -QUARTER_TURN), QUARTER_TURN - height);
  return { left: centerLon - width / ASPECT, top, width, height };
}

/** The longitude moved by whole turns to sit nearest the frame's middle, so a point east of ±180° lands right. */
function frameLongitude(frame: Frame, longitude: number): number {
  const middle = frame.left + frame.width / ASPECT;
  let lon = longitude;
  while (lon - middle > HALF_TURN) {
    lon -= FULL_TURN;
  }
  while (middle - lon > HALF_TURN) {
    lon += FULL_TURN;
  }
  return lon;
}

/** A point in the frame's coordinates. */
function framePoint(frame: Frame, coordinate: Coordinate): { left: number; top: number } {
  return { left: frameLongitude(frame, coordinate.longitude), top: -coordinate.latitude };
}

export type { Frame };
export { framePoint, thumbnailFrame };
