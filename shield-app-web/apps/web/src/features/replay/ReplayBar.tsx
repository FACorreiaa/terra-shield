import { ChevronLeft, ChevronRight } from "lucide-react";
import type { ChangeEvent, ReactElement, RefObject } from "react";
import { useCallback, useEffect, useId, useLayoutEffect, useRef, useState } from "react";

import type { ReplayPosition, ReplayRange } from "@/domain/replay.ts";
import { clamped, REPLAY_RANGES } from "@/domain/replay.ts";
import { useClockZone } from "@/features/settings/timePrefs.ts";
import { cn } from "@/lib/utils.ts";

import { useReplay } from "./replayContext.ts";
import type { TimelineProps } from "./timelineWords.ts";
import { wordsAt } from "./timelineWords.ts";

/** The bar's height in px (its own `h-[140px]`), for the shells' insets. */
const REPLAY_BAR_HEIGHT = 140;
/** The one-row bar's height in px (its own `h-[52px]`). */
const REPLAY_BAR_COMPACT_HEIGHT = 52;
/** A scrub asks for a frame once it has paused this long, not for each one it passes. */
const SCRUB_MS = 250;

const FOCUS = "focus-visible:outline-2 focus-visible:outline-accent";
const STEP_BUTTON = `flex size-11 shrink-0 items-center justify-center rounded-sm text-ink hover:bg-ink/8 disabled:text-faint ${FOCUS}`;

/** Where the thumb is: at once as it moves, and passed on once it pauses. */
function useScrub(bar: ReplayPosition, show: (position: number) => void): [number, (position: number) => void] {
  const [draft, setDraft] = useState<number>();
  useEffect(() => {
    if (draft === undefined) {
      return undefined;
    }
    const timer = setTimeout(() => {
      show(draft);
      setDraft(undefined);
    }, SCRUB_MS);
    return () => {
      clearTimeout(timer);
    };
  }, [draft, show]);
  return [draft ?? bar.position, setDraft];
}

function RangeOption({ range, name, checked }: { range: ReplayRange; name: string; checked: boolean }): ReactElement {
  const { setRange } = useReplay();
  const choose = useCallback(() => {
    setRange(range);
  }, [setRange, range]);
  return (
    <label
      className={cn(
        "flex h-11 min-w-11 cursor-pointer items-center justify-center rounded-sm px-2 text-meta has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-accent",
        checked ? "bg-raised font-semibold text-ink" : "text-muted hover:bg-ink/5",
      )}
    >
      <input type="radio" name={name} checked={checked} onChange={choose} className="sr-only" />
      {range.label}
    </label>
  );
}

/** When the bar goes with focus in it ("Back to live", `t`), focus moves to the button that opened it. */
function useFocusBack(): RefObject<HTMLElement | null> {
  const bar = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    const section = bar.current;
    return () => {
      if (section?.contains(document.activeElement) === true) {
        document.querySelector<HTMLElement>("button[aria-label='Replay']")?.focus();
      }
    };
  }, []);
  return bar;
}

function BarTop({ bar }: { bar: ReplayPosition }): ReactElement {
  const { close } = useReplay();
  const name = useId();
  return (
    <div className="flex items-center justify-between gap-2">
      <div role="radiogroup" aria-label="Replay range" className="flex">
        {REPLAY_RANGES.map((range) => (
          <RangeOption key={range.id} range={range} name={name} checked={range.id === bar.range.id} />
        ))}
      </div>
      <button
        type="button"
        onClick={close}
        className={`h-11 shrink-0 rounded-sm px-3 text-body font-semibold text-accent hover:bg-ink/8 ${FOCUS}`}
      >
        Back to live
      </button>
    </div>
  );
}

function Scrubber({
  bar,
  position,
  onMove,
  words,
}: {
  bar: ReplayPosition;
  position: number;
  onMove: (position: number) => void;
  words: string;
}): ReactElement {
  const { range } = bar;
  const slide = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onMove(Number(event.target.value));
    },
    [onMove],
  );
  const earlier = useCallback(() => {
    onMove(clamped(range, position - 1));
  }, [onMove, range, position]);
  const later = useCallback(() => {
    onMove(clamped(range, position + 1));
  }, [onMove, range, position]);
  return (
    <div className="flex items-center gap-1">
      <button
        type="button"
        aria-label={`${range.step} earlier`}
        title={`${range.step} earlier`}
        disabled={position === 0}
        onClick={earlier}
        className={STEP_BUTTON}
      >
        <ChevronLeft className="size-5" aria-hidden />
      </button>
      <input
        type="range"
        aria-label="Replay time"
        aria-valuetext={words}
        min={0}
        max={range.steps}
        value={position}
        onChange={slide}
        className={`h-11 min-w-0 flex-1 cursor-pointer rounded-sm accent-warning ${FOCUS}`}
      />
      <button
        type="button"
        aria-label={`${range.step} later`}
        title={`${range.step} later`}
        disabled={position === range.steps}
        onClick={later}
        className={STEP_BUTTON}
      >
        <ChevronRight className="size-5" aria-hidden />
      </button>
    </div>
  );
}

