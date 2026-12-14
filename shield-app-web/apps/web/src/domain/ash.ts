/**
 * The volcanic-ash layer's words (ADR 38). Advisories are aviation guidance about ash in the air,
 * read only from the Washington VAAC, so the layer says so every time it is on.
 */

/** Always under the legend's headline, whatever its state. */
const ASH_NOTE =
  "Aviation advisories from the Washington VAAC (the Americas): ash in the air, not a hazard on the ground.";

/** The list section's header and the line under it. */
const ASH_SECTION = "Volcanic ash · aviation advisories";
const ASH_SECTION_NOTE = "Ash in the air, from the Washington VAAC. The volcano itself is listed with the hazards.";

interface AshLegendState {
  /** Advisories in the answer shown; undefined before the first one since the layer was turned on. */
  count: number | undefined;
  failed: boolean;
  /** Our server has never had the VAAC's data: an empty answer says nothing about the place. */
  noData?: boolean;
}

/** "Volcanic ash · 2 advisories in this view", or how it is loading or failed. */
function ashHeadline({ count, failed, noData = false }: AshLegendState): string {
  if (failed) {
    return "Volcanic ash didn’t load";
  }
  if (count === undefined) {
    return "Volcanic ash · loading…";
  }
  if (count === 0) {
    return noData ? "Volcanic ash · no data yet" : "Volcanic ash · none in this view";
  }
  return `Volcanic ash · ${count} ${count === 1 ? "advisory" : "advisories"} in this view`;
}

export { ASH_NOTE, ASH_SECTION, ASH_SECTION_NOTE, ashHeadline };
