import type { LucideIcon } from "lucide-react";
import { Bell, Bookmark, Globe, MessageCircleQuestion, Radar, RadioTower } from "lucide-react";

/**
 * The app's sections, in the order DESIGN.md §10 gives them (Map · Countries · Saved · Alerts ·
 * Sources). Only built sections are listed: each slice adds its own entry (Countries and Sources in
 * W5, Saved regions and Alerts in W9), and the sidebar, the sheet's header and the `1`–`5` keys all
 * read this list, so nothing points at a page that does not exist yet.
 */
interface Section {
  id: string;
  label: string;
  /** The route that opens it. */
  to: "/map" | "/countries" | "/saved" | "/alerts" | "/sources" | "/ask";
  icon: LucideIcon;
  /** Its number key, `1`–`5` fixed by its place in DESIGN's order; Ask, added later, is `6`. */
  key: string;
}

/** Sources is pinned at the foot of the sidebar, apart from the others (DESIGN.md §10). */
const SOURCES_SECTION: Section = { id: "sources", label: "Sources", to: "/sources", icon: RadioTower, key: "5" };

const SECTIONS: readonly Section[] = [
  { id: "monitor", label: "Monitor", to: "/map", icon: Radar, key: "1" },
  { id: "countries", label: "Countries", to: "/countries", icon: Globe, key: "2" },
  { id: "saved", label: "Saved regions", to: "/saved", icon: Bookmark, key: "3" },
  { id: "alerts", label: "Alerts", to: "/alerts", icon: Bell, key: "4" },
  // Listed only while the server has a model on (ADR 40); see `useListedSections`.
  { id: "ask", label: "Ask", to: "/ask", icon: MessageCircleQuestion, key: "6" },
  SOURCES_SECTION,
];

/** The sections listed under the brand; Sources has its own row at the foot. */
const LISTED_SECTIONS = SECTIONS.filter((section) => section !== SOURCES_SECTION);

export type { Section };
export { LISTED_SECTIONS, SECTIONS, SOURCES_SECTION };
