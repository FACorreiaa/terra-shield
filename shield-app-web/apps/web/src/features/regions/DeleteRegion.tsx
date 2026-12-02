import { useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useRef, useState } from "react";

import type { Region } from "@/domain/regions.ts";

import { removeRegion } from "./regionStore.ts";

const BUTTON =
  "inline-flex min-h-11 items-center rounded-sm px-4 text-body font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent";

/**
 * Delete, asked once in place (Settings' Clear does the same): it can't be undone. Focus starts on
 * Cancel, so a held Enter never deletes; afterwards the list opens, focus on its first region or
 * on Add region. The list opens first: removed while open, the region's page would flash "not found".
 */
function DeleteRegion({ region }: { region: Region }): ReactElement {
  const [asking, setAsking] = useState(false);
  const again = useRef<HTMLButtonElement>(null);
  const navigate = useNavigate();
  const ask = useCallback(() => {
    setAsking(true);
  }, []);
  const close = useCallback(() => {
    setAsking(false);
    requestAnimationFrame(() => {
      again.current?.focus();
    });
  }, []);
  const remove = useCallback(() => {
    const leave = async (): Promise<void> => {
      await navigate({ to: "/saved", search: {}, replace: true });
      removeRegion(region.id);
      requestAnimationFrame(() => {
        document.querySelector<HTMLElement>("[data-region-card], [data-add-region]")?.focus();
      });
    };
    void leave();
  }, [region.id, navigate]);
  if (!asking) {
    return (
      <button ref={again} type="button" onClick={ask} className={`${BUTTON} -ml-4 text-danger hover:underline`}>
        Delete region
      </button>
    );
  }
  return (
    <fieldset className="flex flex-col gap-3">
      <legend className="mb-3 text-body text-ink">Delete {region.name} from this browser? This can’t be undone.</legend>
      <div className="flex gap-2">
        <button type="button" onClick={remove} className={`${BUTTON} bg-danger text-on-accent`}>
          Delete
        </button>
        {/* oxlint-disable-next-line jsx-a11y/no-autofocus -- the question replaces the button that asked it */}
        <button type="button" autoFocus onClick={close} className={`${BUTTON} text-accent hover:underline`}>
          Cancel
        </button>
      </div>
    </fieldset>
  );
}

export { DeleteRegion };
