# Sources: licensing, cadence, limits

Checked 2026-11-16 against each source's live endpoint. Shown in-app on the Sources & attribution screen
(S3.7) from `/v1/sources`, whose license, attribution, coverage line, terms page (`termsUrl`) and publishing
cadence come from each adapter's `Info()`. A terms page is listed only once verified live: GDACS
(`termofuse.aspx`), NASA EONET and FIRMS (Earthdata's data use guidance), NOAA (`weather.gov/disclaimer`) and UCDP
(the download page) were checked on 2026-11-19, MeteoAlarm and USGS on 2026-12-23 (see the notes). adsb.lol (live flights) is listed too, registered by the API rather than the worker, with `onDemand: true`: it is fetched only while someone views the layer.

| Source | Feed used | License | Attribution | Publishes | Shield polls | Conditional GET |
|---|---|---|---|---|---|---|
| USGS | `earthquake.usgs.gov/.../summary/2.5_day.geojson` | Public domain (U.S. Government work) | U.S. Geological Survey | every minute | 60 s | ignored; Last-Modified compared client-side |
| EMSC (ADR 34) | `www.seismicportal.eu/fdsnws/event/1/query?format=json` (past day, 27–72°N 32°W–48°E, M2+) | CC BY 4.0, commercial use allowed (`seismicportal.eu/terms.html`, checked 2026-11-26; may change without notice) | EMSC-CSEM SeismicPortal | within minutes | 2 min | none sent (ETags not shown to follow content) |
| GDACS | `www.gdacs.org/xml/rss.xml` (+ `gdacsapi/api/polygons/getgeometry` for Orange/Red) | CC BY 4.0 (European Union) | GDACS (UN + European Commission) | every few minutes | 5 min | ETag → 304 |
| NASA EONET | `eonet.gsfc.nasa.gov/api/v3/events?status=all&days=30`, plus `?status=open&category=volcanoes` | Public domain (NASA) | NASA EONET | minutes to days, per upstream | 10 min | none (store skips unchanged) |
| NASA FIRMS | `firms.modaps.eosdis.nasa.gov/data/active_fire/*-viirs-c2/csv/*_Global_24h.csv` | NASA open data, no restrictions | NASA FIRMS | per satellite pass (~3 h NRT latency) | 15 min | ignored; HEAD + ETag |
| Meteoalarm | `feeds.meteoalarm.org/api/v1/warnings/feeds-<country>` | Terms equivalent to CC BY 4.0, plus the conditions in the note below | EUMETNET – MeteoAlarm | per national service | every index every 3 min; a full feed when its index changes, and at least every 6 min (the Netherlands 30), ADR 44 | none sent |
| NOAA Tsunami Warning Centers | `www.tsunami.gov/events/js/previous.js` (last 40 messages) + each message's CAP and bulletin text | Public domain (U.S. Government work) | NOAA/NWS Pacific and National Tsunami Warning Centers | on each earthquake that could cause a tsunami; updates about hourly | 60 s | Last-Modified |
| UCDP Candidate Events | `ucdp.uu.se/downloads/candidateged/GEDEvent_v<YY>_0_<M>.csv`, the months that can hold an event of the last 90 days (no token; the API needs one) | CC BY 4.0, citation required: Hegre, Croicu, Eck and Högbladh (2020), "Introducing the UCDP Candidate Events Dataset", *Research & Politics* | Uppsala Conflict Data Program | monthly, around the 20th, for the month before | 6 h | none (each file read in full; the store skips unchanged) |
| adsb.lol (live flights, ADR 28) | `api.adsb.lol/v2/point/<lat>/<lon>/<NM>` per 5° cell, on demand from the API | ODbL 1.0 (share-alike on any database published from it; Shield publishes none, positions are cached for seconds) | "© adsb.lol contributors", in every `/v1/aircraft` answer | continuously (positions under 60 s old) | at most once a minute per cell, 450 a day (one every 3.2 min after a burst of 12) | none |
| Wikidata (military bases, ADR 29) | `query.wikidata.org/sparql`, one SPARQL query per installation class (16) | CC0 1.0 (no attribution required; Shield credits it anyway) | "Wikidata", in every `/v1/bases` answer, and a link to each item | edited continuously by volunteers | weekly, all 16 classes in one poll | none (the layer is replaced whole) |
| Wikidata (historic sites, ADR 30) | `query.wikidata.org/sparql`, one SPARQL query per class (119, plus the 16 base classes) and one for World Heritage Sites | CC0 1.0 (no attribution required; Shield credits it anyway) | "Wikidata", in every `/v1/historic` answer, and a link to each item | edited continuously by volunteers | weekly | none (the layer is replaced whole) |
| National Weather Service alerts (ADR 31) | `api.weather.gov/alerts/active?status=actual` | Public domain (U.S. Government work; `weather.gov/disclaimer`: do not claim it, imply endorsement, or present modified content as official) | National Weather Service (NOAA), and a link to the issuing office | as each office issues them | 60 s | ETag → 304 |
| USGS volcano alert levels (ADR 35) | `volcanoes.usgs.gov/vsc/api/volcanoApi/geojson` (every US volcano) + `/elevated` (when the level began) | Public domain (USGS-authored; `usgs.gov/information-policies-and-instructions/copyrights-and-credits`, credit requested) | U.S. Geological Survey Volcano Hazards Program | per notice, daily for an erupting volcano | 5 min | none sent (no validators) |
| Washington VAAC volcanic ash (ADR 38; on by the owner's call, see note) | `www.ospo.noaa.gov/products/atmosphere/vaac/messages.html` + each linked IWXXM file (`volcanoes/xml_files/FVXXnn_YYYYMMDD_HHMM.xml`) | Public domain (U.S. Government work, 17 U.S.C. §105; see note) | NOAA/NESDIS Washington Volcanic Ash Advisory Center | per advisory: about every 6 hours per erupting volcano | 10 min; each file once | none sent (no validators) |
| NHC/CPHC cyclone forecasts (ADR 32) | `www.nhc.noaa.gov/CurrentStorms.json` + each storm's `gis/forecast/archive/<id>_5day_<adv>.zip` | Public domain (U.S. Government work; `weather.gov/disclaimer`) | NOAA National Hurricane Center and Central Pacific Hurricane Center, and a link to the storm's page | per advisory: every 6 hours per storm, every 3 under watches or warnings | 2 min; each archive once per file time | ETag → 304 on the list |
| JMA typhoon forecasts, RSMC Tokyo (ADR 37) | `www.data.jma.go.jp/developer/xml/feed/extra.xml` (every minute; holds at least 10 min) + `extra_l.xml` (hourly; a few days) + each `…_VPTW6n_….xml` data file, fetched once | Public Data License 1.0, compatible with CC BY 4.0 (`jma.go.jp/jma/en/copyright.html`). JMA's notes for the XML (`xml.kishou.go.jp/considerationforxml.pdf`, 2020-09-01): redistribution unrestricted in principle; no forecast value may be changed (a forecasting service needs a licence, Meteorological Service Act art. 17); unit conversion, extraction and explanation are allowed; edited content must say so. Over 10 GB a day blocks the IP | "Based on Japan Meteorological Agency typhoon information (cone drawn by Evenwatch from JMA's forecast circles)", and a link to JMA's typhoon map | every 3 hours per storm, hourly near Japan | 60 s; the long feed hourly | ETag/Last-Modified → 304 on both feeds |
| VIINA front line changes (ADR 43; off in production, see note) | `raw.githubusercontent.com/zhukovyuri/VIINA/main/Data/control_latest_<year>.zip` (a Git LFS pointer) + the object from `media.githubusercontent.com` when its oid changes; `gn_UA_tess.geojson` (place cells) | ODbL 1.0 (share-alike: Shield's derived window is offered under ODbL too); cells' names from GeoNames, CC BY 4.0 | "Contains information from VIINA, which is made available here under the Open Database License (ODbL)." and Zhukov and Ayers (2023), VIINA 2.0; built from DeepStateMap and UAControlMap | daily, about 05:30 UTC | 1 h (two small reads; the 36 MB release only when it changes) | the LFS oid, checked against the download's SHA-256; ETag on the cells |
| NWS forecast zones | `www.weather.gov/source/gis/Shapefiles/WSOM/z_16ap26.zip` (pinned, SHA-256) | Public domain (U.S. Government work) | National Weather Service | when zones change | loaded by `migrate` | — |
| NWS fire weather zones | `www.weather.gov/source/gis/Shapefiles/WSOM/fz16ap26.zip` (pinned, SHA-256) | Public domain (U.S. Government work) | National Weather Service | when zones change | loaded by `migrate` | — |
| NWS counties | `www.weather.gov/source/gis/Shapefiles/County/c_16ap26.zip` (pinned, SHA-256) | Public domain (U.S. Government work) | National Weather Service | when counties change | loaded by `migrate` | — |

Notes:

- **VIINA** (ADR 43) is ODbL, but its DeepStateMap and UAControlMap columns are its coding of two proprietary
  maps, and those are the only columns Shield uses (option A, owner 2026-12-19; VIINA's own majority column flips
  back within two weeks 92% of the time). DeepStateMap's licence (`deepstatemap.live/license-en.html`, read
  2026-12-16) lets anyone show its images and text with a credit, but forbids passing its API on to third parties.
  Whether VIINA's place-by-place coding of it may be shown publicly is unconfirmed, so the layer is off in production
  (`FRONT_LINE_ENABLED` unset) until VIINA confirms in writing; the owner may also ask DeepStateMap. The release
  sits in Git LFS, whose bandwidth is billed to VIINA's account, so Shield reads the 133-byte pointer hourly and
  downloads the object only when its oid changes (about once a day).
- **GDACS** requires credit: "reuse is allowed, provided appropriate credit to GDACS is given".
- **EONET** re-publishes other agencies' events; each event links to its upstream (IRWIN, Smithsonian GVP, ...).
  Upstreams Shield ingests directly are dropped (ADR 5), except volcanoes GVP also lists (Fuego names GDACS among
  seven upstreams). The 30-day window filters on observation dates, and a volcano's only observation is its
  eruption's start, so open volcanoes come from the open list (32 on 2026-11-26, about 20 KB) and resolve, at the
  poll, once they leave it (EONET's closed date reaches Shield only when the eruption began inside the window). An
  empty list, or one that would end more than a third of the stored volcanoes at once, resolves nothing. GVP links
  are upgraded to https.
- **Washington VAAC** (checked 2026-12-02): no NOAA or NESDIS page states terms for these advisories.
  `noaa.gov/disclaimer` covers only links to outside sites; `nesdis.noaa.gov` states none; `ospo.noaa.gov`'s home page
  answered 403 to a page fetch. They are a work of NOAA staff, so public domain under 17 U.S.C. §105, read with the
  conditions NOAA's National Weather Service sets for its own products (`weather.gov/disclaimer`): do not claim it,
  imply endorsement, or alter it and present it as official; no NOAA or NWS logo. That is Shield's reading, not
  NOAA's word. The source was off from 2026-12-03 until NOAA confirmed in writing; on 2026-12-12 the owner switched
  it on, accepting the risk. NOAA has **not** confirmed: if it answers with other terms, follow them.
- **FIRMS** public 24 h files need no MAP_KEY. The MAP_KEY API (area queries, archives) is not used.
  Suomi NPP's file was empty on 2026-11-16 (last modified 2026-11-12); NOAA-20 and NOAA-21 carry ~80k rows/day each.
- **Meteoalarm** warning areas arrive as inline CAP polygons or as codes. Codes are drawn from MeteoAlarm's own
  geocodes file and alias list (Redistribution Hub, `gitlab.com/meteoalarm-pm-group/documents`, CC BY 4.0, pinned
  to the 2026-11-13 commit; no token). Its terms add one condition to CC BY: modified information must be
  redistributed alongside the unmodified original. Shield keeps the source's own severity verbatim next to the
  derived one (ADR 2) and links every warning to MeteoAlarm. National members may add their own terms; check
  before the external TestFlight.
- **MeteoAlarm's terms** (`meteoalarm.org/en/live/page/terms-and-conditions`, read 2026-12-23; the page needs
  JavaScript, so a plain fetch finds no text). Section 5 allows use and redistribution "under terms equivalent to" CC BY
  4.0, and nothing in it forbids charging. It adds conditions. How Shield stands on each since ADR 44:

  | Condition | Shield |
  |---|---|
  | Modified information goes out with the unmodified original | Severity is kept verbatim (ADR 2); other fields not reviewed |
  | Name the source as "EUMETNET – MeteoAlarm" when covering several countries | Worded so in `/v1/sources` |
  | Name the national service when covering one country | Yes: "Issued by" in a warning's details, on the web and in the Apple apps |
  | Show the time of issue | Partly: a warning's details show it as an observed or updated time, not labelled as the time of issue |
  | Link to `www.meteoalarm.org` | Yes |
  | Delay under 5 minutes on average and never over 10 | Yes by design (ADR 44): at most about 6 minutes for a warning that starts today or tomorrow, and about 9 for a later one, which the indexes leave out. **Except** a Dutch warning that starts after tomorrow, which can take about 33 |
  | Publish the time-delay disclaimer word for word | Yes: MeteoAlarm's row on the Sources screens, web and Apple |

  The disclaimer: "Time delays between this website and the www.meteoalarm.org website are possible. For the most
  up-to-date awareness information as published by the participating National Meteorological and Hydrological Services,
  please refer to www.meteoalarm.org."
- **USGS** (`usgs.gov/information-policies-and-instructions/copyrights-and-credits`). The site answers 403 to scripts, so
  this was read on 2026-12-23 from the Internet Archive's copy of 2026-12-22: "USGS-authored or produced data and
  information are considered to be in the U.S. Public Domain." It does not mention commercial use; that it is allowed is
  Shield's reading of public domain. Third-party material on USGS sites can be copyrighted, and the USGS identifier (its
  logo) is trademarked, so Shield does not use it.
