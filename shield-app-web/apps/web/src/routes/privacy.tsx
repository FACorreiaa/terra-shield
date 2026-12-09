import { createFileRoute } from "@tanstack/react-router";

import { PrivacyPage } from "@/features/privacy/PrivacyPage.tsx";

/** What the app keeps and what leaves the browser: a page of the site, without the map. */
export const Route = createFileRoute("/privacy")({ component: PrivacyPage });
