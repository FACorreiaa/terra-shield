import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { StoreBadges } from "./StoreBadges.tsx";

const NONE = {};
const APPLE_ONLY = { appStore: "https://apps.apple.com/app/id6848247139" };

describe(StoreBadges, () => {
  afterEach(cleanup);

  it("shows a store without a listing as coming soon, not as a link", () => {
    expect.hasAssertions();
    render(<StoreBadges listings={NONE} />);
    expect(screen.queryAllByRole("link")).toHaveLength(0);
    expect(screen.getAllByRole("listitem").map((item) => item.textContent)).toStrictEqual([
      "App Store: Coming soon",
      "Google Play: Coming soon",
    ]);
  });

  it("links a store once it has a listing, and leaves the other as it was", () => {
    expect.hasAssertions();
    render(<StoreBadges listings={APPLE_ONLY} />);
    const link = screen.getByRole("link", { name: "Download Evenwatch on the App Store" });
    expect(link.getAttribute("href")).toBe(APPLE_ONLY.appStore);
    expect(screen.getAllByRole("listitem").map((item) => item.textContent)).toStrictEqual([
      "",
      "Google Play: Coming soon",
    ]);
  });
});