- **Tsunami** (ADR 25): the Atom feeds (`PHEBAtom.xml`, `PAAQAtom.xml`) hold only each center's latest message, and
  a center sends several products per round (Kamchatka 2025: Hawaii, Guam, American Samoa and the Pacific threat
  message within minutes), so Shield reads `previous.js`, the data file behind tsunami.gov's own list of recent
  messages. It is not a documented API: if its format changes the poll fails and the staleness alert fires. Only
  paths on tsunami.gov's events tree are fetched from it. PTWC's international threat messages say they are "issued
  for information only … meant for national authorities"; Shield stores them as forecasts, labelled as guidance,
  and never counts them as official-warning coverage.
- **Excluded** (non-commercial terms): Open-Meteo, RainViewer (ADR 11).
- **Smithsonian GVP, read directly: not used** (checked 2026-11-26 on `volcano.si.edu/gvp_termsofuse.cfm`). The
  Weekly Volcanic Activity Report and the Volcanoes of the World database are "a product of employees of the
  United States" (no copyright), but the site's terms forbid commercial use without the Smithsonian's written
  permission, and its pages sit behind a bot check (scripted requests get 403; the weekly RSS file does load).
  Shield reaches GVP's open eruptions through NASA EONET instead. Permission would be the owner's to request.
