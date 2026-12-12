import type { AskTurn } from "./askTurn.ts";

/**
 * Ask's words (ADR 40, docs/agent.md): what a lookup is doing, and why a turn ended without an answer.
 * New copy, recorded in VIEWS.md for the owner's verdict.
 */

const TOOL_WORDS: Readonly<Record<string, string>> = {
  search_events: "Looking up events…",
  get_event: "Reading an event…",
  list_countries: "Looking up countries…",
  country_summary: "Looking up a country…",
  what_changed: "Checking what changed…",
  heat_detections: "Looking up satellite heat detections…",
  aircraft_in_view: "Looking up flights…",
  military_bases: "Looking up places…",
  historic_sites: "Looking up places…",
  data_sources: "Checking the sources…",
};

/** The line under a running answer while a lookup runs; any tool the server adds later reads generically. */
function toolWords(name: string | undefined): string {
  if (name === undefined) {
    return "Thinking…";
  }
  return TOOL_WORDS[name] ?? "Looking things up…";
}

const ERROR_WORDS: Readonly<Record<string, string>> = {
  // From the stream.
  unavailable: "Ask couldn’t reach a model just now. Try again in a moment.",
  steps: "That question needed too many lookups. Try asking something narrower.",
  timeout: "That took too long to answer. Try again, or ask something narrower.",
  // Before it.
  agent_resting: "Ask is resting until 00:00 UTC: today’s budget is spent.",
  turn_running: "Another question from this network is still being answered. Try again when it ends.",
  conversation_busy: "This conversation is still answering. Try again when it ends.",
  provider_off: "That model is no longer on. Start a new conversation.",
  offline: "You’re offline.",
  unreachable: "Shield’s server isn’t responding.",
};

const SECONDS_PER_MINUTE = 60;
const MINUTES_PER_HOUR = 60;

/** "in 12 minutes", "in 2 hours", from a `Retry-After` in seconds. */
function retryWords(seconds: number): string {
  const minutes = Math.max(1, Math.ceil(seconds / SECONDS_PER_MINUTE));
  if (minutes < MINUTES_PER_HOUR) {
    return minutes === 1 ? "in a minute" : `in ${minutes} minutes`;
  }
  const hours = Math.round(minutes / MINUTES_PER_HOUR);
  return hours === 1 ? "in an hour" : `in ${hours} hours`;
}

/** Why the turn has no answer, for people. `retryAfter` is the seconds a turn limit gave. */
function errorWords(code: string, retryAfter?: number): string {
  if (code === "turn_limit") {
    const when = retryAfter === undefined ? "later" : retryWords(retryAfter);
    return `This network has asked as many questions as it can for now. Try again ${when}.`;
  }
  return ERROR_WORDS[code] ?? "Something went wrong answering this. Try again.";
}

/** An answer that is only an action ("Zoom to Lisbon", "Show heat") is done, not empty. */
function emptyAnswerWords(turn: Pick<AskTurn, "moved" | "changed" | "filters">): string {
  if (turn.moved) {
    return "Map moved.";
  }
  return turn.changed || turn.filters !== undefined ? "Map updated." : "No answer this time. Try asking another way.";
}

export { emptyAnswerWords, errorWords, toolWords };
