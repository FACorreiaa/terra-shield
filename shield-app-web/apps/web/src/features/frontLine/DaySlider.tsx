import { ChevronLeft, ChevronRight } from "lucide-react";
import type { ChangeEvent, ReactElement } from "react";
import { useCallback } from "react";

import type { FrontDay } from "@/domain/frontLine.ts";
import { dayLabel } from "@/domain/frontLine.ts";
import { cn } from "@/lib/utils.ts";

import { slides } from "./daySlot.ts";
import { useFrontLine } from "./frontLineContext.ts";

/** Never read: the slider is gone without a week. A constant, so the props hold still. */
const NO_DAYS: readonly FrontDay[] = [];

const FOCUS = "focus-visible:outline-2 focus-visible:outline-accent";
const STEP_BUTTON = `flex size-11 shrink-0 items-center justify-center rounded-sm text-ink hover:bg-ink/8 disabled:text-faint ${FOCUS}`;

interface StepsProps {
  days: readonly FrontDay[];
  day: number;
  setDay: (day: number) => void;
}

function useSteps({ days, day, setDay }: StepsProps): { earlier: () => void; later: () => void; last: number } {
  const last = days.length - 1;
  const earlier = useCallback(() => {
    setDay(Math.max(0, day - 1));
  }, [setDay, day]);
  const later = useCallback(() => {
    setDay(Math.min(last, day + 1));
  }, [setDay, day, last]);
  return { earlier, later, last };
}

function StepButton({
  later,
  disabled,
  onClick,
}: {
  later: boolean;
  disabled: boolean;
  onClick: () => void;
}): ReactElement {
  const label = later ? "A day later" : "A day earlier";
  const Icon = later ? ChevronRight : ChevronLeft;
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={onClick}
      className={STEP_BUTTON}
    >
      <Icon className="size-5" aria-hidden />
    </button>
  );
}

/** The full slider: a step either way around a native range, then the oldest, chosen and newest days. */
function FullSlider(props: StepsProps): ReactElement {
  const { days, day, setDay } = props;
  const { earlier, later, last } = useSteps(props);
  const slide = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setDay(Number(event.target.value));
    },
    [setDay],
  );
  const chosen = dayLabel(days[day]?.date ?? "");
  return (
    <>
      <div className="flex items-center gap-1">
        <StepButton later={false} disabled={day === 0} onClick={earlier} />
        <input
          type="range"
          aria-label="Front line day"
          aria-valuetext={chosen}
          min={0}
          max={last}
          step={1}
          value={day}
          onChange={slide}
          className={`h-11 min-w-0 flex-1 cursor-pointer rounded-sm accent-accent ${FOCUS}`}
        />
        <StepButton later disabled={day === last} onClick={later} />
      </div>
      <p className="flex items-baseline justify-between px-3 text-meta leading-tight">
        <span className="text-muted">{dayLabel(days[0]?.date ?? "")}</span>
        {/* Read when a step button moves it: focus is on the button, not the range. */}
        <span aria-live="polite" className="text-ink tabular-nums">
          {chosen}
        </span>
        <span className="text-muted">{dayLabel(days[last]?.date ?? "")}</span>
      </p>
    </>
  );
}

/** One row, for a phone whose sheet is up: a step either way and the chosen day. */
function CompactSlider(props: StepsProps): ReactElement {
  const { days, day } = props;
  const { earlier, later, last } = useSteps(props);
  return (
    <div className="flex h-full items-center gap-1">
      <StepButton later={false} disabled={day === 0} onClick={earlier} />
      {/* Read when a step moves it. */}
      <p aria-live="polite" className="min-w-0 flex-1 truncate text-center text-meta text-ink tabular-nums">
        {dayLabel(days[day]?.date ?? "")}
      </p>
      <StepButton later disabled={day === last} onClick={later} />
    </div>
  );
}

/**
 * The front line layer's 7-day slider (spec §6.2), in the Replay bar's slot while the layer is on:
 * it steps over the days VIINA published, not calendar days, the newest chosen by default. Moving
 * it only recolours the map. `compact` keeps one row, for a phone whose sheet is up.
 */
function DaySlider({ compact = false }: { compact?: boolean }): ReactElement | undefined {
  const front = useFrontLine();
  const { week, day, setDay } = front;
  const days = week?.days ?? NO_DAYS;
  if (!slides(front) || day === undefined) {
    return undefined;
  }
  return (
    <section
      aria-label="Front line days"
      className={cn(
        "flex w-full max-w-[30rem] flex-col justify-center rounded-lg border border-hairline-strong px-2 py-1 shadow-floating material-floating contrast-more:bg-panel contrast-more:backdrop-filter-none",
        compact ? "h-[52px] px-1" : "h-[96px]",
      )}
    >
      {compact ? (
        <CompactSlider days={days} day={day} setDay={setDay} />
      ) : (
        <FullSlider days={days} day={day} setDay={setDay} />
      )}
    </section>
  );
}

export { DaySlider };
