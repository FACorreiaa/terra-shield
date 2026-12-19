import type { FeatureCollection } from "geojson";
import { describe, expect, it } from "vite-plus/test";

import { alphaTokens, colorTokens } from "@/design/tokens.gen.ts";
import { fixtureBody } from "@/domain/frontLine.fixture.ts";
import type { FrontWeek } from "@/domain/frontLine.ts";
import { parseFrontWeek } from "@/domain/frontLine.ts";

import {
  addFrontLayers,
  drawFront,
  showDay,
  FRONT_BORDER,
  FRONT_CLICK_LAYERS,
  FRONT_CONTESTED,
  FRONT_HELD,
  FRONT_TO_RUSSIA,
  FRONT_TO_RUSSIA_LINE,
  FRONT_TO_UKRAINE,
  FRONT_TO_UKRAINE_LINE,
  frontFeatures,
  frontFilters,
  frontLayers,
  hatchImage,
} from "./frontLayer.ts";

function weekOf(body: unknown): FrontWeek {
  const parsed = parseFrontWeek(body);
  if (parsed === undefined) {
    throw new Error("fixture didn't parse");
  }
  return parsed;
}

function week(): FrontWeek {
  return weekOf(fixtureBody);
}

function square(id: number | string, name: string): FeatureCollection["features"][number] {
  return {
    type: "Feature",
    id,
    properties: { name },
    geometry: {
      type: "Polygon",
      coordinates: [
        [
          [37, 48],
          [37.1, 48],
          [37.1, 48.1],
          [37, 48],
        ],
      ],
    },
  };
}

const SHAPES: FeatureCollection = {
  type: "FeatureCollection",
  features: [
    square(703_448, "A"),
    square(704_508, "B"),
    square(709_717, "C"),
    // In the shapes file but neither held nor changed this week: not drawn.
    square(1_111_111, "D"),
    // Not a GeoNames id: not drawn.
    square("x", "E"),
  ],
};

describe(frontFeatures, () => {
  it("joins each shape to its week of holds and changes", () => {
    const features = frontFeatures(week(), SHAPES).features.map((feature) => feature.properties);
    expect(features).toStrictEqual([
      { id: 703_448, name: "A", held: "UCR", changed: "--R" },
      { id: 704_508, name: "B", held: "RRU", changed: "--U" },
      { id: 709_717, name: "C", held: "RRR", changed: "---" },
    ]);
  });

  it("keeps a place that moved to Ukraine on the first day even though it is not in holds", () => {
    const body = { ...fixtureBody, days: [{ ...fixtureBody.days[2], toRussia: [] }], holds: {} };
    const features = frontFeatures(weekOf(body), SHAPES).features.map((feature) => feature.properties);
    expect(features).toStrictEqual([{ id: 704_508, name: "B", held: "U", changed: "U" }]);
  });
});

describe(frontFilters, () => {
  it("reads character d of the hold and change codes", () => {
    const filters = frontFilters(2);
    expect(filters[FRONT_HELD]).toStrictEqual(["==", ["slice", ["get", "held"], 2, 3], "R"]);
    expect(filters[FRONT_CONTESTED]).toStrictEqual(["==", ["slice", ["get", "held"], 2, 3], "C"]);
    expect(filters[FRONT_TO_RUSSIA]).toStrictEqual(["==", ["slice", ["get", "changed"], 2, 3], "R"]);
    expect(filters[FRONT_TO_UKRAINE_LINE]).toStrictEqual(["==", ["slice", ["get", "changed"], 2, 3], "U"]);
  });

  it("draws a border only where a place is held, contested or changed that day", () => {
    expect(frontFilters(0)[FRONT_BORDER]).toStrictEqual([
      "any",
      ["!=", ["slice", ["get", "held"], 0, 1], "U"],
      ["!=", ["slice", ["get", "changed"], 0, 1], "-"],
    ]);
  });

  it("has a filter for every layer", () => {
    expect(Object.keys(frontFilters(0)).toSorted()).toStrictEqual(
      frontLayers()
        .map((layer) => layer.id)
        .toSorted(),
    );
  });
});

