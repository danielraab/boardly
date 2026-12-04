## Why

Notes shared with someone, on their own or through a category, appear on `/notes` but not on dashboards. A shared shopping list belongs in a note widget on the household dashboard, and new notes in a shared category belong in a recent notes widget. Shared favourites folders already work in widgets. This is phase 2c of note sharing, after `add-category-sharing` (2a) and `add-category-editing` (2b).

## What Changes

- **Note widget:** can show a note shared with its owner. Ticking tasks needs `edit`, and "Open note" opens the editor modal in its shared mode.
- **Note list:** the category setting also offers the categories shared with the owner, under "Shared with me". "All notes" includes every note shared with the owner. "Uncategorized" stays own notes only.
- **Recent notes:** always includes the notes shared with the owner. "Added" uses a shared note's creation time, not when it was shared.
- **Selected notes:** can hold shared notes, mixed with own ones.
- Shared notes show a share icon with "Shared by <name>" in rows and the note widget, and use the widget owner's own pinned and archived flags.
- **Other viewers:** with "Show to other viewers" on, someone other than the widget's owner gets a shared note only with their own access to it. A note widget or note list on a shared note or category is left out entirely for viewers without access. Lists drop the shared notes those viewers can't see, after the number of notes was applied. Public and signed-out visitors never get shared notes.
- **Lost access:** the widget owner sees "This note is no longer available" or "This category is no longer available".
- **Saving:** a layout that refers to someone else's note or category is rejected unless it is shared with the widget's owner.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `note-sharing`: shared notes in widgets, replacing the phase 1 rule that widgets show only own notes.
- `widget-ownership`: widgets on shared notes read the note owner's data.
- `note-widget`: the note search offers shared notes.
- `note-list-widget`: shared categories in the category setting, and shared notes in "All notes".
- `recent-notes-widget`: shared notes are included.
- `selected-notes-widget`: the note search offers shared notes.

## Impact

- **Backend:** the four note widget kinds in `internal/widgets` read shared notes through `notes.ViewedNotes`, `notes.View` and `notes.CategoryAccess`, with a per-lookup access cache like `sharedfolder.go`. `Normalize` checks foreign IDs on save. No migration.
- **API:** widget data gains `owner` (for the share icon) on shared notes. The lookup response shape is otherwise unchanged. `boardly.yaml` documents the new fields in the widget data schemas.
- **Frontend:** share icons in widget rows and the note widget, shared notes and categories in the widget settings, the shared mode in the editor modal, the "no longer available" states, the hint next to "Show to other viewers", and en and de translations.
- **Export and import:** the format and the document are unaffected. A widget's configuration already holds note and category IDs as they are. An ID of a shared note isn't an item of the file, so the import keeps it as it is, as for folders shared with the user. The import has to accept such IDs without the save check; a task verifies it.
- **Order:** apply after `add-category-sharing`. Archive after it and after `add-note-sharing`, because it modifies `note-sharing`.
