import type { HazardEvent } from "@shield/api-client";

import type { Attrs, DetailTime, KeyFigure } from "./attrs.ts";
import { attrBool, attrDate, attrNumber, attrString, figures, formatNumber } from "./attrs.ts";

/** Volcanic ash advisories (Washington VAAC, ADR 38; docs/attrs.md "Volcanic ash"). */

/** A flight level is hundreds of feet. */
const FEET_PER_LEVEL = 100;
const COMPASS = ["N", "NE", "E", "SE", "S", "SW", "W", "NW"] as const;
const FULL_TURN = 360;

/** VAACs grade nothing: every ash event is moderate by rule (docs/severity.md). */
const ASH_SEVERITY_NOTE =
  "Advice for aviation about ash in the air. Advisories carry no severity; every one is shown as moderate.";

/** "13,000 ft" for FL130; a base of 0 is the surface. The badge's line keeps the levels as issued. */
function height(attrs: Attrs, key: "topFL" | "baseFL"): string | undefined {
  const level = attrNumber(attrs, key);
  if (level === undefined) {
    return undefined;
  }
  return level === 0 ? "Surface" : `${formatNumber(level * FEET_PER_LEVEL)} ft`;
}

/** "SW at 10 kt": where the cloud is going. */
function motion(attrs: Attrs): string | undefined {
  const degrees = attrNumber(attrs, "motionDeg");
  const knots = attrNumber(attrs, "motionKt");
  if (degrees === undefined || knots === undefined) {
    return undefined;
  }
  const point = COMPASS[Math.round((degrees / FULL_TURN) * COMPASS.length) % COMPASS.length];
  return point === undefined ? undefined : `${point} at ${formatNumber(knots)} kt`;
}

/** How high the ash reaches and where it is going, from the latest advisory. */
function ashFigures(attrs: Attrs): KeyFigure[] {
  return figures([
    ["Ash top", height(attrs, "topFL"), true],
    ["Ash base", height(attrs, "baseFL")],
    ["Moving", motion(attrs)],
    ["Ash", attrBool(attrs, "identifiable") === false ? "None identifiable in the latest advisory" : undefined],
    ["Volcano", attrString(attrs, "volcano")],
    ["Advisory", attrString(attrs, "advisoryNumber")],
  ]);
}

/** When the next advisory is due, while there is one to wait for. */
function ashClosingTime(event: Pick<HazardEvent, "attrs">): DetailTime[] {
  const next = attrDate(event.attrs, "nextAdvisoryAt");
  return next === undefined ? [] : [{ label: "Next advisory due", date: next, dateOnly: false }];
}

export { ASH_SEVERITY_NOTE, ashClosingTime, ashFigures };
