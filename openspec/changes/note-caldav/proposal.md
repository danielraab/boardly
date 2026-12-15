## Why

Boardly's CalDAV server (`todo-caldav`) brings todos to phones, but notes still only reach phones through the Memos API. jtx Board on Android, and Techbee's newer Spectacled Notes, keep notes and journals as VJOURNAL in CalDAV collections. They sync through DAVx⁵, which already talks to Boardly's server. Serving notes as VJOURNAL makes jtx Board a mobile client for todos and notes at once, without a new protocol.

## What Changes

- The CalDAV calendar home also lists **VJOURNAL collections for notes**:
  - one per note category, flattened like todo projects ("Home / Garden");
  - "Notes" for the user's own notes without a category;
  - one per category shared with the user ("Errands (Ann)"), read-only for the level `read`;
  - "Shared notes" for notes shared with the user one by one.
- **Mapping:**
  - `SUMMARY` is the title, and `DESCRIPTION` is the content as Markdown (the conversion the Memos API uses, with task IDs kept).
  - A trailing location block is `GEO` and `LOCATION`.
  - `COLOR` is the note colour, and `X-BOARDLY-PINNED` is the viewer's own pinned flag.
  - Every other property and component, `RELATED-TO` and `ATTACH` included, is stored as received and written back unchanged.
- **Journal start:** a VJOURNAL's `DTSTART` (a jtx journal) is stored in its own fields of the note: date, optional time and time zone, as for a todo's due date. This prepares a later journal feature. The web app doesn't show it yet and keeps it through edits.
- **Archived notes are left out:** a note archived for the user isn't in that user's collections, and sync reports it as removed. Unarchiving brings it back.
- **No attachments** in this version: attachments in a note's content stay links in the Markdown, and `ATTACH` from clients is only kept.
- **Moving** a note to another collection changes its category, with the same rights as on the web. Otherwise the move answers 403. `DELETE` deletes the note with the same rights.
- **Sync:** sync tokens, ctags and removed resources for note collections, including changes of a viewer's own pinned or archived flags. `MKCALENDAR` with only `VJOURNAL` creates a category.
- **App tokens:** `caldav` tokens get a note scope (`none`, `all` or a root category), which is `none` by default, so existing tokens are unchanged. Shared categories and notes follow the token's existing "include shared" setting. The create and edit dialogs get the note scope picker.

## Capabilities

### New Capabilities
- `caldav-notes`: note collections in the CalDAV server: which notes they hold, the VJOURNAL mapping, content and location, journal start, writing, moving, deleting, privileges and sync.

### Modified Capabilities
- `caldav-api`: the calendar home also contains note collections, and `MKCALENDAR` without `VTODO` but with `VJOURNAL` creates a category instead of failing. These requirements come from `todo-caldav`, so this change is archived after it.
- `app-tokens`: `caldav` tokens get a note scope and reach notes in it, and the CalDAV settings show the note scope.
- `notes`: notes get a UID, a resource name, stored calendar data and a journal start.
- `data-export`: notes carry `calendar` and `journalStart`.
- `data-import`: imported notes keep their calendar data and journal start, with the UID and resource name rules of todos.

## Impact

- **Backend:**
  - `backend/internal/caldav`: VJOURNAL mapping, note collections, and dispatch by collection kind.
  - `backend/internal/notes`: note store methods for CalDAV, with scope and rights checks.
  - A migration adds:
    - `notes.uid`, `dav_name`, `ical_extra`, `dav_revision`, `journal_date`, `journal_time` and `journal_tz`;
    - revisions on the viewer flags of shared notes and on categories;
    - a note tombstones table with the viewer;
    - `app_tokens` note scope for `caldav`.
  - Store triggers or calls give every note write a revision.
- **Frontend:**
  - The CalDAV create and edit dialogs get the note scope picker: "No notes", "All notes", or a category tree.
  - The token list shows the note scope.
  - New en and de strings.
- **API docs:** the token schemas in `boardly.yaml` (note scope for `caldav`). The CalDAV routes stay outside the OpenAPI documents, as in `todo-caldav`.
- **Export and import:**
  - Each exported note gets `calendar` (`uid`, `resourceName`, `data`, or `null`) and `journalStart` (`{ "date", "time", "timeZone" }` or `null`).
  - Importing restores both, with the todos' rules for clashing UIDs and resource names.
  - The fields are optional, and older version 5 imports ignore them, so the format version stays 5.
  - Note tombstones and revisions are sync state and are left out.
- **Dependency:** builds on `todo-caldav`, which has to be archived first.
