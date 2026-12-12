import type { ErrorComponentProps } from "@tanstack/react-router";
import type { ReactElement } from "react";

const ACTION =
  "inline-flex min-h-11 items-center rounded-sm px-4 text-body font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent";

/**
 * What a part of the app that failed to draw shows instead, in its own place (a sidebar section, the
 * sheet, a whole page), so the rest keeps working. In place of the router's default, which shows the
 * raw error and says it with an exclamation mark. "Try again" draws it again; "Open the live map"
 * reloads onto the map, a clean start after a crash.
 */
function RouteError({ reset }: Pick<ErrorComponentProps, "reset">): ReactElement {
  return (
    <div role="alert" className="grid flex-1 place-items-center px-6 py-16 text-center">
      <div className="flex max-w-sm flex-col items-center gap-3">
        <p className="text-micro tracking-[0.08em] text-faint uppercase">Error</p>
        <h1 className="text-title text-ink">This part of Aegis Terra couldn’t be shown.</h1>
        <div className="mt-2 flex flex-wrap justify-center gap-2">
          <button type="button" onClick={reset} className={`${ACTION} text-accent hover:underline`}>
            Try again
          </button>
          <a href="/map" className={`${ACTION} bg-accent text-on-accent`}>
            Open the live map
          </a>
        </div>
      </div>
    </div>
  );
}

export { RouteError };
