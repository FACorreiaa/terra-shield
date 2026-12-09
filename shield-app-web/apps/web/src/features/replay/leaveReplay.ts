/**
 * Asks the map to leave replay from outside its tree: an alert's notification opens an event as it
 * is now, so the map beside it must be live too. The alert watcher lives for the page, above the
 * replay provider.
 */
const listeners = new Set<() => void>();

function leaveReplay(): void {
  for (const listener of listeners) {
    listener();
  }
}

/** Calls `listener` on each `leaveReplay`; returns the unsubscribe. */
function onLeaveReplay(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export { leaveReplay, onLeaveReplay };
