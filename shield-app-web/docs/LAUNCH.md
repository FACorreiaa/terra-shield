# Web launch checklist

What must be true before strangers use the web app (ADR 22: the web launches first). Written
2026-12-12 from the code on `main`, brought up to date 2026-12-13. Items marked **owner** are
decisions or accounts only the owner can make; the rest are work for the web or backend session.

## 1. How the web reaches the API (settled)

**The API has its own hostname, `https://shield-api.facorreia.com` (owner, 2026-12-12), and the web
calls it cross-origin.** The API's `ALLOWED_ORIGINS` names the web's addresses.

- A deployed build gets the API's origin from `VITE_API_BASE_URL` (set in `web-deploy.yml`, read in
  `src/lib/api/base.ts`). Unset, as in dev, preview and tests, `/v1` is same-origin and the Vite
  server passes it on.
- **Only send the API headers its CORS list names** (`corsConfig` in
  `backend/internal/server/server.go`: `Accept`, `If-None-Match`, `Last-Event-ID`, `Content-Type`),
  and only read response headers it exposes. Anything else works in dev and fails on the hosted site.
- The site's host must not pass `/v1` to the API instead. The API limits by client address, so every
  visitor would share the limits of a few Cloudflare addresses. For the same reason the API's DNS
  record must never be proxied through Cloudflare. It can't be today: `facorreia.com` is not a
  Cloudflare zone.

Checked 2026-12-13 with the built site on `wrangler dev` and a local API with CORS on: the landing
page, map, event, country, sources, saved regions, replay, heat, flights, Ask and the live stream all
work, and the policy blocks nothing.

## 2. Owner decisions and accounts

- [x] **The privacy page says the network address isn't stored. On the cluster it was,** until
      LuminaVaultInfra #781 merged (2026-12-14): it turns off Traefik's access log, which kept every request's
      client address and full path (for Shield, the map area and filters) and went to Grafana Cloud
      through Alloy. The API's own log keeps neither.
- [x] **"The site and our server are delivered through Cloudflare"** (`/privacy`) was half true: the
      API is not behind Cloudflare. It now names only the site.
- [x] **The web's address:** `https://aegis.facorreia.com` (owner, 2026-12-13), the beta at
      `https://aegis-terra-beta.pages.dev`. The domain's DNS stays at Namecheap, so the site is on
      Cloudflare Pages: a Worker takes a custom domain only from a Cloudflare zone. Changing the
      address later would reset visitors' saved regions, filters and alerts, which live in the
      browser per address.
- [x] **Connect the address** (done 2026-12-16, live with its certificate), in this order: 1. Cloudflare: Workers & Pages → `aegis-terra` → Custom domains → add `aegis.facorreia.com`. 2. Namecheap: a CNAME record, host `aegis`, value `aegis-terra.pages.dev`. Before step 1 it
      would answer with a 522 error.
