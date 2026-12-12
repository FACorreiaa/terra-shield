import { describe, expect, it } from "vite-plus/test";

import { emptyAnswerWords, errorWords, toolWords } from "./askWords.ts";

describe(errorWords, () => {
  it("gives a turn limit's wait in words", () => {
    expect(errorWords("turn_limit", 30)).toBe(
      "This network has asked as many questions as it can for now. Try again in a minute.",
    );
    expect(errorWords("turn_limit", 720)).toMatch(/in 12 minutes\.$/u);
    expect(errorWords("turn_limit", 7200)).toMatch(/in 2 hours\.$/u);
    expect(errorWords("turn_limit")).toMatch(/Try again later\.$/u);
  });

  it("reads an unknown code generically", () => {
    expect(errorWords("internal")).toBe("Something went wrong answering this. Try again.");
    expect(errorWords("something_new")).toBe("Something went wrong answering this. Try again.");
  });
});

describe(toolWords, () => {
  it("names known lookups, never fire for heat detections", () => {
    expect(toolWords("heat_detections")).toBe("Looking up satellite heat detections…");
    expect(toolWords("a_new_tool")).toBe("Looking things up…");
    expect(toolWords(undefined)).toBe("Thinking…");
  });
});

describe(emptyAnswerWords, () => {
  it("calls a map move done", () => {
    expect(emptyAnswerWords(true)).toBe("Map moved.");
  });
});
