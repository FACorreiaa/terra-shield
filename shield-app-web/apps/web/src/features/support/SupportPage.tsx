import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { SiteFooter } from "@/components/SiteFooter.tsx";
import { SiteHeader } from "@/components/SiteHeader.tsx";

/** The public contact address (owner, 2026-12-23). The App Store's support URL leads here. */
const SUPPORT_EMAIL = "fernando@facorreia.com";

/** Underlined: inside a paragraph, colour alone doesn't mark a link. */
const LINK = "text-accent underline underline-offset-4 focus-visible:outline-2 focus-visible:outline-accent";

const HEADING = "text-headline text-ink";
const PART = "flex flex-col gap-3 border-t border-hairline pt-6 text-body text-muted";

/** How to reach a person (`/support`), for the web and the Apple apps (App Store guideline 1.5). */
function SupportPage(): ReactElement {
  return (
    <div className="flex min-h-full flex-col bg-canvas">
      <SiteHeader />
      <main className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-6 px-4 py-10">
        <div className="flex flex-col gap-3 text-body text-ink">
          <h1 className="text-title">Support</h1>
          <p>
            For a question, a problem or a correction, on the web or in the iPhone, iPad and Mac apps, write to{" "}
            <a href={`mailto:${SUPPORT_EMAIL}?subject=Aegis%20Terra`} className={LINK}>
              {SUPPORT_EMAIL}
            </a>
            .
          </p>
          <p>This address is not for emergencies. In an emergency, call your local emergency number.</p>
        </div>
        <section aria-labelledby="support-problem" className={PART}>
          <h2 id="support-problem" className={HEADING}>
            Reporting a problem
          </h2>
          <p>
            Say what you did, what happened, and which device and browser or app version you use. For an event, add its
            title or a link to it.
          </p>
        </section>
        <section aria-labelledby="support-event" className={PART}>
          <h2 id="support-event" className={HEADING}>
            A wrong or missing event
          </h2>
          <p>
            Events are shown as their sources report them, and only the source can correct its report. Each event links
            to its source, and{" "}
            <Link to="/sources" className={LINK}>
              Sources
            </Link>{" "}
            shows when each was last checked. If we show a report wrongly, write to us.
          </p>
        </section>
        <section aria-labelledby="support-privacy" className={PART}>
          <h2 id="support-privacy" className={HEADING}>
            Your message
          </h2>
          <p>
            We use your email address and message only to answer you and fix the problem. What the site and the apps
            keep is on{" "}
            <Link to="/privacy" className={LINK}>
              Privacy
            </Link>
            .
          </p>
        </section>
      </main>
      <SiteFooter />
    </div>
  );
}

export { SupportPage };
