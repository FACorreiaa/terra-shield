import { describe, expect, it } from "vite-plus/test";

import { startTurn } from "./askTurn.ts";
import { emptyAnswerWords, errorWords, spokenEnding, toolWords } from "./askWords.ts";
import { DEFAULT_QUERY } from "./filters.ts";

function limit(retryAfter?: number): string {
  return errorWords({ error: "turn_limit", message: undefined, retryAfter });
}

describe(errorWords, () => {
  it("gives a turn limit's wait in words, as the Apple app does", () => {
    expect(limit(30)).toBe("You’ve asked a lot recently. Try again in a minute.");
    expect(limit(720)).toBe("You’ve asked a lot recently. Try again in 12 minutes.");
    expect(limit(5400)).toBe("You’ve asked a lot recently. Try again in 2 hours.");
    expect(limit()).toBe("You’ve asked a lot recently. Try again later.");
  });

  it("says a stream error in the server's own words, and the rest in the app's", () => {
    expect(errorWords({ error: "steps", message: "Too many lookups for one answer.", retryAfter: undefined })).toBe(
      "Too many lookups for one answer.",
    );
    expect(errorWords({ error: "cut_off", message: undefined, retryAfter: undefined })).toBe(
      "The answer was cut off. Ask again.",
    );
    expect(errorWords({ error: "something_new", message: " ", retryAfter: undefined })).toBe(
      "Ask couldn’t take that question. Try again.",
    );
  });
});

describe(toolWords, () => {
  it("names known lookups, never fire for heat detections", () => {
    expect(toolWords("heat_detections")).toBe("Looking up heat detections…");
    expect(toolWords("a_new_tool")).toBe("Looking it up…");
    expect(toolWords(undefined)).toBe("Writing…");
  });
});

describe(emptyAnswerWords, () => {
  const none = { moved: false, changed: false, filters: undefined };

  it("calls a map move done, and a layer or filter change an update", () => {
    expect(emptyAnswerWords({ ...none, moved: true })).toBe("Map moved");
    expect(emptyAnswerWords({ ...none, changed: true })).toBe("Map updated");
    expect(emptyAnswerWords({ ...none, filters: { before: DEFAULT_QUERY, after: DEFAULT_QUERY } })).toBe("Map updated");
    expect(emptyAnswerWords(none)).toBe("No answer this time. Try asking another way.");
  });
});

describe(spokenEnding, () => {
  const base = startTurn(1, "Q");

  it("says how every ending turned out, once it has ended", () => {
    expect(spokenEnding(base)).toBeUndefined();
    expect(spokenEnding({ ...base, status: "done", answer: "One quake." })).toBe("One quake.");
    expect(spokenEnding({ ...base, status: "done", moved: true })).toBe("Map moved");
    expect(spokenEnding({ ...base, status: "stopped" })).toBe("Stopped");
    expect(spokenEnding({ ...base, status: "error", error: "cut_off" })).toBe("The answer was cut off. Ask again.");
  });
});
