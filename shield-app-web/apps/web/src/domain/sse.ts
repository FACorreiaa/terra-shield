/**
 * Server-Sent Events read from a `fetch` body (Ask's turns are a POST, which `EventSource` can't
 * make). Fed text as it arrives, in any pieces; calls `onEvent` once per event that carries data.
 * Comment lines (the heartbeat) and fields other than `event` and `data` are skipped.
 */
type SseListener = (name: string, data: string) => void;

interface SseState {
  buffer: string;
  name: string;
  data: string[];
}

function dispatch(state: SseState, onEvent: SseListener): void {
  if (state.data.length > 0) {
    onEvent(state.name === "" ? "message" : state.name, state.data.join("\n"));
  }
  state.name = "";
  state.data = [];
}

function readLine(line: string, state: SseState, onEvent: SseListener): void {
  if (line === "") {
    dispatch(state, onEvent);
    return;
  }
  if (line.startsWith(":")) {
    return;
  }
  const colon = line.indexOf(":");
  const field = colon === -1 ? line : line.slice(0, colon);
  const raw = colon === -1 ? "" : line.slice(colon + 1);
  const value = raw.startsWith(" ") ? raw.slice(1) : raw;
  if (field === "event") {
    state.name = value;
  } else if (field === "data") {
    state.data.push(value);
  }
}

/** A reader for one stream: pass each decoded piece of text as it comes. */
function sseReader(onEvent: SseListener): (text: string) => void {
  const state: SseState = { buffer: "", name: "", data: [] };
  return (text) => {
    state.buffer += text;
    const lines = state.buffer.split(/\r\n|\r|\n/u);
    state.buffer = lines.pop() ?? "";
    for (const line of lines) {
      readLine(line, state, onEvent);
    }
  };
}

export type { SseListener };
export { sseReader };