- **Other cyclone centres: not used** (checked 2026-12-02; BACKLOG item 1). None grants redistribution for a
  public app. The bulletins NOAA mirrors on the GTS (`tgftp.nws.noaa.gov/data/raw/wt/`) keep their issuer's
  terms, so the mirror is no way around them. GDACS keeps covering these basins with impact events. Permission is
  the owner's to request; the drafts are kept outside the repo.
  - **Australian Bureau of Meteorology** (TCWCs Perth, Darwin, Brisbane). `bom.gov.au/copyright`: content not
    marked CC BY is for "personal use, or use within your organisation. You must not supply it to any other
    person or use it for any commercial purpose." The anonymous FTP carries the same terms, and "Users intending
    to publish Bureau data should do so as Registered Users" (paid). The data would suit: Technical Bulletins
    (IDW27600, IDQ20018, IDQ20069, IDD20020, IDD20021) to +120 h with 10-minute winds and a location accuracy per
    point (a cone), and CXML bulletins (IDQ65255–65257, IDW60350–60352, IDD65441–65442). The site answers 403 to
    automated fetches.
  - **Météo-France, RSMC La Réunion.** The Licence Ouverte covers only files on `meteo.data.gouv.fr`, which has no
    cyclone forecasts (only the 1987–2026 best-track CSV). `meteofrance.com/droits-de-reproduction` grants
    "un droit d'usage privé, individuel et personnel" and forbids repeated, systematic extraction. Data: WTIO30
    FMEE (English; WTIO31 is the same in French) to +72 h with 10-minute winds and 28/34 kt radii, an outlook to
    96 h, no cone; the website's cone comes from a private, token-gated endpoint. Needs written permission.
  - **IMD, RSMC New Delhi.** `rsmcnewdelhi.imd.gov.in/copyright-policy.php`: no reproduction "without due
    permission"; IMD's RTI page: weather data "are copyrighted and priced". Advisories are PDFs only (to +120 h,
    3-minute winds, a cone only as a graphic); the GeoJSON behind `dss.imd.gov.in`'s map is undocumented and was
    stale. Needs permission and a stable feed.
  - **Fiji Meteorological Service, RSMC Nadi.** `met.gov.fj` says "All Rights Reserved" and publishes no terms.
    Data: WTPS11–13 NFFN advisories to +48 h with 10-minute winds and quadrant gale radii; the cone is only an
    image. Needs written permission.
  - **MetService, TCWC Wellington** (south of 25°S). Its Data Access Policy lists the TCWC's tropical cyclone
    advisories as open access, "freely available with no restrictions on use", but its web terms forbid resupply
    and automated access. WTNZ41 NZKL gives +12/+24 h positions only, no cone. Small gain; written confirmation
    first.
