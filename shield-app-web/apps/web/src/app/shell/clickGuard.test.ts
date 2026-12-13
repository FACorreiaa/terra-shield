import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { dropOwedClick } from "./clickGuard.ts";

/** A button on the page that counts the clicks reaching it. */
function target(): { button: HTMLButtonElement; clicked: () => number } {
  const button = document.createElement("button");
  document.body.append(button);
  const onClick = vi.fn<() => void>();
  button.addEventListener("click", onClick);
  return { button, clicked: () => onClick.mock.calls.length };
}

function click(detail: number): MouseEvent {
  return new MouseEvent("click", { bubbles: true, cancelable: true, detail });
}

describe(dropOwedClick, () => {
  afterEach(() => {
    document.body.replaceChildren();
    // A guard that met no click is still armed; the next press ends it.
    globalThis.dispatchEvent(new Event("pointerdown"));
    vi.restoreAllMocks();
  });

  it("drops the press's own click, and only that one", () => {
    expect.hasAssertions();
    const { button, clicked } = target();
    dropOwedClick(globalThis.window);
    const owed = click(1);
    button.dispatchEvent(owed);
    expect(clicked()).toBe(0);
    expect(owed.defaultPrevented).toBe(true);
    button.dispatchEvent(click(1));
    expect(clicked()).toBe(1);
  });

  it("lets the next press click", () => {
    expect.hasAssertions();
    const { button, clicked } = target();
    dropOwedClick(globalThis.window);
    button.dispatchEvent(new Event("pointerdown", { bubbles: true }));
    button.dispatchEvent(click(1));
    expect(clicked()).toBe(1);
  });

  it("lets the keyboard click", () => {
    expect.hasAssertions();
    const { button, clicked } = target();
    dropOwedClick(globalThis.window);
    button.dispatchEvent(click(0));
    expect(clicked()).toBe(1);
  });

  it("lets a click through once the press is long over", () => {
    expect.hasAssertions();
    const clock = vi.spyOn(performance, "now").mockReturnValue(0);
    const { button, clicked } = target();
    dropOwedClick(globalThis.window);
    clock.mockReturnValue(1000);
    button.dispatchEvent(click(1));
    expect(clicked()).toBe(1);
  });
});
