import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import type { AskAction, AskEffect, StreamEvent } from "@/domain/askTurn.ts";

import type { AgentMessage, TurnEnd } from "./askApi.ts";
import { useConversation } from "./useConversation.ts";

interface Call {
  body: AgentMessage;
  signal: AbortSignal;
  onEvent: (event: StreamEvent) => void;
  finish: (end: TurnEnd) => void;
  /** The stream breaks mid-read, as a dropped connection does. */
  fail: () => void;
}

const calls = vi.hoisted((): Call[] => []);
const cleared = vi.hoisted((): string[] => []);

vi.mock(import("./askApi.ts"), () => ({
  // The turn ends when the test finishes it, or rejects when it is stopped, as fetch does.
  askTurn: async ({ body, signal, onEvent }: Omit<Call, "finish" | "fail">): Promise<TurnEnd> => {
    const gate = new TransformStream<TurnEnd, TurnEnd>();
    const writer = gate.writable.getWriter();
    signal.addEventListener("abort", () => {
      void writer.abort(new DOMException("Aborted", "AbortError"));
    });
    calls.push({
      body,
      signal,
      onEvent,
      finish: (end) => {
        void writer.write(end);
      },
      fail: () => {
        void writer.abort(new TypeError("network error"));
      },
    });
    const { value } = await gate.readable.getReader().read();
    return value ?? { ok: true };
  },
  clearConversation: async (id: string): Promise<void> => {
    cleared.push(id);
    await Promise.resolve();
  },
}));

const MOVED: AskEffect = { kind: "moved" };
const CONVERSATION = { name: "conversation", data: { id: "c1", provider: "anthropic", model: "m" } } as const;
const FIT = { name: "action", data: { type: "map.fit", bbox: [-10, 38, -9, 39] } } as const;

function lastCall(): Call {
  const call = calls.at(-1);
  if (call === undefined) {
    throw new Error("no request");
  }
  return call;
}

describe(useConversation, () => {
  afterEach(() => {
    cleanup();
    calls.length = 0;
    cleared.length = 0;
  });

  it("calls a stream that breaks mid-answer cut off, not stopped", async () => {
    expect.hasAssertions();
    const { result } = renderHook(() => useConversation());
    act(() => {
      result.current.send("Hello", { context: {}, apply: () => undefined });
    });
    act(() => {
      lastCall().fail();
    });
    await waitFor(() => {
      expect(result.current.running).toBe(false);
    });
    expect(result.current.turns[0]).toMatchObject({ status: "error", error: "cut_off" });
  });

  it("ignores what a stopped turn's stream still holds: no map move, no conversation", async () => {
    expect.hasAssertions();
    const apply = vi.fn<(action: AskAction) => AskEffect | undefined>(() => MOVED);
    const { result } = renderHook(() => useConversation());
    act(() => {
      result.current.send("Hello", { context: {}, apply });
    });
    const call = lastCall();
    act(() => {
      result.current.stop();
      call.onEvent(CONVERSATION);
      call.onEvent(FIT);
    });
    await waitFor(() => {
      expect(result.current.running).toBe(false);
    });
    expect(apply).not.toHaveBeenCalled();
    expect(result.current.turns[0]?.status).toBe("stopped");
    act(() => {
      result.current.send("Again", { context: {}, apply });
    });
    expect(lastCall().body.conversationId).toBeUndefined();
  });

  it("starting over forgets the conversation here and on the server, even mid-turn", async () => {
    expect.hasAssertions();
    const apply = vi.fn<(action: AskAction) => AskEffect | undefined>(() => MOVED);
    const { result } = renderHook(() => useConversation());
    act(() => {
      result.current.send("Hello", { context: {}, apply });
    });
    const call = lastCall();
    act(() => {
      call.onEvent(CONVERSATION);
      result.current.startOver();
      // Deleted only once the stopped turn has ended, so a save in flight can't outlive it.
      expect(cleared).toStrictEqual([]);
      call.onEvent({ name: "conversation", data: { id: "late", provider: "anthropic", model: "m" } });
    });
    await waitFor(() => {
      expect(result.current.running).toBe(false);
    });
    expect(cleared).toStrictEqual(["c1"]);
    expect(result.current.turns).toStrictEqual([]);
    act(() => {
      result.current.send("Fresh", { context: {}, apply });
    });
    expect(lastCall().body.conversationId).toBeUndefined();
  });

  it("carries the conversation on to the next question, and moves the map once per action", async () => {
    expect.hasAssertions();
    const moves: unknown[] = [];
    const apply = (action: AskAction): AskEffect => {
      moves.push(action);
      return MOVED;
    };
    const { result } = renderHook(() => useConversation());
    act(() => {
      result.current.send("Hello", { context: {}, apply });
    });
    const call = lastCall();
    act(() => {
      call.onEvent(CONVERSATION);
      call.onEvent(FIT);
      call.onEvent({ name: "done", data: { citations: [], provider: "anthropic" } });
      call.finish({ ok: true });
    });
    await waitFor(() => {
      expect(result.current.running).toBe(false);
    });
    expect(moves).toStrictEqual([FIT.data]);
    expect(result.current.turns[0]).toMatchObject({ status: "done", moved: true });
    act(() => {
      result.current.send("More", { context: {}, apply });
    });
    expect(lastCall().body.conversationId).toBe("c1");
  });
});
