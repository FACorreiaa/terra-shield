import { describe, expect, it } from "vite-plus/test";

import type { LiveMap } from "./liveMapContext.ts";
import { closeSelection, openSelection } from "./liveMapContext.ts";

const NONE: Pick<LiveMap, "selectedId" | "aircraftHex" | "frontDate"> = {
  selectedId: undefined,
  aircraftHex: undefined,
  frontDate: undefined,
};

/** A selection whose closers record what they were asked to close. */
function closers(open: Partial<typeof NONE>): {
  closed: string[];
  live: Parameters<typeof closeSelection>[0];
} {
  const closed: string[] = [];
  return {
    closed,
    live: {
      ...NONE,
      ...open,
      select: () => {
        closed.push("event");
      },
      selectAircraft: () => {
        closed.push("aircraft");
      },
      selectFront: () => {
        closed.push("front");
      },
    },
  };
}

describe(openSelection, () => {
  it("names a front line day, so the phone sheet lifts for it as for an event", () => {
    expect(openSelection({ ...NONE, frontDate: "2026-12-18" })).toBe("front 2026-12-18");
  });

  it("names an event or an aircraft by itself, and nothing when none is open", () => {
    expect(openSelection({ ...NONE, selectedId: "abc" })).toBe("abc");
    expect(openSelection({ ...NONE, aircraftHex: "4ca1d2" })).toBe("4ca1d2");
    expect(openSelection(NONE)).toBeUndefined();
  });
});

describe(closeSelection, () => {
  it("closes an open front line day (Esc), and says it did", () => {
    const { closed, live } = closers({ frontDate: "2026-12-18" });
    expect(closeSelection(live)).toBe(true);
    expect(closed).toStrictEqual(["front"]);
  });

  it("closes the event before anything else, and says when nothing was open", () => {
    const { closed, live } = closers({ selectedId: "abc", frontDate: "2026-12-18" });
    expect(closeSelection(live)).toBe(true);
    expect(closed).toStrictEqual(["event"]);
    expect(closeSelection(closers({}).live)).toBe(false);
  });
});
