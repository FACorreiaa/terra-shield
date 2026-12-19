import type { FeatureCollection } from "geojson";

import type { FrontWeek } from "@/domain/frontLine.ts";
import { parseFrontWeek } from "@/domain/frontLine.ts";
import { apiUrl } from "@/lib/api/base.ts";

/**
 * The week's answer. One constant, so the path the backend settles on is a one-line change; read
 * with `fetch` until the endpoint is in the OpenAPI file and the typed client.
 */
const FRONT_PATH = "/v1/front-line";

class FrontLineError extends Error {
  public override readonly name = "FrontLineError";
}

const NOT_FOUND = 404;
/** The server answers 404 with this code until its first load of VIINA: not yet, rather than failed. */
const UNAVAILABLE = "front_line_unavailable";

async function unavailable(response: Response): Promise<boolean> {
  if (response.status !== NOT_FOUND) {
    return false;
  }
  const body: unknown = await response.json().catch(() => undefined);
  return typeof body === "object" && body !== null && "code" in body && body.code === UNAVAILABLE;
}

/** The week, or null while the server has not loaded VIINA yet. */
async function fetchFrontWeek(signal: AbortSignal): Promise<FrontWeek | null> {
  const response = await fetch(apiUrl(FRONT_PATH), { signal });
  if (await unavailable(response)) {
    // TanStack Query keeps no `undefined` result; null is "nothing yet".
    // oxlint-disable-next-line unicorn/no-null
    return null;
  }
  if (!response.ok) {
    throw new FrontLineError(`The front line answered ${response.status}`);
  }
  const week = parseFrontWeek(await response.json());
  if (week === undefined) {
    throw new FrontLineError("The front line answer isn't in the agreed shape");
  }
  return week;
}

function isApiPath(path: string): path is `/v1/${string}` {
  return path.startsWith("/v1/");
}

function isFeatureCollection(body: unknown): body is FeatureCollection {
  return (
    typeof body === "object" &&
    body !== null &&
    "type" in body &&
    body.type === "FeatureCollection" &&
    "features" in body &&
    Array.isArray(body.features)
  );
}

/** The places' shapes, from the content-addressed path the week names: fetched once per address. */
async function fetchShapes(path: string, signal: AbortSignal): Promise<FeatureCollection> {
  if (!isApiPath(path)) {
    throw new FrontLineError("The shapes address isn't on our API");
  }
  const response = await fetch(apiUrl(path), { signal });
  if (!response.ok) {
    throw new FrontLineError(`The front line shapes answered ${response.status}`);
  }
  const body: unknown = await response.json();
  if (!isFeatureCollection(body)) {
    throw new FrontLineError("The front line shapes aren't a feature collection");
  }
  return body;
}

export { FRONT_PATH, fetchFrontWeek, fetchShapes };
