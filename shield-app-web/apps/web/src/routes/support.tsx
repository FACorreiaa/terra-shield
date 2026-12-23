import { createFileRoute } from "@tanstack/react-router";

import { SupportPage } from "@/features/support/SupportPage.tsx";

/** How to reach a person: a page of the site, without the map. */
export const Route = createFileRoute("/support")({ component: SupportPage });