- [x] **Move to the new name's address**, `https://evenwatch.facorreia.com` (owner, 2026-12-23).
      Saved regions, filters and alerts live in the browser per address, so visitors of the old one
      start fresh on the new one.
  - [x] Cloudflare Pages custom domain on `aegis-terra`, then the CNAME `evenwatch` at Namecheap.
        The Pages projects keep their names.
  - [x] `ALLOWED_ORIGINS` on the API names the new address (LuminaVaultInfra #870).
  - [x] A production web deploy with the new name, and the homepage card's name, link and icon.
  - [x] `aegis.facorreia.com` redirects (301) to the new address, path and query included, so shared
        `/e/<id>` links and older apps' privacy and support links keep working. A `_redirects` file
        can't match on the hostname, so it has a Pages project of its own, `aegis-redirect`, with
        the files in `hosting/aegis-redirect`. Uploaded by hand: `wrangler pages deploy
        hosting/aegis-redirect --project-name=aegis-redirect --branch=main`.
  - [ ] The old origin leaves `ALLOWED_ORIGINS`.
- [x] **Cloudflare token:** `CLOUDFLARE_API_TOKEN` needs Cloudflare Pages: Edit (and Account
      Settings: Read). Without it the first beta deploy failed on 2026-12-14
      ("Authentication error [code: 10000]"). Editing the token's permissions keeps its value, so the secret stays as it is.
- [x] **Delete the first beta** (done 2026-12-16; infra #789 dropped it from `ALLOWED_ORIGINS`), the Worker `aegis-terra-beta` on `workers.dev`: its address carries
      the account's name, and nothing updates it any more.
- [x] **Counting strangers:** by hand, from outreach (owner, 2026-12-16): a stranger counts once
      they say they used it, on the weekly demand scoreboard. Alongside it, the API counts browsers
      once a day without storing an address (ADR 42, terra-shield #160; owner said yes 2026-12-16),
      and the privacy page says so under "What our server sees". It counts browsers, not people:
      the owner's own visits are in it, so it never replaces the hand count.
- [x] **Ask at launch:** on, Anthropic only, at most $2 a day (owner, 2026-12-12). `/privacy` names
      the model by itself, from what the server has on.
- [ ] **Flights feed key** (BACKLOG: the free adsb.lol key, `AIRCRAFT_FEED_KEY`), or launch on the
      keyless quota of 500 requests a day for everyone together.

## 3. Hosting

- [x] **API address at build time**, for the typed client, the live stream and Ask's stream.
- [x] **Two Cloudflare Pages projects,** `aegis-terra` and `aegis-terra-beta`, static files only. The
      workflow creates each on its first deploy.
- [x] **`web-deploy.yml`:** the beta when "CI web" passes on `main`, production by hand from `main`.
      A `workflow_run` workflow runs only from `main`, so its first real run is after the merge.
- [x] **Security headers** (`apps/web/hosting/headers.ts`, written to `dist/_headers`): a
      Content-Security-Policy that allows the site itself, the API and the tile host;
      `Permissions-Policy`, `Referrer-Policy`, `Strict-Transport-Security`, `X-Content-Type-Options`.
      `vp preview` sends the same ones, so the e2e suite runs under the policy.
- [x] **`og:image` absolute** (`index.html`), on the production address.
- [x] **`robots.txt`** and a sitemap of the public pages (`/`, `/map`, `/countries`, `/sources`,
      `/privacy`, `/support`): indexed on `https://evenwatch.facorreia.com` only (until 2026-12-23,
      `https://aegis.facorreia.com`). Both
      `pages.dev` addresses send `X-Robots-Tag: noindex` (`hosting/headers.ts`).
- [x] **Smoke test on the real addresses** at 390 and 1280 px, with the browser console open
      (2026-12-16: landing, map, sources, privacy and replay; every API call 200, no console errors).

## 4. Web work that can be done now

- [x] **An error page** in place of the router's default, which shows the raw error and an
      exclamation mark (`src/components/RouteError.tsx`, this change).
- [x] **Re-measure the landing page's weight** against its budget (initial JS ≤ 200 KB gzipped, PLAN
      W8): 157.3 KB gzipped across 21 files on 2026-12-16 (main at 11f3383, the JS a browser loads
      for `/`), after 156.9 KB on 2026-12-13 and 153 KB at W8; still no MapLibre on `/`.
- [x] **A last accessibility pass** at 390 px and 1280 px across every section (axe runs in the e2e
      suite; this is the by-eye pass). Done 2026-12-16 on the live site at phone and desktop size:
      landing, map, countries, sources, saved regions, settings, Ask and privacy. Found and fixed: on a short phone (iPhone SE, 375 × 568 with Safari's bars) the
      map's zoom out sat under the sheet and could not be pressed, and on an iPhone 15 the map's
      credit covered the bottom of the control column. The column now ends above the sheet and the
      credit, and scrolls inside itself when short (`map.spec.ts` checks it at iPhone SE size).
      Noted, not changed: at world view on a phone the globe's clusters overlap each other, and a
      link straight to `/countries` opens with the sheet collapsed, so the list is one drag away.
- [ ] **Browser check** on iOS Safari and Android Chrome at least, since most use is on phones.
      Engines checked 2026-12-16 against the live site: WebKit as iPhone SE and iPhone 15, Chromium
      as a Pixel 7, desktop WebKit and Chromium at 1280 px. Every section loads, every API call
      answers, and no page logs an error (Safari's CSP warning seen there comes from the test
      tool's screenshots, not the site). Still to do on a real iPhone: the full-height sheets
      (Settings, Sources) are translucent, and test WebKit drew them without their blur, so the map
      and its credit showed through the text. If a real iPhone does the same, the large detent
      becomes opaque.

- [x] **Front line changes (Ukraine) stay off in production until VIINA answers** (spec §6.6). The web
      shows the layer only while `/v1/sources` lists `viina` as enabled, and the backend keeps that source disabled in
      production (`FRONT_LINE_ENABLED`), so switching it on needs no web release.

## 5. Backend and infra (backend session; BACKLOG S3.9a)

Listed so nothing is forgotten; the backend session owns all of it, in `backend/` and
`platform/infra`.

- [x] **The API live** at `https://shield-api.facorreia.com` since 2026-12-13.
- [x] **`ALLOWED_ORIGINS`** set to both web addresses, the beta's and production's (infra #770).
- [x] **`Date` added to the CORS `ExposeHeaders`.** Replay reads it to correct a visitor's wrong
      clock (#139). Hidden, the correction silently never happens on
      the hosted site. Written in #143; the deployed API image includes it, and Replay's
      `recordedSince` (#148) since 74cc685 (infra #780, 2026-12-16).
- [x] The `shield` alerts provisioned (2026-12-16: 44 rules, Shield's 4 among them; test messages
      reached Telegram, Slack and email).
- [x] The client address kept end to end (section 1): the address the API limits by is the
      visitor's, not a proxy's. Seen 2026-12-16 in the visitor count, which reads the same address:
      two machines on different networks counted as two, a repeat visit as none.
