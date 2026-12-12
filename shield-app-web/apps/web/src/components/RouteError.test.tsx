import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { RouteError } from "./RouteError.tsx";

const resets: string[] = [];

function reset(): void {
  resets.push("reset");
}

describe(RouteError, () => {
  afterEach(cleanup);

  it("says what failed without the raw error, and offers a retry and the map", () => {
    expect.hasAssertions();
    render(<RouteError reset={reset} />);
    expect(screen.getByRole("alert").textContent).not.toMatch(/!/u);
    expect(screen.getByRole("link", { name: "Open the live map" }).getAttribute("href")).toBe("/map");
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(resets).toStrictEqual(["reset"]);
  });
});
