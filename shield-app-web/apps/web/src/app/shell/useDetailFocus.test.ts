import { afterEach, describe, expect, it } from "vite-plus/test";

import { frontReturn } from "./useDetailFocus.ts";

/** A button in the page, as the map's chrome draws it. */
function button(label: string): HTMLButtonElement {
  const element = document.createElement("button");
  element.setAttribute("aria-label", label);
  document.body.append(element);
  return element;
}

describe(frontReturn, () => {
  afterEach(() => {
    document.body.replaceChildren();
  });

  it("at peek, with no headline and the layers menu shut, hands focus to the Layers button", () => {
    const layers = button("Layers");
    expect(frontReturn()).toBe(layers);
  });

  it("prefers the layer's own switch while the layers menu is open", () => {
    button("Layers");
    const toggle = button("Front line changes (Ukraine)");
    expect(frontReturn()).toBe(toggle);
  });
});
