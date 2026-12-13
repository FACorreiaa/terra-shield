/** A click this long after the release isn't that press's any more. */
const LATE_MS = 700;

/**
 * Drops the click that the browser still owes a press the sheet has already acted on. The sheet
 * starts to move as the finger lifts, and the click comes after: it would land on whatever has slid
 * under the finger, such as the header's Ask. It belongs to that press only until the next one
 * starts; a keyboard's click (`detail` 0) is never touched.
 */
function dropOwedClick(view: Window): void {
  const done = new AbortController();
  const { signal } = done;
  const released = performance.now();
  view.addEventListener(
    "click",
    (event) => {
      if (event.detail === 0) {
        return;
      }
      done.abort();
      if (performance.now() - released < LATE_MS) {
        event.preventDefault();
        event.stopPropagation();
      }
    },
    { capture: true, signal },
  );
  view.addEventListener(
    "pointerdown",
    () => {
      done.abort();
    },
    { capture: true, signal },
  );
}

export { dropOwedClick };
