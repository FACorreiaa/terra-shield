import type { Plugin } from "vite-plus";

const TILE_HOST = "https://tiles.openfreemap.org";
const LOCAL_HOSTS: ReadonlySet<string> = new Set(["localhost", "127.0.0.1"]);

/**
 * The API's origin from `VITE_API_BASE_URL`, or undefined when it is unset (same-origin). A value that
 * isn't a bare https origin stops the build: a path or a trailing slash would break every request.
 */
function apiOrigin(value: string | undefined): string | undefined {
  if (value === undefined || value === "") {
    return undefined;
  }
  const url = new URL(value);
  const secure = url.protocol === "https:" || (url.protocol === "http:" && LOCAL_HOSTS.has(url.hostname));
  if (!secure || url.origin !== value) {
    throw new Error(`VITE_API_BASE_URL must be an https origin with no path, not "${value}"`);
  }
  return value;
}

/** What the page may load and from where: itself, the API and the base map's host, and nothing else. */
function contentSecurityPolicy(api: string | undefined): string {
  const connect = ["'self'", api, TILE_HOST].filter((source) => source !== undefined);
  return [
    "default-src 'none'",
    "script-src 'self'",
    // MapLibre runs its worker from its own chunk (src/features/map/maplibreWorker.ts).
    "worker-src 'self'",
    "style-src 'self'",
    "font-src 'self'",
    // Marker art is drawn from data URLs; MapLibre decodes images through blobs.
    "img-src 'self' data: blob:",
    `connect-src ${connect.join(" ")}`,
    "manifest-src 'self'",
    "base-uri 'none'",
    "form-action 'none'",
    "frame-ancestors 'none'",
  ].join("; ");
}

/** The headers every page and file is served with. */
function securityHeaders(api: string | undefined): Record<string, string> {
  return {
    "Content-Security-Policy": contentSecurityPolicy(api),
    "Permissions-Policy": "camera=(), geolocation=(), microphone=(), payment=(), usb=()",
    "Referrer-Policy": "strict-origin-when-cross-origin",
    "Strict-Transport-Security": "max-age=31536000",
    "X-Content-Type-Options": "nosniff",
  };
}

/**
 * Only the real address is indexed (owner, 2026-12-16): the projects' `pages.dev` addresses, the beta's
 * whole and each deployment's own, are the same site under another name.
 */
const NOT_INDEXED = ["https://:project.pages.dev/*", "https://:version.:project.pages.dev/*"];

/** The headers as Cloudflare's `_headers` file, for every path, and no indexing on `pages.dev`. */
function headersFile(api: string | undefined): string {
  const lines = Object.entries(securityHeaders(api)).map(([name, value]) => `  ${name}: ${value}`);
  const unindexed = NOT_INDEXED.map((pattern) => `\n${pattern}\n  X-Robots-Tag: noindex\n`);
  return `/*\n${lines.join("\n")}\n${unindexed.join("")}`;
}

/** Writes `_headers` beside the built page, so the policy and the bundle name the same API. */
function hostingHeaders(api: string | undefined): Plugin {
  return {
    name: "shield-hosting-headers",
    apply: "build",
    generateBundle() {
      this.emitFile({ type: "asset", fileName: "_headers", source: headersFile(api) });
    },
  };
}

export { apiOrigin, headersFile, hostingHeaders, securityHeaders };
