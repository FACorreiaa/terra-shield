import { useSyncExternalStore } from "react";

/**
 * The events an Ask answer pointed at (`events.highlight`, ADR 40), ringed on the map. In memory only:
 * cleared by the next question and by any tap on the map.
 */
const NONE: readonly string[] = [];
const state = { ids: NONE };
const listeners = new Set<() => void>();

function setHighlight(ids: readonly string[]): void {
  state.ids = ids.length === 0 ? NONE : [...ids];
  for (const listener of listeners) {
    listener();
  }
}

function clearHighlight(): void {
  if (state.ids !== NONE) {
    setHighlight(NONE);
  }
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function highlighted(): readonly string[] {
  return state.ids;
}

function useHighlight(): readonly string[] {
  return useSyncExternalStore(subscribe, highlighted, highlighted);
}

export { clearHighlight, highlighted, setHighlight, useHighlight };
