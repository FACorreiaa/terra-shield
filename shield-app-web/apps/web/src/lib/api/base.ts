const configured: unknown = import.meta.env["VITE_API_BASE_URL"];

/**
 * Where the API lives: its origin, such as `https://shield-api.facorreia.com`, in a deployed build
 * (the hosted web calls it cross-origin, docs/LAUNCH.md). Empty in dev, in preview and in tests,
 * where `/v1` is same-origin and the Vite server passes it on. `vite.config.ts` checks the value.
 */
const API_BASE_URL = typeof configured === "string" ? configured : "";

/** An API path as `fetch` needs it, for the streams the typed client can't read. */
function apiUrl(path: `/v1/${string}`): string {
  return `${API_BASE_URL}${path}`;
}

export { API_BASE_URL, apiUrl };
