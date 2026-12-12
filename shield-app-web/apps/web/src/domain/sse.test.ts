import { describe, expect, it } from "vite-plus/test";

import { sseReader } from "./sse.ts";

function collect(pieces: readonly string[]): [string, string][] {
  const seen: [string, string][] = [];
  const read = sseReader((name, data) => {
    seen.push([name, data]);
  });
  for (const piece of pieces) {
    read(piece);
  }
  return seen;
}

describe(sseReader, () => {
  it("reads named events whatever the pieces they arrive in", () => {
    const stream = 'event: conversation\ndata: {"id":"a"}\n\nevent: text\ndata: {"delta":"Hi"}\n\n';
    const whole = collect([stream]);
    const bytewise = collect(Array.from({ length: stream.length }, (_unused, index) => stream.charAt(index)));
    expect(whole).toStrictEqual([
      ["conversation", '{"id":"a"}'],
      ["text", '{"delta":"Hi"}'],
    ]);
    expect(bytewise).toStrictEqual(whole);
  });

  it("skips the heartbeat and events without data, and joins data lines", () => {
    expect(collect([": ping\n\nevent: reset\n\nevent: text\r\ndata: a\r\ndata: b\r\n\r\n"])).toStrictEqual([
      ["text", "a\nb"],
    ]);
  });

  it("holds an event until its blank line comes", () => {
    expect(collect(['event: done\ndata: {"citations":[]}\n'])).toStrictEqual([]);
  });
});
