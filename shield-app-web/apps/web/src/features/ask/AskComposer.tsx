import type { ChangeEvent, KeyboardEvent, ReactElement, SyntheticEvent } from "react";
import { useCallback, useId, useState } from "react";

interface AskComposerProps {
  running: boolean;
  /** Characters a message may have (`limits.messageChars`). */
  limit: number;
  onSend: (question: string) => void;
  onStop: () => void;
}

/** Shown once a message is this close to its limit. */
const COUNT_FROM = 200;

/** The question field, pinned under the conversation: Enter sends, Shift+Enter breaks the line, Stop ends a turn. */
function AskComposer({ running, limit, onSend, onStop }: AskComposerProps): ReactElement {
  const [text, setText] = useState("");
  const fieldId = useId();
  const question = text.trim();
  const submit = useCallback(
    (event?: SyntheticEvent) => {
      event?.preventDefault();
      if (running || question === "") {
        return;
      }
      onSend(question);
      setText("");
    },
    [running, question, onSend],
  );
  const onKeyDown = useCallback(
    (event: KeyboardEvent<HTMLTextAreaElement>) => {
      if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
        submit(event);
      }
    },
    [submit],
  );
  const onChange = useCallback((event: ChangeEvent<HTMLTextAreaElement>) => {
    setText(event.target.value);
  }, []);
  const left = limit - text.length;
  return (
    <form
      onSubmit={submit}
      className="sticky bottom-0 flex flex-col gap-1 border-t border-hairline bg-panel px-4 pt-3 pb-4"
    >
      <label htmlFor={fieldId} className="sr-only">
        Ask a question
      </label>
      <div className="flex items-end gap-2">
        <textarea
          id={fieldId}
          value={text}
          maxLength={limit}
          rows={2}
          placeholder="Ask about what’s on the map"
          onChange={onChange}
          onKeyDown={onKeyDown}
          className="min-h-11 flex-1 resize-none rounded-md border border-hairline bg-canvas px-3 py-2 text-body text-ink placeholder:text-faint focus-visible:outline-2 focus-visible:outline-accent"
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
            disabled={question === ""}
            className="h-11 shrink-0 rounded-md bg-accent px-4 text-body font-semibold text-on-accent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-50"
          >
            Ask
          </button>
        )}
      </div>
      {left <= COUNT_FROM ? <p className="text-meta text-muted">{`${left} characters left`}</p> : undefined}
    </form>
  );
}

export { AskComposer };
