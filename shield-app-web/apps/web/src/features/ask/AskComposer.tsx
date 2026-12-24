import type { ChangeEvent, KeyboardEvent, ReactElement, SyntheticEvent } from "react";
import { use, useCallback, useId, useState } from "react";

import { SheetDetentSetter } from "@/app/shell/sheetDetents.ts";

interface AskComposerProps {
  running: boolean;
  /** Ask is resting or out of reach: nothing can be asked. */
  disabled: boolean;
  /** Characters a message may have (`limits.messageChars`). */
  limit: number;
  onSend: (question: string) => void;
  onStop: () => void;
}

/** Shown once a message is this close to its limit. */
const COUNT_FROM = 200;

/**
 * Full height while typing, on a phone: on focus, on a tap in a field that already has focus, and on
 * the first letter of a follow-up after Enter sent one (the keyboard stayed up, so no new focus).
 */
function useFullWhileTyping(): () => void {
  const setDetent = use(SheetDetentSetter);
  return useCallback(() => {
    setDetent?.("large");
  }, [setDetent]);
}

/**
 * The question field, pinned under the conversation (DESIGN.md §10.9 "Composer"): Enter sends,
 * Shift+Enter breaks the line, Send turns into Stop while answering. On a phone, typing takes the
 * sheet to full height, clear of the keyboard; sending brings it back to half, so the map shows.
 */
function AskComposer({ running, disabled, limit, onSend, onStop }: AskComposerProps): ReactElement {
  const [text, setText] = useState("");
  const fieldId = useId();
  const question = text.trim();
  const submit = useCallback(
    (event?: SyntheticEvent) => {
      event?.preventDefault();
      if (running || disabled || question === "") {
        return;
      }
      // Back to half height on a phone comes with asking (useAskQuestion).
      onSend(question);
      setText("");
    },
    [running, disabled, question, onSend],
  );
  const toFull = useFullWhileTyping();
  const onKeyDown = useCallback(
    (event: KeyboardEvent<HTMLTextAreaElement>) => {
      if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
        submit(event);
      }
    },
    [submit],
  );
  const onChange = useCallback(
    (event: ChangeEvent<HTMLTextAreaElement>) => {
      if (text === "") {
        toFull();
      }
      setText(event.target.value);
    },
    [text, toFull],
  );
  const left = limit - text.length;
  return (
    <form
      onSubmit={submit}
      className="sticky bottom-0 flex flex-col gap-1 border-t border-hairline bg-panel px-4 pt-3 pb-4"
    >
      <label htmlFor={fieldId} className="sr-only">
        Ask a question
      </label>
      {/* Beside the field on a phone; under it in the sidebar, where the hint would be cut off. */}
      <div className="flex items-end gap-2 lg:flex-col">
        <textarea
          id={fieldId}
          value={text}
          maxLength={limit}
          disabled={disabled}
          rows={2}
          placeholder="Ask about what’s on the map"
          onChange={onChange}
          onKeyDown={onKeyDown}
          onFocus={toFull}
          onPointerDown={toFull}
          className="min-h-11 flex-1 resize-none rounded-md border border-hairline bg-canvas px-3 py-2 text-body text-ink placeholder:text-faint focus-visible:outline-2 focus-visible:outline-accent lg:w-full lg:flex-none"
        />
        {running ? (
          <button
            type="button"
            onClick={onStop}
            className="h-11 shrink-0 rounded-md border border-hairline-strong px-4 text-body font-semibold text-ink hover:bg-ink/8 focus-visible:outline-2 focus-visible:outline-accent"
          >
            Stop
          </button>
        ) : (
          <button
            type="submit"
            disabled={disabled || question === ""}
            className="h-11 shrink-0 rounded-md bg-accent px-4 text-body font-semibold text-on-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-50"
          >
            Send
          </button>
        )}
      </div>
      {left <= COUNT_FROM ? <p className="text-meta text-muted">{`${left} characters left`}</p> : undefined}
    </form>
  );
}

export { AskComposer };
