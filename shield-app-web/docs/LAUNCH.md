# Web launch checklist

What must be true before strangers use the web app (ADR 22: the web launches first and gates the
API go-live, BACKLOG S3.9a). Written 2026-12-12 from the code on `main`. Items marked **owner** are
decisions or accounts only the owner can make; the rest are work for the web or backend session.

Nothing here creates an account, a key, a domain or infrastructure. Those wait for the owner.

## 1. Decide how the web reaches the API (owner, blocks the rest)

The web calls the API **same-origin** today: `src/lib/api/client.ts` has no base URL, and
`vite.config.ts` proxies `/v1` to a local API in dev and preview. The plan hosts the web on a
Cloudflare Worker (DECISIONS ADR 19 amendment, BACKLOG Phase 2) and the API on maat. Two ways to join
them:

- **A. The API on its own hostname, called cross-origin.** The backend already expects this:
  `ALLOWED_ORIGINS` is "set by the web client when it ships" (`backend/internal/config/config.go`).
  The web needs a build-time API base URL (a small change: the client, the live stream's
  `EventSource` and Ask's stream). The cluster's Traefik keeps each visitor's address, so the
  per-IP limits keep working.
- **B. The Worker proxies `/v1` to the API.** No web change, but every request then reaches the API
  from Cloudflare's addresses. The API limits by client IP (`echo.ExtractIPFromXFFHeader`, behind
  Traefik), so the request rate (20/s), the 8 live streams per address and Ask's turn limits would
  all apply to a handful of Cloudflare addresses shared by everyone. B also needs the API to trust
  `CF-Connecting-IP` from Cloudflare's ranges only, and the Worker to carry the long-lived live
  stream.

**Recommendation: A.** It is what the backend was built for, and it keeps the limits honest.

The same trap applies to the API's own DNS record: proxied through Cloudflare (orange cloud), every
visitor again arrives from Cloudflare's addresses. Either DNS only, or the API trusts
`CF-Connecting-IP` from Cloudflare's published ranges and nothing else.

## 2. Owner decisions and accounts

- [ ] **Web hostname and API hostname** (owner; BACKLOG S3.9a).
- [ ] **Cloudflare**: the Worker project, `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` as GitHub
      secrets, following Aaru's `web-deploy.yml` (beta on green `main`, production on manual
      dispatch).
- [ ] **Privacy page facts confirmed** (`/privacy`, VIEWS "Privacy"). It says: no accounts, no
      tracking, no ads, no cookies; the server sees the view and filters asked for, plus the network
      address, used only against overload and not stored; OpenFreeMap and Cloudflare see requests;
      notifications come only from the open tab. Each of those must still be true of the hosting
      chosen in 1. Check especially Cloudflare logging and anything that stores addresses.
- [ ] **Counting strangers.** The 10-strangers gate needs a count, but the privacy page promises no
      tracking. Pick one and say it on the privacy page in the same change: server-side request
      counts with nothing stored per person, Cloudflare's aggregate analytics, or people counted by
      hand from outreach.
- [ ] **Ask on or off at launch.** It shows only while the server has a model on (a key is set).
      Production keys, spend caps and naming the model on `/privacy` go together (ADR 40).
- [ ] **Flights feed key** (BACKLOG: "At web launch", the free adsb.lol key) or launch with flights
      off.

## 3. Web work that needs a hostname (do once 1 and 2 are settled)

- [ ] **API base URL** at build time, if 1 is A: the client, the live stream and Ask's stream; dev
      and preview keep the same-origin proxy.
- [ ] **`og:image` absolute** (`index.html`; it is root-relative until the public host exists, VIEWS
      W8).
- [ ] **`web-deploy.yml`** and the Worker config, after Aaru's, with the beta and production channels.
- [ ] **Security headers** from the Worker: a Content-Security-Policy that allows only the API host,
      `tiles.openfreemap.org` (tiles and fonts) and the page itself; `Referrer-Policy`,
      `X-Content-Type-Options`, `Permissions-Policy` (geolocation off: the app never asks for a
      location).
- [ ] **`robots.txt`** (owner: indexed from day one, or only after the first strangers) and a
      sitemap of the public pages (`/`, `/map`, `/countries`, `/sources`, `/privacy`).

## 4. Web work that can be done now

- [x] **An error page** in place of the router's default, which shows the raw error and an
      exclamation mark (`src/components/RouteError.tsx`, this change).
- [x] **Re-measure the landing page's weight** against its budget (initial JS ≤ 200 KB gzipped, PLAN
      W8): 156.9 KB gzipped across 21 files on 2026-12-13 (main at 9bf93be), up from 153 KB at W8;
      no MapLibre on `/`. Re-measure before launch.
- [ ] **A last accessibility pass** at 390 px and 1280 px across every section (axe runs in the e2e
      suite; this is the by-eye pass).
- [ ] **Browser check** on iOS Safari and Android Chrome at least, since most use is on phones.

## 5. Backend and infra (backend session; BACKLOG S3.9a)

Listed so nothing is forgotten; the backend session owns all of it, in `platform/infra`.

- [ ] `ALLOWED_ORIGINS` set to the web hostname (with 1 A).
- [ ] The API image, PostGIS with backups, sealed secrets, network policy, ingress and TLS.
- [ ] The `shield` alert group from `docs/alerts.md` added to the platform rules.
- [ ] The client address kept end to end (section 1), checked with a request from outside: the
      address the API logs is the visitor's, not a proxy's.
