# Design

## Context

`todo-caldav` built an own CalDAV handler (`backend/internal/caldav`) and iCalendar codec (`backend/internal/ical`) for todo projects. Its sync rests on a global revision counter (`dav_revisions`), a `dav_revision` per todo and project set by triggers, and `todo_dav_tombstones` for resources that left a collection.

Notes differ from todos in three ways that shape this design:
- **Collections:** notes are grouped by categories, a separate tree, so their collections are separate from the projects' collections.
- **Per-viewer state:** each viewer has their own pinned and archived flags (`note_flags`), and the owner's flags live on `notes`. So what a collection holds, and how a note looks in it, can differ per viewer.
- **Single shares:** notes can be shared one by one, through users or groups, so a note can enter or leave a viewer's collections without changing itself.

The app token table already has `note_scope`, `root_category_id` and `include_shared` (from Karakeep, Memos and note sharing). `notes.Scope` with `ScopedNotes`, `ScopedNote`, `SaveScoped` and `DeleteScoped` already applies a token's note scope and sharing rights for the Memos API. `notes.ToMarkdown`, `FromMarkdown` and `ReplaceContentFromMarkdown` convert content.

## Goals / Non-Goals

**Goals:**
- jtx Board through DAVx⁵ can list, read, create, edit, move and delete notes, with incremental sync that stays correct under the per-viewer flags.
- The handler stays one handler: collections know whether they hold todos or notes, and the protocol code (PROPFIND, REPORT, sync, preconditions) is shared.

**Non-Goals:**
- Journals as a feature of their own in the web app. Only the start is stored.
- Mapping attachments to `ATTACH`.
- Merging concurrent CalDAV writes the way the web editor merges. A stale `If-Match` gets 412.
- Localised collection names. The server knows no user language, so "Notes" and "Shared notes" are English.

## Decisions

### One handler, two collection kinds

`caldav.Handler` gets a second backend for notes next to `Todos`. Collection paths stay `/dav/calendars/<user>/<id>/`.
- **Resolving a path:** `<id>` is looked up as a project first, then as a category. The fixed segments `notes` and `shared-notes` are reserved: project and category IDs are UUIDs, so they can't clash.
- **What is shared:** the reports, sync, conditional requests and preconditions only need "list resources with revisions", "get one", "put", "delete" and "move" per kind, so they work for both.

The filter evaluation already works on generic components; `calendar-query` filters on `VJOURNAL` come for free.

*Alternative:* a second endpoint such as `/dav/notes/`. Rejected, because DAVx⁵ discovers one calendar home per account, and a second home would need a second account in DAVx⁵.

### Revisions with a viewer

Every note collection's view depends on the viewer, so sync works per viewer:
- **Notes:** `notes.dav_revision` is set by triggers on every change of the note row: content, title, colour, category, the owner's pinned and archived flags, the journal start, and the calendar data.
- **Viewer flags:** `note_flags` gets its own `dav_revision`, set when a viewer's pinned or archived flag changes.
- **Effective revision:** a note's revision for viewer V is `max(notes.dav_revision, note_flags.dav_revision for V)`. It is both its ETag for V and what `sync-collection` compares against the token.
- **Categories:** `note_categories.dav_revision` follows title, colour and parent.
- **Tombstones:** `note_dav_tombstones` has `collection_id`, `viewer_id`, `dav_name`, `uid`, `revision` and `deleted_at`.
  - `collection_id` is a category ID, `notes:<owner>` or `shared-notes:<viewer>`.
  - `viewer_id` is `NULL` when the removal applies to every viewer: delete, category change, renamed resource.
  - `viewer_id` is set when only one viewer loses the note, because that viewer archived it.
  - Archiving by the owner writes a tombstone with the owner as viewer, because viewers keep their own flags.
  - "Shared notes" tombstones are written per viewer, from the note's own shares (directly or through a group), when the note is deleted or changes its category. The delete trigger runs `BEFORE DELETE`, while the shares still exist. Other users never see them.
- **Pruned revisions:** `note_dav_pruned` keeps, per `collection_id`, the highest revision of the tombstones the cleanup removed. A table instead of a column on `note_categories`, because "Notes" and "Shared notes" aren't categories.
- **CTag:** the highest of the category's and its ancestors' revisions (the name), the effective revisions of the notes in the collection for the viewer, and its tombstones for the viewer. Collections of others also count the viewer's share revision.

### Share changes force a full sync

Sharing or unsharing a note or category, and joining or leaving a group, can add or remove notes from a viewer's shared collections without touching the notes. Tracking each of these as tombstones per viewer would touch the share, group and invitation code in many places.

Instead, each user gets a `notes_dav_share_revision`. It goes up whenever their access to others' notes or categories changes (share added or removed, level changed, group membership changed). A sync token of a shared collection ("Shared notes" or a category of someone else) issued before that revision answers 403 `DAV:valid-sync-token`, and clients then fetch the whole collection again, as RFC 6578 intends. Share changes are rare, and a full fetch of one collection is cheap.

*Alternative:* per-viewer tombstones for every share change. Rejected as too much coupling for a rare event.

### Resource names

