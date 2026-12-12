import { createFileRoute } from "@tanstack/react-router";
import { z } from "zod";

import { AskSection } from "@/features/ask/AskSection.tsx";

const ISO2 = z
  .string()
  .regex(/^[A-Za-z]{2}$/u)
  .transform((code) => code.toUpperCase());

interface AskSearch {
  /** A country an answer opened, stacked over the conversation with "‹ Ask" (DESIGN.md §10.9). */
  country?: string | undefined;
}

function askSearch(search: Readonly<Record<string, unknown>>): AskSearch {
  const parsed = ISO2.safeParse(search["country"]);
  return parsed.success ? { country: parsed.data } : {};
}

/** Ask (`/ask`, key 6, ADR 40): in the sidebar on a desktop, the map's sheet on a phone. */
export const Route = createFileRoute("/_app/ask")({ component: AskSection, validateSearch: askSearch });
