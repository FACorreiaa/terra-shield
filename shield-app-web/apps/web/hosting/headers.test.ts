import { describe, expect, it } from "vite-plus/test";

import { apiOrigin, headersFile, securityHeaders } from "./headers.ts";

const API = "https://api.example.test";

describe(apiOrigin, () => {
  it("takes an https origin, or http on this machine", () => {
    expect.hasAssertions();
    expect(apiOrigin(API)).toBe(API);
    expect(apiOrigin("http://localhost:8080")).toBe("http://localhost:8080");
  });

  it("is absent when unset or empty", () => {
    expect.hasAssertions();
    expect(apiOrigin(undefined)).toBeUndefined();
    expect(apiOrigin("")).toBeUndefined();
  });

  it.each([`${API}/`, `${API}/v1`, "http://api.example.test", "api.example.test"])("refuses %s", (value) => {
    expect.hasAssertions();
    expect(() => apiOrigin(value)).toThrow(Error);
  });
});

describe(securityHeaders, () => {
  it("lets the page reach itself, the API and the tile host only", () => {
    expect.hasAssertions();
    const policy = securityHeaders(API)["Content-Security-Policy"];
    expect(policy).toContain(`connect-src 'self' ${API} https://tiles.openfreemap.org;`);
    expect(policy).toContain("default-src 'none'");
    expect(policy).not.toContain("unsafe");
  });

  it("names no API when it is same-origin", () => {
    expect.hasAssertions();
    expect(securityHeaders(undefined)["Content-Security-Policy"]).toContain(
      "connect-src 'self' https://tiles.openfreemap.org;",
    );
  });
});

describe(headersFile, () => {
  it("applies every header to every path, one per line", () => {
    expect.hasAssertions();
    const [path, ...headers] = headersFile(API).split("\n\n", 1).join("").trimEnd().split("\n");
    expect(path).toBe("/*");
    expect(headers).toHaveLength(Object.keys(securityHeaders(API)).length);
    expect(headers.every((line) => /^ {2}[A-Z][\w-]+: \S/u.test(line))).toBe(true);
  });

  it("keeps the pages.dev addresses, the project's and each deployment's, out of search engines", () => {
    expect.hasAssertions();
    const blocks = headersFile(API).trimEnd().split("\n\n").slice(1);
    expect(blocks).toStrictEqual([
      "https://:project.pages.dev/*\n  X-Robots-Tag: noindex",
      "https://:version.:project.pages.dev/*\n  X-Robots-Tag: noindex",
    ]);
  });
});
