import base from "./playwright.config";

export default {
  ...base,
  workers: 4,
  projects: [{ name: "chrome", use: { channel: "chrome" as const, viewport: { width: 1280, height: 720 } } }],
};
