import { createFileRoute } from "@tanstack/react-router";

import { AskSection } from "@/features/ask/AskSection.tsx";

/** Ask (`/ask`, key 6, ADR 40): in the sidebar on a desktop, the sheet at full height on a phone. */
export const Route = createFileRoute("/_app/ask")({ component: AskSection });
