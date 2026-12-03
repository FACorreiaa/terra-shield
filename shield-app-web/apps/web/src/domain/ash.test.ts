import { describe, expect, it } from "vite-plus/test";

import { ashHeadline } from "./ash.ts";

describe(ashHeadline, () => {
  it("counts the advisories in view", () => {
    expect(ashHeadline({ count: 1, failed: false })).toBe("Volcanic ash · 1 advisory in this view");
    expect(ashHeadline({ count: 2, failed: false })).toBe("Volcanic ash · 2 advisories in this view");
    expect(ashHeadline({ count: 0, failed: false })).toBe("Volcanic ash · none in this view");
  });

  it("says when it loads and when it failed", () => {
    expect(ashHeadline({ count: undefined, failed: false })).toBe("Volcanic ash · loading…");
    expect(ashHeadline({ count: 2, failed: true })).toBe("Volcanic ash didn’t load");
  });
});