- **Uniqueness:** a note's `dav_name` is unique per owner and category, enforced by a unique index on `(user_id, COALESCE(category_id, ''), dav_name)`.
- **Category changes:** a category change on the web keeps the name unless it clashes in the target, and then becomes `<id>.ics`.
- **"Shared notes":** this collection serves every note as `<note id>.ics`, because notes of different owners may share a name. Writes there only replace existing notes, so the client's name never has to be stored.
- **New notes:** an insert trigger gives a note without a UID or resource name its ID and `<id>.ics`, so the web, the APIs and older code paths need no change.
- **Deleting a category:** its notes move to the parent; those whose name the parent already has get `<id>.ics` first.

### Order of note collections

Categories have no position. Own categories come first, in a depth-first walk with siblings sorted by title (then ID), then the shared categories in the same way, then "Notes" and "Shared notes". Their `calendar-order` continues after the project collections.

### The mapping reuses the Memos conversions

- **Content:** `DESCRIPTION` is `notes.ToMarkdown` of the content without the trailing location, with attachment links as the Memos API writes them. Incoming text goes through `ReplaceContentFromMarkdown`, so task IDs survive edits in jtx Board.
- **Location:** the trailing location is split off and joined back with the Memos rules, written as `GEO` and `LOCATION`.
- **Title:** unlike Memos, the title is `SUMMARY`; there is no heading extraction.
- **Colour:** `COLOR` uses the CSS names of the nine note colours; incoming values go through the existing closest-colour function.
- **Pinned:** `X-BOARDLY-PINNED` is mapped, so the codec writes it from the viewer's flag and never from `ical_extra`.

### Journal start

The columns `notes.journal_date`, `journal_time` and `journal_tz` use the shape and validation of a todo's due date (`todos.CheckDue`), and the `DTSTART` mapping reuses the due mapping with its VTIMEZONE handling. A later journal feature can show it without another migration.

The notes API doesn't expose it yet. Web writes go through the existing update statements, which don't name the columns, so they keep it. The export and the import carry it.

### Writes go through the notes store

`PUT` and `DELETE` call new store methods built on `SaveScoped` and `DeleteScoped`, so the sharing rules, versions, kept versions for the web editor's merge, attachment bookkeeping and "created by" behave exactly as for the Memos API. A move:
- checks the right to change the category, as `PATCH /api/notes/{id}` with `categoryId` does;
- then changes the category in the same transaction as the content.

A `PUT` that only changes `X-BOARDLY-PINNED` sets the viewer's flag without changing the note's version, as on the web.

### Tokens

`caldav` tokens use the existing `note_scope` and `root_category_id` columns, so the migration needs no table rebuild. Before this change, `caldav` tokens got `none`, so existing tokens keep reaching no notes. `include_shared` already exists and covers shared projects and shared notes alike. Deleting the root category revokes the token, as for Memos tokens. This also ends its todo access, but it keeps a scope from ever widening silently.

### Frontend

The CalDAV branch of the create and edit dialogs adds the note scope:
- **Picker:** a radiogroup "No notes" / "All notes" with the category tree, like the existing root category field for Memos, with the extra "No notes" entry.
- **Shared checkbox:** its label now names notes too.
- **Token list:** shows the note scope next to the project scope.

The `frontend-design` skill applies.

## Risks / Trade-offs

- **[Clients that don't know VJOURNAL show empty calendars]** Thunderbird may list a VJOURNAL-only collection as a calendar. → The note scope defaults to "No notes", and the README says to use a separate token for jtx Board.
- **[Markdown loses formatting]** Some content can't round-trip, such as marks inside words. → This is the same accepted loss as the Memos API. Icons and the web's formatting stay on the server, because a `PUT` only replaces what Markdown can express.
- **[A full sync after share changes]** → Rare and per collection, and clients handle `valid-sync-token` by design.
- **[A clash between a viewer's archive flag and an offline edit]** jtx edits a note offline that is archived meanwhile. → Its `PUT` with `If-Match` gets 412, jtx reloads, and the note is gone from the collection. The server keeps the web state. This is accepted and documented.
- **[A deleted root category revokes todo sync too]** → Consistent with the existing scope rule, and the token list shows the token as revoked.
- **[Fixed English names]** "Notes" and "Shared notes" aren't translated. → Clients let users rename collections locally.

## Migration Plan

Migration `0041_note_caldav.sql`:
- `notes`: `uid`, `dav_name`, `ical_extra`, `dav_revision`, `journal_date`, `journal_time` and `journal_tz`, with a backfill of `uid` = `id` and `dav_name` = `id || '.ics'`;
- the unique indexes;
- `note_flags.dav_revision`;
- `note_categories.dav_revision`;
- the `note_dav_tombstones` and `note_dav_pruned` tables;
- `users.notes_dav_share_revision`;
- the triggers.

The daily tombstone cleanup extends to the new table, and records the removed revisions in `note_dav_pruned`. The migration only adds, so rolling back the binary leaves unused columns behind; existing data stays readable. `todo-caldav` is archived before this change, so its specs exist when these deltas are applied.

## Open Questions

- Does jtx Board offer the "Shared notes" collection for writing, even though it has no `bind` privilege? This only affects how errors look in the app, and can be checked in the real-client tests.
