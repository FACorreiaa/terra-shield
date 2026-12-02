import { execSync } from "node:child_process";
import { fileURLToPath } from "node:url";

import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite-plus";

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

export default defineConfig({
  // The router plugin must run before React's so generated routes are transformed too.
  plugins: [tanstackRouter({ target: "react", autoCodeSplitting: true }), react(), tailwindcss()],
  resolve: {
    alias: { "@": fileURLToPath(new URL("src", import.meta.url)) },
  },
  // Same-origin `/v1` in dev, like production behind Caddy: no CORS, no API URL in the bundle.
  // MapLibre 6 runs its worker as an ES module (src/features/map/maplibreWorker.ts).
  worker: { format: "es" },
  // MapLibre alone is ~1.2 MB raw (~350 KB gzip) and loads only on the map routes; the landing
  // page stays far under its budget. Anything bigger than MapLibre still warns.
  build: { chunkSizeWarningLimit: 1300 },
  server: { proxy: { "/v1": apiTarget } },
  preview: { proxy: { "/v1": apiTarget } },
  test: {
    name: "web",
    environment: "happy-dom",
    include: ["src/**/*.test.{ts,tsx}"],
  },
});
