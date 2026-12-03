## Context

See `proposal.md` for the motivation, and "Shared notes in widgets" in the `note-sharing` spec for the behaviour.

The note widget kinds live in `internal/widgets` (`note.go`, `notelist.go`, `recentnotes.go`, `selectednotes.go`). Each one has `Normalize`, which validates a config on save, and a data function, which gets a `dashboards.Viewer` with `OwnerID` (the widget's owner), `ViewerID` and `IsOwner`. They read the owner's notes from the owner-scoped store.

`sharedfolder.go` solved the same problem for folders. `cachedAccess` caches a user's access per lookup (`dashboards.Cached`). `folderSourceFor` decides whose data a widget reads and whether the viewer gets it. `checkFolder` validates foreign IDs on save, without re-checking stored ones.

Phase 1 and 2a give `notes.Access` (a note's owner and the viewer's level), `notes.CategoryAccess`, and `ViewedNotes(viewer, includeShared)`, which returns own and shared notes with the viewer's flags, `owner` and `level`.

## Goals / Non-Goals

**Goals:**
- All four note widget kinds work with shared notes, with the widget owner's level and flags.
- Other viewers never see a shared note without their own access, and public visitors never see one.
- Reuse the folder pattern: an access cache per lookup, a source decision and a save check.

**Non-Goals:**
- A setting to exclude shared notes from recent notes or "All notes". Can come later.
- Shared notes in feed or other non-note widgets.
- Filling up a list to its number of notes for a viewer who can't see some of its shared notes.

## Decisions

### Single-item widgets: the folder pattern

A note widget on a note and a note list on a category get a `noteSourceFor` like `folderSourceFor`:
- the widget owner owns the item: as today;
- the widget owner has access: read as the item's owner, with the widget owner's flags; other viewers need "Show to other viewers" and their own `read` (cached `notes.Access` or `CategoryAccess` for `ViewerID`); signed-out viewers never;
- the item exists but the widget owner has no access: `{"missing": "access"}` to the owner, and left out for others;
- the item doesn't exist: as today ("no longer exists").

### List widgets: filter per note after the limit

Recent notes, note lists on "All notes" and selected notes build their list for the widget owner from `ViewedNotes(owner, true)`, sort it and apply the number of notes, as today. For anyone but the owner, each note whose `OwnerID` isn't the widget owner is then kept only if the viewer owns it or `notes.Access(viewer, id)` gives a level. Access results are cached per lookup. Public lookups (`ViewerID` empty) drop every shared note. A list that ends up empty for a viewer is left out, as when the flag is off.

Filtering after the limit means a viewer sees at most what the owner sees, in the same order, and nothing about the hidden notes, not even how many there are. Filling up would need a query per viewer and would show notes the owner doesn't see in the widget.

Alternatives: hiding the whole widget when any note is shared would make recent notes useless on shared dashboards.

### Rows carry `owner` for shared notes

Row data (`recentNote`, the note list and selected notes rows, and the note widget's note) gets `owner` (`slug`, `name`) only for notes of someone other than the widget's owner. The client shows the share icon when `owner` is set. The ID stays owner-only, as today.

The category of a shared note comes from the viewed note. With a `categoryId` (inside a shared subtree), the path is built from the widget owner's shared category list, starting at the shared root. Otherwise it is `categoryTitle` alone. For other viewers, the category title alone, as today.

### Save check

`Normalize` gets `checkNote(ctx, store, ownerID, noteID, stored)` and `checkCategory(...)`, like `checkFolder`. An ID whose note or category exists and belongs to someone else is accepted only when the widget's owner has access to it. IDs that were already in the stored config aren't checked again, so a layout stays savable after access ends. A missing note or category stays allowed, as today.

### Import

The import writes widget configs with IDs mapped or kept as they are. It must not run the save check for kept IDs of other users, or an import of a dashboard with a widget on a shared note would fail. A test pins this down, as for shared folders.

### Frontend

The widget settings' note search uses `notesWithSharedQueryOptions`. The note list's category tree uses the categories with `include=shared`, grouped under "Shared with me" by owner, as in the side panel. The editor modal already renders the shared mode from `level` (phase 1), so the widgets pass the note's ID and the modal reads it. The note widget's checkbox toggling checks `canEditNote`. The "missing: access" state gets the new strings.

### API documentation

`boardly.yaml` adds `owner` to the widget data schemas of the four note kinds, and `missing: access` to the note widget and note list.

## Risks / Trade-offs

- [A viewer sees fewer rows than the widget's number of notes] → Accepted, and invisible. They never learn what was hidden.
- [Per-note access checks on lookups of large lists] → At most 100 notes per widget, cached per lookup, and only for viewers other than the owner.
- [Recent notes fill up with notes from a busy shared category] → Accepted for now. A setting to exclude shared notes can follow.
- [A widget on a shared note leaks that it exists to dashboard editors without access] → They see the placeholder of `widget-ownership`, which names the widget owner and nothing about the note.

## Migration Plan

No migration. Rollback: deploy the previous version. Widgets referring to shared notes then show them as not existing to their owner, and stay savable.
