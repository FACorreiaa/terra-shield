import { Link } from "@tanstack/react-router";
import { Settings } from "lucide-react";
import type { ReactElement } from "react";

import { Brand } from "@/app/shell/Brand.tsx";
import { keepSelection } from "@/lib/keepSelection.ts";

/** The site's own pages, for the header and the footer: the live map and the two lists beside it. */
const SITE_LINKS = [
  { to: "/map", label: "Live map" },
  { to: "/countries", label: "Countries" },
  { to: "/sources", label: "Sources" },
] as const;

/** The footer's links: the site's pages, then Settings, Privacy and Support. */
const FOOTER_LINKS = [
  ...SITE_LINKS,
  { to: "/settings", label: "Settings" },
  { to: "/privacy", label: "Privacy" },
  { to: "/support", label: "Support" },
] as const;

const LINK =
  "flex min-h-11 items-center rounded-sm px-3 text-meta text-muted hover:text-ink focus-visible:outline-2 focus-visible:outline-accent aria-[current=page]:text-ink";

const PLACEMENT = {
  /** Over a scrolling page: stays at the top, content centred. */
  page: { header: "sticky top-0", row: "mx-auto max-w-6xl" },
  /**
   * Over the desktop map: a bar above the sidebar and the map, edge to edge. The sidebar lists the
   * pages, so only the mark and Settings are here.
   */
  shell: { header: "shrink-0", row: "" },
} as const;

/**
 * The site's thin header (owner, 2026-11-26): the nav mark (DESIGN.md §11), the site's pages and
 * Settings, on the site's own pages and over the desktop map (there without the pages). The phone map
 * keeps its capsule and the whole height.
 */
function SiteHeader({ placement = "page" }: { placement?: keyof typeof PLACEMENT }): ReactElement {
  const { header, row } = PLACEMENT[placement];
  return (
    <header
      className={`${header} z-20 border-b border-hairline material-floating contrast-more:bg-panel contrast-more:backdrop-filter-none`}
    >
      <div className={`${row} flex items-center justify-between gap-2 px-4`}>
        <Brand compact="narrow" />
        <nav aria-label="Site">
          <ul className="flex items-center">
            {(placement === "page" ? SITE_LINKS : []).map(({ to, label }) => (
              <li key={to}>
                <Link to={to} search={keepSelection} className={LINK}>
                  {label}
                </Link>
              </li>
            ))}
            <li>
              {/* An icon, so the four fit a phone's width beside the mark. */}
              <Link
                to="/settings"
                search={keepSelection}
                aria-label="Settings"
                title="Settings"
                className={`${LINK} min-w-11 justify-center`}
              >
                <Settings aria-hidden className="size-4" />
              </Link>
            </li>
          </ul>
        </nav>
      </div>
    </header>
  );
}

export { FOOTER_LINKS, LINK as SITE_LINK, SITE_LINKS, SiteHeader };
