# Tasks

Load the `frontend-design` skill before changing anything under `frontend/`.

## 1. Texts and feature list

- [x] 1.1 Update `landing.hero.tagline` and `landing.sketch` and replace the `features.*` keys in `frontend/src/locales/en.json` and `de.json` with the 9 entries from design.md (add `todos`, `feeds`, `sharing`, `data`); verify `pnpm check` (i18n key parity) passes
- [x] 1.2 Extend `FeatureId` and the `features` list in `frontend/src/features/landing/features.ts` to the 9 ids in the order of design.md, with the `ListChecks`, `Rss`, `Users` and `ShieldCheck` icons; verify `pnpm exec tsc --noEmit` passes
- [x] 1.3 Update `Landing.test.tsx`: the new English tagline, the 9 titles in order, and text checks for todos, feeds, sharing, connected apps (Karakeep, Linkwarden, MoeMemos, Floccus, CalDAV) and your data; add a test that renders the German locale and checks the German tagline; verify with `pnpm exec vitest run src/features/landing`

## 2. Product sketch

- [x] 2.1 Change `DashboardSketch.tsx`: put the links panel and a 3-column bottom row (note, todos, media) in the 8 columns next to the favourites panel from `sm` up, and keep 2×2 (favourites, links, note, todos) on phones with the media panel hidden below `sm`; verify visually at 320px, 640px, 768px and 1280px in the White and Black themes
- [x] 2.2 Turn the note panel's checkbox rows into text bars and add a `TodoPanel` with round priority-coloured checkboxes, date chips and a faded done row, using only theme tokens and the existing staggered animation; verify visually against the mock-up (Sketch "B") in at least one light and one dark theme
- [x] 2.3 Update the sketch test for the new accessible name ("…a note, a todo list and a radio widget"); verify with `pnpm exec vitest run src/features/landing`

## 3. Docs and checks

- [x] 3.1 Add a "Changed" entry under Unreleased in `CHANGELOG.md` saying that the landing page now presents todos, feeds, sharing, connected apps with CalDAV and data ownership, with a todo list in its sketch; verify the entry is there
- [x] 3.2 Run the frontend checks and tests once (`cd frontend && pnpm check && pnpm exec tsc --noEmit && pnpm test`) and verify they pass; no backend code changed, so the backend suite is not run

## Workflow follow-up

- Archive the change with `/opsx:archive`, which syncs the `landing-page` delta into `openspec/specs/`.
