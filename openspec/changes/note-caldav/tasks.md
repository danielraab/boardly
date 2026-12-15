# Tasks

## 1. Database and store

- [x] 1.1 Add migration `0041_note_caldav.sql` with:
  - the note columns `uid`, `dav_name`, `ical_extra`, `dav_revision`, `journal_date`, `journal_time` and `journal_tz`, with the backfill;
  - the unique indexes on `(user_id, uid)` and `(user_id, COALESCE(category_id, ''), dav_name)`;
  - `note_flags.dav_revision` and `note_categories.dav_revision`;
  - the `note_dav_tombstones` and `note_dav_pruned` tables, and `users.notes_dav_share_revision`;
  - the triggers from design.md.

  Verify with a migration test on a database with notes, shared notes and categories.
- [x] 1.2 Give every note write (web, API, Memos, Karakeep, widgets, merges, CalDAV, category deletion) a new revision, write tombstones for deletes, category changes, renamed resources and archiving (with the viewer), and keep resource names free of clashes on category changes. Verify with store tests for each kind of write.
- [x] 1.3 Raise `notes_dav_share_revision` for every user whose access to others' notes or categories changes: share added or removed, level changed, group joined or left, account deleted. Verify with store tests per case.
- [x] 1.4 Keep the UID, resource name, calendar data and journal start through every web and API write. Verify with store tests that edit, pin, archive and merge such a note.
- [x] 1.5 Extend the daily tombstone cleanup to `note_dav_tombstones`, recording removed revisions in `note_dav_pruned`. Verify with a job test.

## 2. App tokens

- [x] 2.1 Accept `noteScope` and `rootCategoryId` for `caldav` tokens on create and edit, with `invalid_request` and `invalid_root_category`, and return them in the token list. Verify with HTTP tests for every scenario of the `app-tokens` delta.
- [x] 2.2 Build the note scope (`notes.Scope`) from a `caldav` token's note scope and `includeShared`, and make sure the scope `none` reaches no notes. Verify with tests for an old token, a root category and shared items on and off.
- [x] 2.3 Update the token schemas in `backend/internal/httpapi/openapi/boardly.yaml` (`noteScope` and `rootCategoryId` for `caldav`). Verify with `TestOpenAPIDocumentsMatchRoutes` and by reading the schema diff.

## 3. VJOURNAL mapping

- [x] 3.1 Parse a VJOURNAL `PUT` body:
  - one UID and the component checks;
  - `SUMMARY`, `DESCRIPTION` through `ReplaceContentFromMarkdown`, `GEO` and `LOCATION` as the trailing location, `COLOR`, `X-BOARDLY-PINNED`, and `DTSTART` with the due-date rules;
  - everything else into `ical_extra`.

  Verify with unit tests for each mapped property and each rejection.
- [x] 3.2 Write a note as VCALENDAR/VJOURNAL from the note, the viewer's flags, the journal start (with VTIMEZONE) and the stored properties. Verify with unit tests.
- [x] 3.3 Round-trip tests: every property of "Note properties kept as received" survives a `PUT`, a web edit and a `GET`; task IDs survive a reordered list; a location and a colour round-trip.

## 4. Note collections in the CalDAV server

- [x] 4.1 Resolve note collections:
  - category collections, "Notes" and "Shared notes", with names, colours, order and privileges;
  - list them in the calendar home after the projects.

  Verify with HTTP tests for "Note collections", "Note collection names and properties" and "Shared note collections".
- [x] 4.2 Serve note resources with `GET`, `HEAD`, `PROPFIND` and the reports (`calendar-query` on `VJOURNAL`, `calendar-multiget`), with per-viewer ETags. Archived notes are left out, and "Shared notes" uses `<note id>.ics`. Verify with HTTP tests for "Notes in a collection" and "Resource names in Shared notes".
- [x] 4.3 Add `PUT` for notes:
  - creation, replacement, conditions and UID conflicts;
  - notes created in shared categories;
  - pinned-only changes.

  Verify with HTTP tests for "Writing notes", "Note UIDs and resource names" and "Notes created in shared categories".
- [x] 4.4 Add `DELETE`, `MOVE`, and moves by `PUT` of a known UID between note collections, with the category rights. Verify with HTTP tests for "Moving notes over CalDAV" and "Deleting notes over CalDAV".
- [x] 4.5 Add read-only category collections and per-note privileges in "Shared notes". Verify with HTTP tests for "Read-only notes".
- [x] 4.6 Add `sync-collection` and `getctag` for note collections from the effective revisions and tombstones, with `valid-sync-token` after share changes. Verify with HTTP tests for "Sync of note collections", including a viewer's pin, an archive and a category deletion.
- [x] 4.7 Let `MKCALENDAR` with only `VJOURNAL` create a category within the token's note scope, and keep the `VEVENT` rejection. Verify with HTTP tests for "Creating categories from a client" and the modified "Creating projects from a client".

## 5. Export and import

- [x] 5.1 Export `journalStart` and `calendar` (`uid`, `resourceName`, `data`, or `null` for defaults) per note, keep the format version at 5, and list `note_dav_tombstones` in the sync state tables of the table coverage test. Verify with export tests for a note from jtx Board and one from the web.
- [x] 5.2 Import `journalStart` and `calendar` with the UID and resource name rules, giving notes without `calendar` their new ID as UID. Verify with import tests into another account and into the same account.

## 6. Frontend

- [x] 6.1 Load the `frontend-design` skill for the note scope in the CalDAV dialogs and the token list.
- [x] 6.2 Add the note scope to the CalDAV branch of the create and edit dialogs: "No notes" preselected, "All notes", or the category tree. Rename the shared checkbox, and send `noteScope` and `rootCategoryId`. Verify with Vitest tests for creating and editing a token.
- [x] 6.3 Show the note scope and "Shared items included" for `caldav` tokens in the list, and update the CalDAV hint. Verify with a Vitest test for the list.
- [x] 6.4 Add every new and changed string in en and de. Verify with `pnpm check`, `tsc` and the i18n tests.

## 7. Checks and docs

- [ ] 7.1 Test with jtx Board through DAVx⁵:
  - discovery of note collections;
  - creating, editing, moving and deleting notes;
  - a journal with `DTSTART`;
  - a read-only shared category;
  - a sync after archiving on the web.

  Record what jtx sends as replayed Go tests where it differs from the tests above.
- [x] 7.2 Add notes to the README's "CalDAV sync" section: the note scope, jtx Board setup, what is synced, archived notes left out, no attachments, and the fixed collection names.
- [x] 7.3 Run the backend checks and tests, then the frontend checks and tests, one after the other.

## Workflow follow-up

- Archive `todo-caldav` before archiving this change, so that the `caldav-api` and `app-tokens` requirements it modifies exist in the main specs.
