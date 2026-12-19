import { createContext, use } from "react";

import type { FrontData } from "./useFrontData.ts";

/** Front line changes (Ukraine) for the whole app: its own context, like the flights layer's. */
interface FrontLine extends FrontData {
  /** The server lists the `viina` source: without it there is no switch at all. */
  available: boolean;
  /** Available, switched on, and not replaying. */
  shown: boolean;
  toggle: () => void;
  /** The server marks `viina` stale: the legend says "no current data", and `ageLine` may say VIINA went quiet. */
  stale: boolean;
  /** The chosen day's index in `week.days`: the newest unless one was chosen; none in an empty week. */
  day: number | undefined;
  setDay: (day: number) => void;
}

/** Marks the headline that opens a day's detail, so closing the detail can hand focus back to it. */
const FRONT_HEADLINE = "data-front-headline";

const FrontLineContext = createContext<FrontLine | undefined>(undefined);

function useFrontLine(): FrontLine {
  const value = use(FrontLineContext);
  if (value === undefined) {
    throw new Error("useFrontLine needs a FrontLineProvider above it");
  }
  return value;
}

export type { FrontLine };
export { FRONT_HEADLINE, FrontLineContext, useFrontLine };
