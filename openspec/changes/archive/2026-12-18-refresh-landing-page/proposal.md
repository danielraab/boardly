# Proposal

## Why

The landing page was last refreshed for v1.0 (31 October). Since then Boardly has gained todos,
feeds and podcasts, sharing with view and edit access, CalDAV, offline copies of links,
attachments and locations in notes, Spotify in the media library, and data export and import.
The page mentions none of these. Two of its statements are now misleading: the dashboards entry
offers only public sharing, and the notes entry suggests that todos live inside notes.

## What Changes

- The hero tagline names todos as well: "Your everyday helper: start page, bookmarks, notes and
  todos, self-hosted." / "Dein Helfer für jeden Tag: Startseite, Lesezeichen, Notizen und Todos,
  selbst gehostet."
- The feature overview grows from 5 to 9 entries, which fill the 3-column grid in three rows, in
  this order:
  1. Dashboards (reworded: lists todos and feeds as widget content, and leaves sharing to entry 7)
  2. Favourites (adds offline copies)
  3. Notes (todo lists replaced by categories, photos, files and places)
  4. **Todos** (new)
  5. **Feeds**: news and podcasts (new)
  6. Radio, widened to stations, podcasts and Spotify playlists
  7. **Sharing** with people and groups, to view or edit, and public dashboards (new)
  8. Connected apps, shortened, with CalDAV added
  9. **Your data**: own server, no passwords, export at any time (new)
- The product sketch gets a todo widget. The bottom row next to the favourites tree shows a
  note (text lines, no checkboxes), a todo list and the media widget side by side ("option B" of
  the mock-up). On phones the media widget is left out so the sketch keeps its 2×2 layout.
- The sketch's accessible name names the todo list: "Illustration of a Boardly dashboard with
  favourites, links, a note, a todo list and a radio widget".
- All texts are in English and German. The reviewed wording is in the mock-up
  (https://claude.ai/artifact/R3SKk9pBbnyv4oC61Nu3as) and is repeated in design.md.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `landing-page`: the tagline requirement adds todos, the product sketch requirement adds a todo
  list and changes the note, and the feature overview requirement lists the 9 entries in their
  new order with scenarios for todos, feeds, sharing, connected apps (with CalDAV) and your data.

## Impact

- Frontend only: `frontend/src/features/landing/` (`features.ts`, `DashboardSketch.tsx`,
  `Landing.test.tsx`) and the `landing.*` and `features.*` keys in `frontend/src/locales/en.json`
  and `de.json`.
- No backend, API or route changes, so the OpenAPI documents are unaffected.
- Export and import are unaffected: no user data changes.
- `CHANGELOG.md` gets a "Changed" entry under Unreleased.
