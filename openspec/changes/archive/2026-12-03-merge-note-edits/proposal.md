## Why

A note saved from a stale version is refused with `version_conflict`, and the editor turns read-only until the user reloads and loses what they typed. This already happens with two open tabs, or when a checkbox is ticked on a card or widget while the note is open in the editor. Note sharing, the next step of the sharing roadmap, would make it common, because several people edit the same note. This change replaces the refusal with a merge on the server and shows when a note is open elsewhere, before notes can be shared.

## What Changes

- The server keeps earlier versions of every note (the last 50) as the base for merging.
- `PATCH /api/notes/{id}` treats `version` as the version the change is based on, no longer as a version that must be current. When the note has changed since then, the server merges the change into the current note with a three-way merge and saves the result. It answers `version_conflict` only when that version is no longer kept.
- The content is merged by top-level blocks and, inside lists, by list items, with task items matched by their ID. Changes to different blocks or items merge. A task's checked state and its text merge separately. When both sides changed the same block differently, both versions are kept: the other one, then a marked copy of the user's own version. A block deleted on one side and changed on the other is kept with the change. Nothing typed is lost.
- Title, icon, colour, category, pinned and archived are sent only when changed, and the sent value wins.
- The response says whether changes made elsewhere were merged and whether there were conflicts.
- Autosave keeps sending the version the editor's content is based on until nothing is pending, then takes over the saved note. The editor no longer turns read-only on a merge; it says so when versions were kept side by side.
- Presence: the note editor reports every 15 seconds that the note is open, and shows "Also open elsewhere" when it is open in another tab or on another device. The answer carries the note's current version, so an editor with nothing pending takes over changes made elsewhere within about 15 seconds.
- Cards and note widgets keep their behaviour: their checkbox saves merge like every other save.
- Connected apps (Memos, Karakeep) are unaffected: they already save on the current version.

## Capabilities

### New Capabilities

- `note-merge`: kept note versions, the three-way merge of fields and content, and how conflicts are kept.
- `note-presence`: the presence endpoint and the "open elsewhere" hint in the editor.

### Modified Capabilities

- `notes`: the Notes API merges instead of refusing stale versions, Autosave keeps the base version and no longer stops on a merge, and inline editing on cards follows the same rules.
- `note-widget`: a ticked checkbox on a note changed elsewhere is merged instead of refused.
- `memos-api`: a note changed in MoeMemos while it is open in the web editor is merged into the editor's next save instead of stopping it.
- `data-export`: earlier versions of notes are listed as data left out of the export.

## Impact

- **Backend:** a migration adds `note_revisions`. `notes.UpdateNote` stores the replaced version and merges against a kept base. A new merge package for the document (blocks, list items, task items) with extensive tests. An in-memory presence registry and its route.
- **API:** `PATCH /api/notes/{id}` changes meaning of `version` (backwards compatible: a current `version` behaves as today) and gains a `merge` field in its response. New `POST /api/notes/{id}/presence` and `DELETE /api/notes/{id}/presence/{clientId}`. Both are documented in `boardly.yaml`.
- **Frontend:** `useAutosave` tracks the base version separately from the saved note and takes over merged notes once idle; the editor page and the note editor modal poll presence and show the hint; en and de translations.
- **Export and import:** the export format is unchanged and stays at its version. Earlier versions of notes are derived data: they are neither exported nor imported, and the new table is listed as left out in the export's table coverage test. Imported notes start without earlier versions.
- **Connected apps:** Karakeep, Linkwarden and Memos are unaffected.
