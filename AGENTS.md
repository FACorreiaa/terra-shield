# Shield

A map of natural hazards, published as **Evenwatch**. `README.md` has the layout. Decisions are in `docs/DECISIONS.md` and the work list in `docs/BACKLOG.md`. Before you work on Android, read `shield-android/CLAUDE.md`; for the web app, `shield-app-web/AGENTS.md`.

<!-- ui-rules:shared -->

## UI/UX rules

These rules override default template patterns and win over this repo's `DESIGN.md`, except where a rule allows the repo's own choice. Prefer calm, restrained, utility-first interfaces over decorative chrome.

- **Tokens only:** Use semantic design tokens for color, spacing and type. NEVER hardcode hex values, arbitrary paddings or unapproved font weights in components.
- **No starter-kit look:** Do NOT default to purple-pink/blue gradients, Inter/Roboto/Manrope/DM Sans unless configured by this repo, or one corner radius on every element. Define distinct surface, border and interactive radii.
- **Stop boxing everything:** NEVER nest bordered boxes inside bordered cards. Use whitespace, typography and hairline dividers first. Keep thick single-sided colored borders for real alerts and callouts.
- **Cut badge and icon noise:** No decorative tinted pills, static "LIVE" dots, or "NEW"/"BETA"/"AI" chips on headings. No icons in translucent tinted squares on every row or card. No emojis in headings, nav labels or buttons.
- **Typography discipline:** Use sentence case for headings, buttons and tabs. NEVER add tiny all-caps eyebrow labels above headings, monospace fonts on non-developer labels, or bold sans headlines with one italic serif accent word.
- **Tight, specific copy:** Use concrete verbs on buttons ("Save invoice", "Delete account"), never "Submit" or "Continue". No subtitles under obvious nav items, no paragraphs explaining self-evident charts or tables, no strings of `·` separators.
- **No gratuitous gamification:** No confetti, streak shaming, points or celebratory banners unless explicitly requested.
- **Contrast:** At least 4.5:1 for normal text and 3:1 for large text, icons and control borders, in every theme the app has.

Before finishing UI work:

- Confirm no new hardcoded colors, arbitrary spacing or mixed-era APIs.
- Confirm empty, loading, error, offline (mobile) and long-text states exist.
- Confirm icon-only controls have accessibility labels and targets meet the platform minimum.
- Report which states and breakpoints you could not verify visually.

<!-- /ui-rules:shared -->

## Handoff

Any laptop or session must be able to continue from GitHub alone. Nothing may depend on resuming an old chat.

**When you start:** run `git fetch`, read `docs/HANDOFF.md`, then look for work that is not on `main` yet: `gh pr list` (drafts are included) and `git branch -r --sort=-committerdate | head`. For work on a branch, that branch's `docs/HANDOFF.md` is newer than the one on `main`.

**While you work:**

- Push your branch after each finished step, and update your section of `docs/HANDOFF.md` in the same push. Do not leave it for the end: a session can stop without warning.
- Open a draft pull request at the first push, so the next session finds the branch.
- You may push your own feature branch and open its draft pull request without asking (owner, 2026-12-29). That covers nothing else: never force-push, never push to `main`, and ask before you merge, release or deploy.
- Unfinished work is pushed too. Say in the handoff what is unfinished and which tests did not run.
- Edit only your own section. Remove it once the work is merged and nothing is left.
- This repo is public: no secrets, personal details or private infrastructure.

**Android parity:** `shield-android/docs/parity-checklist.md` lists what the iPhone app does. Tick a row only when a named test or flow asserts it, or a recorded side-by-side check with the iPhone passed. A change to the iPhone app that someone would notice adds a row or opens one again.
