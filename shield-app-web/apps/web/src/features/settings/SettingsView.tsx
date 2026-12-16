import { Link } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";

import { NotificationStatus } from "@/features/alerts/NotificationStatus.tsx";
import { ProjectionChoice } from "@/features/map/LayersMenu.tsx";
import { setProjection, useMapPrefs } from "@/features/map/mapPrefs.ts";

import { ClearLocalData } from "./ClearLocalData.tsx";
import { ClockChoice } from "./ClockChoice.tsx";
import { setClockZone, useClockZone } from "./timePrefs.ts";

/** The build this page came from: the commit, or "dev" where none was known (vite.config.ts). */
const BUILT_FROM: unknown = import.meta.env["VITE_BUILD"];
const BUILD = typeof BUILT_FROM === "string" && BUILT_FROM !== "" ? BUILT_FROM : "dev";

const LINK = "text-accent underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-accent";

function Group({ title, children }: { title: string; children: ReactNode }): ReactElement {
  return (
    <section aria-label={title} className="flex flex-col gap-3 border-t border-hairline px-4 py-4 first:border-t-0">
      <h2 className="text-micro tracking-[0.08em] text-muted uppercase">{title}</h2>
      {children}
    </section>
  );
}

function External({ href, children }: { href: string; children: ReactNode }): ReactElement {
  return (
    <a href={href} target="_blank" rel="noreferrer" className={LINK}>
      {children}
    </a>
  );
}

/** The basemap's credit as the map shows it (DESIGN.md §9), and the fallback's. */
function MapCredits(): ReactElement {
  return (
    <ul className="flex flex-col gap-2 text-meta text-muted">
      <li>
        Map: <External href="https://openfreemap.org">OpenFreeMap</External>{" "}
        <External href="https://www.openmaptiles.org/">© OpenMapTiles</External> Data from{" "}
        <External href="https://www.openstreetmap.org/copyright">OpenStreetMap</External>
      </li>
      <li>
        When the map can’t load: <External href="https://www.naturalearthdata.com">Natural Earth</External>
      </li>
      <li>
        Hazard data: each source’s credit is on{" "}
        <Link to="/sources" className={LINK}>
          Sources
        </Link>
        .
      </li>
    </ul>
  );
}

/**
 * Settings (`/settings`, `,`; plan W9): the map's projection, local time or UTC, what this browser keeps and how to
 * clear it, and the about block with the build and the credits. The disclaimer is the shell's: the
 * phone sheet's footer, the desktop strip under the map. The layer switches stay on the
 * map's controls. Notifications say where the browser stands; each region switches its own.
 */
function SettingsView(): ReactElement {
  const { projection } = useMapPrefs();
  const zone = useClockZone();
  return (
    <div className="flex flex-col">
      <Group title="Map">
        <ProjectionChoice projection={projection} onProjectionChange={setProjection} legend="Projection" />
      </Group>
      <Group title="Time">
        <ClockChoice zone={zone} onZoneChange={setClockZone} />
      </Group>
      <Group title="Notifications">
        <NotificationStatus />
      </Group>
      <Group title="On this device">
        <p className="text-meta text-muted">
          Your saved regions and their alerts, filters, the heat, conflict and ash layers, the map projection and your
          choice of local time or UTC are kept in this browser only, and nowhere else.{" "}
          <Link to="/privacy" className={LINK}>
            Privacy
          </Link>
        </p>
        <ClearLocalData />
      </Group>
      <Group title="About">
        <div className="flex items-center gap-3">
          <img src="/brand/lockup-576.webp" alt="" width={576} height={576} loading="lazy" className="size-20" />
          <div className="flex flex-col">
            <p className="text-body font-semibold text-ink">Aegis Terra</p>
            <p className="font-mono text-meta text-muted">Build {BUILD}</p>
          </div>
        </div>
        <MapCredits />
      </Group>
    </div>
  );
}

export { SettingsView };
