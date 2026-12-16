import type { ChangeEvent, ReactElement } from "react";
import { useCallback, useId } from "react";

import type { ClockZone } from "@/domain/freshness.ts";

const ZONES: readonly { value: ClockZone; label: string }[] = [
  { value: "local", label: "Local time" },
  { value: "utc", label: "UTC" },
];

interface ClockChoiceProps {
  zone: ClockZone;
  onZoneChange: (zone: ClockZone) => void;
}

/**
 * Whose clock times are shown in: this device's (the default, owner 2026-12-16) or UTC. A
 * two-way segmented choice, built like the projection's.
 */
function ClockChoice({ zone, onZoneChange }: ClockChoiceProps): ReactElement {
  const name = useId();
  const choose = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const next = ZONES.find((option) => option.value === event.target.value);
      if (next !== undefined) {
        onZoneChange(next.value);
      }
    },
    [onZoneChange],
  );
  return (
    <fieldset>
      <legend className="mb-2 text-meta text-muted">Show times in</legend>
      <div className="grid grid-cols-2 gap-1 rounded-sm bg-canvas/60 p-1">
        {ZONES.map((option) => (
          <label
            key={option.value}
            className="flex h-11 cursor-pointer items-center justify-center rounded-xs text-body text-muted transition-colors hover:text-ink has-checked:bg-raised has-checked:text-ink has-focus-visible:outline-2 has-focus-visible:outline-accent"
          >
            <input
              type="radio"
              name={name}
              value={option.value}
              checked={zone === option.value}
              onChange={choose}
              className="sr-only"
            />
            {option.label}
          </label>
        ))}
      </div>
    </fieldset>
  );
}

export { ClockChoice };
