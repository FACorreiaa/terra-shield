import type { ReactElement, ReactNode } from "react";

interface Listings {
  /** iPhone, iPad and Mac: one listing (universal purchase). */
  appStore?: string;
  googlePlay?: string;
}

/**
 * The stores' pages for the app. A store without one shows its badge muted, as coming soon.
 * Once Apple approves 1.0, add `appStore: "https://apps.apple.com/app/id6848247139"`.
 */
const LISTINGS: Listings = {};

interface BadgeProps {
  href: string | undefined;
  /** The store, and what its link does. */
  store: string;
  action: string;
  children: ReactNode;
}

/** A muted badge is no link and no disabled button: there is nowhere for it to go yet. */
function Badge({ href, store, action, children }: BadgeProps): ReactElement {
  if (href === undefined) {
    return (
      <li className="flex flex-col items-center gap-1.5">
        <span className="block opacity-45 grayscale">{children}</span>
        <span className="text-meta text-muted">
          <span className="sr-only">{store}: </span>
          Coming soon
        </span>
      </li>
    );
  }
  return (
    <li>
      <a
        href={href}
        aria-label={action}
        className="block rounded-sm hover:opacity-85 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-accent"
      >
        {children}
      </a>
    </li>
  );
}

/**
 * The apps' store badges: the stores' own artwork, unaltered, both 44 px tall. Google's file has
 * clear space around the badge, cropped here so the two read as one size.
 */
function StoreBadges({ listings = LISTINGS }: { listings?: Listings }): ReactElement {
  return (
    <ul aria-label="Get the app" className="flex flex-wrap items-start justify-center gap-x-5 gap-y-4">
      <Badge href={listings.appStore} store="App Store" action="Download Evenwatch on the App Store">
        <img src="/brand/app-store.svg" alt="" width={132} height={44} className="h-11 w-auto" />
      </Badge>
      <Badge href={listings.googlePlay} store="Google Play" action="Get Evenwatch on Google Play">
        <span className="block h-11 w-[147.7px] overflow-hidden">
          <img
            src="/brand/google-play.png"
            alt=""
            width={169}
            height={65}
            className="-m-[10.74px] h-[65.48px] w-auto max-w-none"
          />
        </span>
      </Badge>
    </ul>
  );
}

export { StoreBadges };