/** The slider and the time it stands at. */
function Timeline(props: TimelineProps): ReactElement {
  const zone = useClockZone();
  const { bar } = props;
  const { show } = useReplay();
  const [position, move] = useScrub(bar, show);
  const { time, ago, begins } = wordsAt(props, position, zone);
  return (
    <>
      <Scrubber
        bar={bar}
        position={position}
        onMove={move}
        words={begins === undefined ? `${time}, ${ago}` : `${time}, ${ago}, no record of this time`}
      />
      <p className="flex flex-1 flex-col items-center justify-center px-2 text-center text-meta leading-tight">
        <span className="text-ink tabular-nums">{`${time} · ${ago}`}</span>
        {begins === undefined ? (
          <span className="text-muted">Areas are shown as they are now.</span>
        ) : (
          <span className="text-warning">{`No record before ${begins}.`}</span>
        )}
      </p>
    </>
  );
}

/** One row, for a phone whose sheet is up: a step either way, the time, and the way back to live. */
function CompactTimeline(props: TimelineProps): ReactElement {
  const zone = useClockZone();
  const { bar } = props;
  const { show, close } = useReplay();
  const [position, move] = useScrub(bar, show);
  const { time, ago, begins } = wordsAt(props, position, zone);
  const { range } = bar;
  const earlier = useCallback(() => {
    move(clamped(range, position - 1));
  }, [move, range, position]);
  const later = useCallback(() => {
    move(clamped(range, position + 1));
  }, [move, range, position]);
  return (
    <div className="flex h-full items-center gap-1">
      <button
        type="button"
        aria-label={`${range.step} earlier`}
        disabled={position === 0}
        onClick={earlier}
        className={STEP_BUTTON}
      >
        <ChevronLeft className="size-5" aria-hidden />
      </button>
      <p className="flex min-w-0 flex-1 flex-col items-center text-center text-meta leading-tight">
        {/* The time is read when a step moves it; "ago" changes each minute and would be read each time. */}
        <span aria-live="polite" className="truncate text-ink tabular-nums">
          {time}
        </span>
        {begins === undefined ? (
          <span className="text-muted">{ago}</span>
        ) : (
          <span className="text-warning">No record</span>
        )}
      </p>
      <button
        type="button"
        aria-label={`${range.step} later`}
        disabled={position === range.steps}
        onClick={later}
        className={STEP_BUTTON}
      >
        <ChevronRight className="size-5" aria-hidden />
      </button>
      <button
        type="button"
        onClick={close}
        className={`h-11 shrink-0 rounded-sm px-3 text-body font-semibold text-accent hover:bg-ink/8 ${FOCUS}`}
      >
        Back to live
      </button>
    </div>
  );
}

interface OpenBarProps extends TimelineProps {
  compact: boolean;
}

function OpenBar({ bar, now, recordedSince, compact }: OpenBarProps): ReactElement {
  const section = useFocusBack();
  return (
    <section
      ref={section}
      aria-label="Replay controls"
      className={cn(
        "flex w-full max-w-[30rem] flex-col rounded-lg border border-hairline-strong px-2 py-1 shadow-floating material-floating contrast-more:bg-panel contrast-more:backdrop-filter-none",
        compact ? "h-[52px] px-1" : "h-[140px]",
      )}
    >
      {compact ? (
        <CompactTimeline key={bar.range.id} bar={bar} now={now} recordedSince={recordedSince} />
      ) : (
        <>
          <BarTop bar={bar} />
          {/* A new range starts the slider over: a thumb still in flight was a position in the old one. */}
          <Timeline key={bar.range.id} bar={bar} now={now} recordedSince={recordedSince} />
        </>
      )}
    </section>
  );
}

interface ReplayBarProps {
  /** From the frame on the map: one time for the whole service, so it holds wherever the thumb is. */
  recordedSince: string | undefined;
  compact?: boolean;
}

/**
 * The time bar (ADR 39), while replaying: the range, the time, and the way back to live. `compact`
 * keeps one row of it, for a phone whose sheet is up and leaves little map.
 */
function ReplayBar({ recordedSince, compact = false }: ReplayBarProps): ReactElement | undefined {
  const { bar, now } = useReplay();
  return bar === undefined ? undefined : (
    <OpenBar bar={bar} now={now} recordedSince={recordedSince} compact={compact} />
  );
}

export { REPLAY_BAR_COMPACT_HEIGHT, REPLAY_BAR_HEIGHT, ReplayBar };
