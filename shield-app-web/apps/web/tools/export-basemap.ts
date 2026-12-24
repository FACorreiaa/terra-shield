/**
 * Writes the basemap style as JSON for the Android app, which draws the same map with MapLibre
 * Native (ADR 45). Run in `shield-app-web/apps/web`:
 *
 *   vpx ./tools/export-basemap.ts <out.json>           write
 *   vpx ./tools/export-basemap.ts <out.json> --check   write nothing; exit 1 if it is stale
 */
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { argv, exit, stderr } from "node:process";

import { basemapStyle } from "@/features/map/basemapStyle.ts";

const ARGUMENTS_START = 2;
const INDENT = 2;

const [out, flag] = argv.slice(ARGUMENTS_START);
if (out === undefined) {
  stderr.write("usage: export-basemap.ts <out.json> [--check]\n");
  exit(1);
}

// MapLibre Native has no globe or sky in its stable releases.
const { projection: _projection, sky: _sky, ...style } = basemapStyle("mercator");
const json = `${JSON.stringify(style, undefined, INDENT)}\n`;

if (flag === "--check") {
  const current = existsSync(out) ? readFileSync(out, "utf8") : "";
  if (current !== json) {
    stderr.write(`${out} is stale: run export-basemap.ts without --check\n`);
    exit(1);
  }
} else {
  writeFileSync(out, json);
}
