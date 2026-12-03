import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { unreadCount, useAlertState } from "@/features/alerts/alertStore.ts";
import { keepSelection } from "@/lib/keepSelection.ts";

import { LISTED_SECTIONS } from "./sections.ts";

/** The alerts' unread count beside their nav item (DESIGN.md §10 shells); none when all are read. */
function UnreadBadge(): ReactElement | undefined {
  const unread = unreadCount(useAlertState().alerts);
  if (unread === 0) {
    return undefined;
  }
  return (
    <span className="ml-auto min-w-5 rounded-pill bg-accent px-1.5 text-center font-mono text-micro text-on-accent">
      {unread}
      <span className="sr-only"> unread</span>
    </span>
  );
}

/** The sidebar's sections. */
function SectionNav(): ReactElement {
  return (
    <nav aria-label="Sections" className="px-2">
      <ul className="flex flex-col gap-0.5">
        {LISTED_SECTIONS.map((section) => (
          <li key={section.id}>
            <Link
              to={section.to}
              search={keepSelection}
              title={`${section.label} (${section.key})`}
              className="flex h-10 items-center gap-3 rounded-sm px-3 text-body text-muted hover:bg-ink/8 hover:text-ink focus-visible:outline-2 focus-visible:outline-accent aria-[current=page]:bg-raised aria-[current=page]:text-ink"
            >
              <section.icon className="size-4" aria-hidden />
              {section.label}
              {section.id === "alerts" ? <UnreadBadge /> : undefined}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}

export { SectionNav };
