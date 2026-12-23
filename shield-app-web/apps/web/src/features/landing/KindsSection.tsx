import type { EventKind } from "@shield/api-client";
import type { ReactElement } from "react";

import { KindChip } from "@/features/events/KindChip.tsx";

/** Every kind, satellite heat detections included (the map's heat layer), in the apps' order. */
const KINDS: readonly EventKind[] = ["observed", "warning", "forecast", "detection"];

/** OnboardingView.swift's words, as written. */
const KINDS_LINE = "Know what you're looking at: observed, official warning, forecast, satellite detection.";

/** Onboarding's second card on the web (OnboardingView.swift `kinds`): the owl beside the kinds. */
function KindsSection(): ReactElement {
  return (
    <section aria-labelledby="kinds-heading" className="mx-auto flex w-full max-w-3xl flex-col gap-8 px-4 py-16">
      <h2 id="kinds-heading" className="text-title text-ink">
        {KINDS_LINE}
      </h2>
      <div className="flex items-center gap-6">
        {/* The owl at most once a screen, never under 120 px tall (DESIGN.md §11). */}
        <img
          src="/brand/owl.webp"
          alt=""
          width={425}
          height={640}
          loading="lazy"
          decoding="async"
          className="h-36 w-auto shrink-0 sm:h-44"
        />
        <ul className="flex flex-col items-start gap-2" aria-label="Kinds of record">
          {KINDS.map((kind) => (
            <li key={kind}>
              <KindChip kind={kind} />
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}

export { KindsSection };
