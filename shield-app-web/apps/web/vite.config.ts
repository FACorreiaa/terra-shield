import { execSync } from "node:child_process";
import { fileURLToPath } from "node:url";

import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite-plus";

import { apiOrigin, hostingHeaders, securityHeaders } from "./hosting/headers.ts";

const apiTarget = process.env["SHIELD_API_URL"] ?? "http://localhost:8080";
/** A short commit, as `git rev-parse --short` gives it. */
const SHORT_SHA = 7;

/** The commit being built, for Settings' "Build …": CI's, else the checkout's, else none. */
function buildId(): string | undefined {
  const sha = process.env["GITHUB_SHA"];
  if (sha !== undefined && sha !== "") {
    return sha.slice(0, SHORT_SHA);
  }
  try {
    return execSync(`git rev-parse --short=${String(SHORT_SHA)} HEAD`, { stdio: ["ignore", "pipe", "ignore"] })
      .toString()
      .trim();
  } catch {
    return undefined;
  }
}

// Only a real id: assigning undefined to `process.env` would store the word "undefined".
const built = process.env["VITE_BUILD"] ?? buildId();
if (built !== undefined) {
  process.env["VITE_BUILD"] = built;
}

/** Set only for a deployed build (web-deploy.yml); the app reads it in src/lib/api/base.ts. */
const api = apiOrigin(process.env["VITE_API_BASE_URL"]);

export default defineConfig({
  // The router plugin must run before React's so generated routes are transformed too.
  plugins: [tanstackRouter({ target: "react", autoCodeSplitting: true }), react(), tailwindcss(), hostingHeaders(api)],
  resolve: {
    alias: { "@": fileURLToPath(new URL("src", import.meta.url)) },
  },
  // MapLibre 6 runs its worker as an ES module (src/features/map/maplibreWorker.ts).
  worker: { format: "es" },
  // MapLibre alone is ~1.2 MB raw (~350 KB gzip) and loads only on the map routes; the landing
  // page stays far under its budget. Anything bigger than MapLibre still warns.
  build: { chunkSizeWarningLimit: 1300 },
  // `/v1` is same-origin in dev and preview: no CORS, no API URL in the bundle.
  server: { proxy: { "/v1": apiTarget } },
  // With the hosted site's headers, so the e2e suite runs under its Content-Security-Policy.
  preview: { proxy: { "/v1": apiTarget }, headers: securityHeaders(api) },
  test: {
    name: "web",
    environment: "happy-dom",
    include: ["{src,hosting}/**/*.test.{ts,tsx}"],
    // Not UTC, so a time shown on the device's clock cannot pass by matching UTC: half an hour
    // off (no whole-hour shortcut), with summer time.
    env: { TZ: "America/St_Johns" },
  },
});
