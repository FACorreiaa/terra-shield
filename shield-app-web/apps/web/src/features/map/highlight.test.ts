import { describe, expect, it } from "vite-plus/test";

import { clearHighlight, highlighted, setHighlight } from "./highlight.ts";

describe(setHighlight, () => {
  it("keeps its own copy of the ids until cleared", () => {
    expect.hasAssertions();
    const ids = ["a", "b"];
    setHighlight(ids);
    ids.push("c");
    expect(highlighted()).toStrictEqual(["a", "b"]);
    clearHighlight();
    expect(highlighted()).toStrictEqual([]);
  });

  it("returns the same empty list while nothing is ringed, so subscribers don't re-render", () => {
    expect.hasAssertions();
    clearHighlight();
    const before = highlighted();
    setHighlight([]);
    expect(highlighted()).toBe(before);
  });
});
