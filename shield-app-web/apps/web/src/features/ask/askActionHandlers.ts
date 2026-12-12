import { filtersAfter } from "@/domain/askFilters.ts";
import type { AskAction, AskEffect } from "@/domain/askTurn.ts";
import { savedFilters, setQuery, setShowsConflicts, setShowsDetections } from "@/features/filters/filterPrefs.ts";
import { setHighlight } from "@/features/map/highlight.ts";

/**
 * The client actions that change what the map shows rather than where it looks (docs/agent.md
 * "Client actions"). Each reads the state when it applies, never a copy from when the question was
 * sent, so two actions in one answer, or a switch flipped mid-answer, still land right.
 */

/** Applies `filters.set` and persists it as the filter sheet would; the turn keeps the old filters for Undo. */
function applyFilters(action: AskAction): AskEffect | undefined {
  const before = savedFilters().query;
  const after = filtersAfter(before, action);
  if (after === undefined) {
    return undefined;
  }
  setQuery(after);
  return { kind: "filters", before, after };
}

/** The layers this client has, by `layer.set`'s name; military bases and historic sites aren't here. */
type LayerSetters = Readonly<Record<string, (on: boolean) => void>>;

function applyLayer(action: AskAction, setFlights: (on: boolean) => void): AskEffect | undefined {
  const setters: LayerSetters = {
    detections: setShowsDetections,
    conflicts: setShowsConflicts,
    flights: setFlights,
  };
  const { layer, on } = action;
  const set = typeof layer === "string" ? setters[layer] : undefined;
  if (set === undefined || typeof on !== "boolean") {
    return undefined;
  }
  set(on);
  return { kind: "changed" };
}

/** Rings the events the answer is about; the next question or a tap on the map clears them. */
function applyHighlight(action: AskAction): AskEffect | undefined {
  const { ids } = action;
  const listed = Array.isArray(ids) ? ids.filter((id): id is string => typeof id === "string") : [];
  if (listed.length === 0) {
    return undefined;
  }
  setHighlight(listed);
  return { kind: "changed" };
}

export { applyFilters, applyHighlight, applyLayer };
