import type { AskTurn } from "./askTurn.ts";

/**
 * Ask's words (ADR 40, docs/agent.md), word for word as the Apple app says them (AskPanel.swift,
 * Ask.swift): what a lookup is doing, and why a turn ended without an answer.
 */

const TOOL_WORDS: Readonly<Record<string, string>> = {
  search_events: "Looking up events…",
  get_event: "Reading the event…",
  country_summary: "Looking at the country…",
  list_countries: "Looking up countries…",
  what_changed: "Checking what changed…",
  heat_detections: "Looking up heat detections…",
  aircraft_in_view: "Looking up flights…",
  military_bases: "Looking up military bases…",
  historic_sites: "Looking up historic sites…",
  data_sources: "Checking the sources…",
};

/** The line under a running answer: the lookup running, or the writing between lookups. */
function toolWords(name: string | undefined): string {
  if (name === undefined) {
    return "Writing…";
  }
  return TOOL_WORDS[name] ?? "Looking it up…";
}

const ERROR_WORDS: Readonly<Record<string, string>> = {
  // The stream ended without `done` or `error`.
  cut_off: "The answer was cut off. Ask again.",
  // Refused before the stream (docs/agent.md "Errors before the stream").
  agent_off: "Ask is off right now.",
  agent_resting: "Ask is resting until midnight UTC.",
  turn_running: "Another answer is still being written. Wait for it, or stop it.",
  conversation_busy: "Another answer is still being written. Wait for it, or stop it.",
  provider_off: "That assistant isn’t available now. Start a new conversation.",
  // The request never reached the server.
  offline: "You’re offline.",
  unreachable: "Ask can’t be reached right now.",
};

const SECONDS_PER_MINUTE = 60;
const MINUTES_PER_HOUR = 60;
const TWO_MINUTES = 2;
/** A Retry-After past a week is read as a week. */
const LONGEST_WAIT = 604_800;

/** "in 12 minutes", "in 2 hours", from a `Retry-After` in seconds (Ask.swift `later`). */
function retryWords(seconds: number): string {
  const minutes = Math.ceil(Math.min(seconds, LONGEST_WAIT) / SECONDS_PER_MINUTE);
  if (minutes < TWO_MINUTES) {
    return "in a minute";
  }
  if (minutes < MINUTES_PER_HOUR) {
    return `in ${minutes} minutes`;
  }
  const hours = Math.ceil(minutes / MINUTES_PER_HOUR);
  return hours === 1 ? "in an hour" : `in ${hours} hours`;
}

/**
 * Why the turn has no answer, for people. A stream `error` says it in the server's own words
 * (`message`); a refusal or a failed request in the app's. `retryAfter` is the seconds a turn limit gave.
 */
function errorWords(turn: Pick<AskTurn, "error" | "message" | "retryAfter">): string {
  const { error = "", message, retryAfter } = turn;
  if (message !== undefined && message.trim() !== "") {
    return message;
  }
  if (error === "turn_limit") {
    const when = retryAfter === undefined ? "later" : retryWords(retryAfter);
    return `You’ve asked a lot recently. Try again ${when}.`;
  }
  return ERROR_WORDS[error] ?? "Ask couldn’t take that question. Try again.";
}

/** An answer that is only an action ("Zoom to Lisbon", "Show heat") is done, not empty. */
function emptyAnswerWords(turn: Pick<AskTurn, "moved" | "changed" | "filters">): string {
  if (turn.moved) {
    return "Map moved";
  }
  return turn.changed || turn.filters !== undefined ? "Map updated" : "No answer this time. Try asking another way.";
}

/**
 * What a screen reader hears once a turn ends, said once and never word by word: the answer, or why
 * there is none, or "Stopped". Undefined while it runs.
 */
function spokenEnding(turn: AskTurn): string | undefined {
  if (turn.status === "running") {
    return undefined;
  }
  if (turn.status === "stopped") {
    return "Stopped";
  }
  if (turn.status === "error") {
    return errorWords(turn);
  }
  return turn.answer.trim() === "" ? emptyAnswerWords(turn) : turn.answer;
}

export { emptyAnswerWords, errorWords, spokenEnding, toolWords };
