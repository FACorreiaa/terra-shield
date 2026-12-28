# App Store submission (S4.1)

Drafted 2026-12-23 for the owner to review. The store text is in `shield-apple/fastlane/metadata/`; this file holds what
App Store Connect asks for by hand, and what still blocks a submission. Apple's definitions were read on 2026-12-23 from
its [privacy details](https://developer.apple.com/app-store/app-privacy-details/),
[age ratings](https://developer.apple.com/help/app-store-connect/reference/app-information/age-ratings-values-and-definitions/) and
[review guidelines](https://developer.apple.com/app-store/review/guidelines/) pages.

## 1. Store text

- **The folder is live, not a drafts folder.** While `fastlane/metadata/` exists, the `release` and `hotfix` lanes upload
  it and submit the build for review. Change the text here, not in App Store Connect: the next release overwrites it.
- One text serves iPhone, iPad and Mac, in `en-GB`, the app record's language. It describes the Apple app only, so it
  leaves out what only the web has (saved regions, alerts) and what no visitor can see (the widget, front line changes).
- `release_notes.txt` is the "What's New" text, which Apple requires for an update. Rewrite it for every release. fastlane
  leaves it out for a platform's first version, where Apple has none.
- `support_url.txt` points at `/support`, which must be live in production before a submission (section 4).
- The line about the replay record's start (13 December 2026) can go after 13 March 2027, when the record fills the
  90 days.
- When front line changes are switched on, update the review notes, which say the layer is off.

## 2. Privacy label

**Does the app collect data?** Yes. **Is any of it used to track?** No, for every type. **Is any of it linked to the
person?** No, for every type: there are no accounts, and nothing sent carries an identity.

| Data type | Why it applies | Purpose |
|---|---|---|
| Diagnostics → Crash Data | Sentry crash and error reports | App Functionality |
| Diagnostics → Performance Data | Sentry also reports app hangs (`enableAppHangTracking`) | App Functionality |
| Diagnostics → Other Diagnostic Data | The device model and system version sent with a crash report | App Functionality |
| Usage Data → Product Interaction | PostHog: installed, updated, opened, backgrounded. Ask: the view, filters, layers and open event sent with a question | Analytics, App Functionality |
| Usage Data → Other Usage Data | Sent with PostHog's counts: app version, device model, system version, language, region, time zone, screen size | Analytics |
| Identifiers → Device ID | PostHog's random number, made on the device and replaced by a reinstall | Analytics |
| User Content → Other User Content | The text of a question to Ask, which our server keeps for 24 hours and Anthropic receives. Apple names this type for free-form text | App Functionality |

S3.10 listed only crash data, product interaction and device ID. Ask's questions and app hangs were added on 2026-12-23.
So were the two "Other" rows: the Sentry and PostHog kits declare them in their own privacy manifests, and Xcode's privacy
report adds every manifest up, so the label should not say less.

**Not declared, and why:**
- **Location:** the app never asks for it. The map area it requests is the view, not where the person is.
- **Network address:** used to limit requests and not stored, so by Apple's definition it is not collected.
- **Search history:** place search is Apple's MapKit, and Apple says developers do not declare what Apple collects. Event
  search runs on the device.
- **Contact details, contacts, health, purchases, browsing history:** none.

The Settings switch does not change the label: data that is on by default is declared. The answers match `/privacy`;
change both together, and again when another AI provider is switched on (ADR 40).

**Privacy policy URL:** `https://evenwatch.facorreia.com/privacy`.

## 3. The other questions

| Question | Answer |
|---|---|
| Primary category | Weather, as the build says |
| Price | Free, no in-app purchases |
| Encryption | Only the system's own (`ITSAppUsesNonExemptEncryption = NO`) |
| Advertising identifier | Not used |
| Content rights | The app shows third-party content, and has the rights to it: `docs/sources-licensing.md` |
| Regulated medical device | No |
| EU trader status | Non-trader, as App Store Connect already says. The owner's legal declaration |

**Age rating.** Answer "No" or "None" to everything:
- User-generated content, messaging and chat, social media: no. Apple means people talking to each other; Ask talks to an
  AI model.
- Unrestricted web access: no. Links open in the browser.
- Advertising, gambling, contests, loot boxes, medical information, sexual content, profanity, drugs: none.
- **Realistic violence: none** (owner, 2026-12-23). The conflicts layer lists dates, places and numbers of deaths, with no
  images, so nothing depicts violence. If App Review disagrees, "Infrequent" makes the global rating 13+.

## 4. Before the first submission

**Owner**
- [x] **The support page live in production** (2026-12-23): `/support`, with the address the owner chose.
- [x] **Name and art** (2026-12-23): both App Store Connect records are renamed, and the owner cleared the name. Google's
      consumer terms claim no ownership of generated images; a work or school account may have other terms.
- [ ] **App Review contact:** typed into App Store Connect on both the iOS and the macOS version page, or set as the
      `REVIEW_*` repository secrets.
- [x] **EU trader status:** App Store Connect already lists the seller as a non-trader (read 2026-12-23).
- [x] **The countries to sell in** (2026-12-23): 174, everywhere but China mainland, which asks for a security assessment
      and an AI services declaration.
- [x] **The privacy label published** (2026-12-23), as in section 2.
- [x] **A gate on releases** (2026-12-23): the `app-store` environment on GitHub needs the owner's approval and accepts
      only `main`.

**Code**
- [x] **Ask's permission step** (2026-12-23, owner's wording). Guideline 5.1.2(i) wants explicit permission before personal
      data is shared with a third-party AI. The first question waits behind a notice that says what is sent and to whom,
      with Continue and Not now (DESIGN §10.9).
- [x] **Privacy manifest** (2026-12-23): `shield-apple/Shield/PrivacyInfo.xcprivacy`, matching section 2, with the declared
      reason for `UserDefaults`. Change the two together.
- [x] **A support link in the app** (2026-12-23): Settings → Contact us.

**Then**
- [x] **Screenshots** (2026-12-23): six each for iPhone (1320 × 2868, in the large slot; Apple reuses them for the medium
      one), iPad 13-inch (2064 × 2752) and Mac (2880 × 1800), uploaded in App Store Connect. A new set needs real data with
      the credits visible, or the Sample data badge (DESIGN §15), and does not lead with the conflicts layer (ADR 27).
      `fastlane/screenshots/` is a live switch too: create it only with the final images.
- [x] **The first release on iPhone and iPad** (live 2026-12-25): "Apple release", lane `hotfix`, version `1.0`. Not
      `release`: that one asks for a phased rollout, and Apple phases updates only, never an app's first version. Use
      `release` from 1.0.1 on.
- [ ] **The first release on the Mac:** submitted with 1.0 on 2026-12-23, but on 2026-12-28 the store still offered the Mac
      only the iPad app. Until a Mac version is live, release with platform `ios`, and send the Mac on its own with lane
      `hotfix` and platform `macos`, in case Apple counts its first version separately.
- [ ] **The store link on the website:** once 1.0 is live, add the listing in
      `shield-app-web/apps/web/src/features/landing/StoreBadges.tsx` and deploy the web to production.
- [ ] **External TestFlight** (S4.2), which has its own review.
