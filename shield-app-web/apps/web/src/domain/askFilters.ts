import type { EventKind, Severity } from "@shield/api-client";

import type { AskAction } from "./askTurn.ts";
import type { EventQuery } from "./filters.ts";
import { EVENT_KINDS, WINDOWS } from "./filters.ts";
import type { EventType } from "./taxonomy.ts";
import { HAZARD_TYPES } from "./taxonomy.ts";

/** The windows a `filters.set` names, in `WINDOWS` order (docs/agent.md "Client actions"). */
const WINDOW_WORDS = ["1h", "6h", "24h", "7d"] as const;
const SEVERITIES: readonly Severity[] = ["minor", "moderate", "severe", "extreme"];

/** The listed values the client knows, in its own order; undefined for a field that wasn't a list. */
function known<Value extends string>(value: unknown, allowed: readonly Value[]): ReadonlySet<Value> | undefined {
  if (!Array.isArray(value)) {
    return undefined;
  }
  const listed = new Set(value.filter((each): each is string => typeof each === "string"));
  return new Set(allowed.filter((each) => listed.has(each)));
}

/** A field the action left as it is, or named something this client doesn't have: keep the current value. */
function nonEmpty<Value>(chosen: ReadonlySet<Value> | undefined, current: ReadonlySet<Value>): ReadonlySet<Value> {
  return chosen === undefined || chosen.size === 0 ? current : chosen;
}

function oneOf<Value extends string>(value: unknown, allowed: readonly Value[]): Value | undefined {
  return allowed.find((each) => each === value);
}

function windowOf(value: unknown, current: number | undefined): number | undefined {
  const words: readonly unknown[] = WINDOW_WORDS;
  const index = words.indexOf(value);
  return index === -1 ? current : WINDOWS[index];
}

function sameSet<Value>(one: ReadonlySet<Value>, other: ReadonlySet<Value>): boolean {
  return one.size === other.size && [...one].every((each) => other.has(each));
}

function sameQuery(one: EventQuery, other: EventQuery): boolean {
  return (
    sameSet(one.types, other.types) &&
    sameSet(one.kinds, other.kinds) &&
    one.minimumSeverity === other.minimumSeverity &&
    one.includeResolved === other.includeResolved &&
    one.windowSeconds === other.windowSeconds
  );
}

/**
 * The filters after an answer's `filters.set`: each field it names replaces the current one, and a
 * null or missing field keeps it. Only hazard types count (conflicts are a layer the user opts into,
 * ADR 27), and satellite heat is the heat layer, not a kind. An empty list keeps the current one, so
 * the map never ends up showing nothing. Undefined when nothing would change.
 */
function filtersAfter(query: EventQuery, action: AskAction): EventQuery | undefined {
  const types: ReadonlySet<EventType> = nonEmpty(known(action["types"], HAZARD_TYPES), query.types);
  const kinds: ReadonlySet<EventKind> = nonEmpty(known(action["kinds"], EVENT_KINDS), query.kinds);
  const resolved = action["includeResolved"];
  const next: EventQuery = {
    ...query,
    types,
    kinds,
    minimumSeverity: oneOf(action["minimumSeverity"], SEVERITIES) ?? query.minimumSeverity,
    windowSeconds: windowOf(action["window"], query.windowSeconds),
    includeResolved: typeof resolved === "boolean" ? resolved : query.includeResolved,
  };
  return sameQuery(next, query) ? undefined : next;
}

export { filtersAfter, sameQuery, WINDOW_WORDS };
