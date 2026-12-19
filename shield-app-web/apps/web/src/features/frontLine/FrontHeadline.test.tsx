import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { fixtureBody } from "@/domain/frontLine.fixture.ts";

import { FrontHeadline } from "./FrontHeadline.tsx";
import { frontValue, weekOf } from "./frontLine.fixture.ts";
import type { FrontLine } from "./frontLineContext.ts";
import { FrontLineContext } from "./frontLineContext.ts";

const NEWEST = 2;

function Headline({
  value,
  onOpen = vi.fn<(date: string) => void>(),
}: {
  value: FrontLine;
  onOpen?: (date: string) => void;
}): ReactElement {
  return (
    <FrontLineContext value={value}>
      <FrontHeadline onOpen={onOpen} />
    </FrontLineContext>
  );
}

/** An `onOpen` that writes down each press. */
function recorder(): { opened: string[]; onOpen: (date: string) => void } {
  const opened: string[] = [];
  return {
    opened,
    onOpen: (date) => {
      opened.push(date);
    },
  };
}

function off(): FrontLine {
  return { ...frontValue(weekOf(fixtureBody), NEWEST), shown: false };
}

describe(FrontHeadline, () => {
  afterEach(cleanup);

  it("shows title and detail for the chosen day", () => {
    render(<Headline value={frontValue(weekOf(fixtureBody), NEWEST)} />);
    const button = screen.getByRole("button", { name: /changed hands/u });
    expect(button.textContent).toContain("2 places changed hands");
    expect(button.textContent).toContain("1 to Russia · 1 to Ukraine · as of 15 Dec, VIINA");
  });

  it("says no place changed hands on a quiet day", () => {
    render(<Headline value={frontValue(weekOf(fixtureBody), 0)} />);
    expect(screen.getByRole("button").textContent).toBe("No places changed hands · as of 13 Dec, VIINA");
  });

  it("no days: renders nothing", () => {
    const { container } = render(<Headline value={frontValue(weekOf(fixtureBody), undefined)} />);
    expect(container.childElementCount).toBe(0);
  });

  it("is not there while the layer is off", () => {
    const { container } = render(<Headline value={off()} />);
    expect(container.childElementCount).toBe(0);
  });

  it("press opens the chosen day's detail", () => {
    const { opened, onOpen } = recorder();
    render(<Headline value={frontValue(weekOf(fixtureBody), NEWEST)} onOpen={onOpen} />);
    fireEvent.click(screen.getByRole("button"));
    expect(opened).toStrictEqual(["2026-12-15"]);
  });
});
