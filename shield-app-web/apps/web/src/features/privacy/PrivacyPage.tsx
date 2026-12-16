import { Link } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";

import { SiteFooter } from "@/components/SiteFooter.tsx";
import { SiteHeader } from "@/components/SiteHeader.tsx";

import { AskPrivacy } from "./AskPrivacy.tsx";

/** Underlined: inside a paragraph, colour alone doesn't mark a link. */
const LINK = "text-accent underline underline-offset-4 focus-visible:outline-2 focus-visible:outline-accent";

function Part({ title, children }: { title: string; children: ReactNode }): ReactElement {
  return (
    <section aria-labelledby={title} className="flex flex-col gap-3 border-t border-hairline pt-6">
      <h2 id={title} className="text-headline text-ink">
        {title}
      </h2>
      <div className="flex flex-col gap-3 text-body text-muted">{children}</div>
    </section>
  );
}

/**
 * What the web app keeps and what leaves the browser (`/privacy`), in the site's own words: no
 * accounts, no tracking. It says only what the code does; a provider added later (Ask's, analytics)
 * is named here in the same change that turns it on (ADR 40). The daily visitor count is the API's
 * (ADR 42): browsers counted once a day under a salt that dies with the day, never an address.
 */
function PrivacyPage(): ReactElement {
  return (
    <div className="flex min-h-full flex-col bg-canvas">
      <SiteHeader />
      <main className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-6 px-4 py-10">
        <div className="flex flex-col gap-2">
          <h1 className="text-title text-ink">Privacy</h1>
          <p className="text-body text-ink">
            Aegis Terra has no accounts, no tracking and no ads. What you save stays in this browser.
          </p>
          <p className="text-meta text-muted">Last updated 16 December 2026.</p>
        </div>
        <Part title="Kept in this browser">
          <p>
            Your saved regions, their alerts and alert settings, your filters, the heat, conflict and ash layers and the
            map projection and your choice of local time or UTC are kept in this browser’s storage. They are never sent
            to us, and they don’t follow you to another browser or device.
          </p>
          <p>
            You can remove them in{" "}
            <Link to="/settings" className={LINK}>
              Settings
            </Link>
            , or by clearing this site’s data in your browser. Aegis Terra sets no cookies.
          </p>
        </Part>
        <Part title="What our server sees">
          <p>
            To draw the map, your browser asks our server for the events in the area you are looking at, with your
            filters. The server answers the same way for everyone; it doesn’t know who you are.
          </p>
          <p>
            Like any website, it sees your network address. It uses the address only to keep one visitor from
            overloading the service, and doesn’t store it.
          </p>
          <p>
            To know how many people use Aegis Terra, the server counts the browsers that use the site each day. It
            combines your network address and your browser’s description with a random key that changes every day, and
            keeps the result only until the day ends. After that it keeps only the day’s total. Your network address is
            never stored, and the count can’t be traced back to you or linked to your visits on other days. It uses no
            cookies and nothing in your browser’s storage.
          </p>
        </Part>
        <Part title="Others who see your requests">
          <p>
            The base map comes from{" "}
            <a href="https://openfreemap.org" target="_blank" rel="noreferrer" className={LINK}>
              OpenFreeMap
            </a>
            . Your browser loads its map tiles directly, so OpenFreeMap sees your network address and the area on your
            screen.
          </p>
          <p>The site is delivered through Cloudflare, which sees your network address as part of delivering it.</p>
        </Part>
        <Part title="Ask">
          <AskPrivacy />
        </Part>
        <Part title="Notifications">
          <p>
            Alerts are checked only while Aegis Terra is open in a browser tab. A notification is shown by your browser
            from that tab, and only if you switch notifications on. Nothing about your regions is sent to us or to a
            push service.
          </p>
        </Part>
        <Part title="Hazard data">
          <p>
            Events come from official and scientific sources, each credited on{" "}
            <Link to="/sources" className={LINK}>
              Sources
            </Link>
            . Nothing you do in Aegis Terra is sent to them.
          </p>
        </Part>
      </main>
      <SiteFooter />
    </div>
  );
}

export { PrivacyPage };