describe(frontLayers, () => {
  it("stacks held, contested, the changes, the borders, then the change outlines", () => {
    expect(frontLayers().map((layer) => layer.id)).toStrictEqual([
      FRONT_HELD,
      FRONT_CONTESTED,
      FRONT_TO_RUSSIA,
      FRONT_TO_UKRAINE,
      FRONT_BORDER,
      FRONT_TO_RUSSIA_LINE,
      FRONT_TO_UKRAINE_LINE,
    ]);
  });

  it("takes every colour and opacity from the tokens", () => {
    const paint = JSON.stringify(frontLayers());
    const tokens = new Set<string>([
      colorTokens["front-held"],
      colorTokens["front-to-russia"],
      colorTokens["front-to-ukraine"],
      colorTokens["front-border"],
    ]);
    const hexes = Array.from(paint.matchAll(/#[0-9a-f]{3,8}/giu), (found) => found[0]);
    expect(hexes.filter((hex) => !tokens.has(hex))).toStrictEqual([]);
    expect(paint).toContain(String(alphaTokens.frontHeld));
    expect(paint).toContain(String(alphaTokens.frontChanged));
  });

  it("lets a press land only on a changed place", () => {
    expect(FRONT_CLICK_LAYERS).toStrictEqual([FRONT_TO_RUSSIA, FRONT_TO_UKRAINE]);
  });
});

describe(hatchImage, () => {
  it("draws stripes in the contested token and leaves the rest clear", () => {
    const image = hatchImage(colorTokens["front-contested"], 1);
    expect(image.width).toBe(8);
    expect(image.height).toBe(8);
    expect(image.data).toHaveLength(8 * 8 * 4);
    // (0,0) is on a stripe: the token's red, green, blue (#C4CEDC), and the hatch's opacity.
    expect([...image.data.subarray(0, 4)]).toStrictEqual([196, 206, 220, Math.round(255 * alphaTokens.frontContested)]);
    // (4,0) is between stripes.
    expect(image.data[4 * 4 + 3]).toBe(0);
  });

  it("scales with the screen", () => {
    expect(hatchImage(colorTokens["front-contested"], 2).width).toBe(16);
  });
});

type Canvas = Parameters<typeof drawFront>[0];

interface FakeMap extends Canvas {
  added: [string, string | undefined][];
  images: string[];
  filters: Map<string, unknown>;
  data: FeatureCollection[];
}

/** A map with the given layers already on it, recording what the layer does to it. */
function fakeMap(existing: readonly string[]): FakeMap {
  const added: [string, string | undefined][] = [];
  const images: string[] = [];
  const filters = new Map<string, unknown>();
  const data: FeatureCollection[] = [];
  const sources = new Set<string>();
  const layers = new Set<string>(existing);
  const present = {};
  return {
    added,
    images,
    filters,
    data,
    getSource: (id) => (sources.has(id) ? present : undefined),
    addSource: (id) => sources.add(id),
    hasImage: (id) => images.includes(id),
    addImage: (id) => images.push(id),
    getLayer: (id) => (layers.has(id) ? present : undefined),
    addLayer: (layer, before) => {
      layers.add(layer.id);
      return added.push([layer.id, before]);
    },
    setFilter: (id, filter) => filters.set(id, filter),
    setData: (collection) => data.push(collection),
  };
}

const PLACES: FeatureCollection = { type: "FeatureCollection", features: [square(709_717, "C")] };
const LAST_DAY = 2;

describe(addFrontLayers, () => {
  it("goes under a saved region and the hazards when they are already drawn", () => {
    const map = fakeMap(["region-fill", "area-fill", "events"]);
    addFrontLayers(map, 1);
    expect(new Set(map.added.map(([, before]) => before))).toStrictEqual(new Set(["region-fill"]));
  });

  it("goes under the hazards' first layer with no region", () => {
    const map = fakeMap(["area-fill", "events"]);
    addFrontLayers(map, 1);
    expect(map.added.map(([id]) => id)).toStrictEqual(frontLayers().map((layer) => layer.id));
    expect(new Set(map.added.map(([, before]) => before))).toStrictEqual(new Set(["area-fill"]));
  });

  it("is added once per style", () => {
    const map = fakeMap([]);
    addFrontLayers(map, 2);
    addFrontLayers(map, 2);
    expect(map.added).toHaveLength(frontLayers().length);
    expect(map.images).toHaveLength(1);
  });
});

describe(drawFront, () => {
  it("adds the layers, hands over the places, and shows the chosen day, not the first", () => {
    const map = fakeMap(["area-fill"]);
    drawFront(map, { places: PLACES, day: LAST_DAY, ratio: 1 });
    expect(map.added).toHaveLength(frontLayers().length);
    expect(map.data).toStrictEqual([PLACES]);
    expect(map.filters.get(FRONT_HELD)).toStrictEqual(frontFilters(LAST_DAY)[FRONT_HELD]);
    expect(map.filters.size).toBe(frontLayers().length);
  });

  it("empties the layer when there is nothing to draw, as when it is off", () => {
    const map = fakeMap([]);
    drawFront(map, { places: undefined, day: undefined, ratio: 1 });
    expect(map.data).toStrictEqual([{ type: "FeatureCollection", features: [] }]);
  });

  it("adds back a layer that is missing even though the source is there", () => {
    const map = fakeMap([]);
    drawFront(map, { places: PLACES, day: 0, ratio: 1 });
    const partial = fakeMap(
      frontLayers()
        .map((layer) => layer.id)
        .filter((id) => id !== FRONT_BORDER),
    );
    partial.addSource("front-line", { type: "geojson", data: PLACES });
    drawFront(partial, { places: PLACES, day: 0, ratio: 1 });
    expect(partial.added.map(([id]) => id)).toStrictEqual([FRONT_BORDER]);
  });
});

describe(showDay, () => {
  it("sets every layer's filter for the day and nothing else", () => {
    const map = fakeMap([]);
    drawFront(map, { places: PLACES, day: 0, ratio: 1 });
    showDay(map, 1);
    expect(Object.fromEntries(map.filters)).toStrictEqual(frontFilters(1));
    expect(map.data).toHaveLength(1);
  });
});
