# Tasks

Apply after `add-category-sharing`. Archive after it and after `add-note-sharing`.

## 1. Access helpers

- [x] 1.1 Add per-lookup cached `notes.Access` and `CategoryAccess` to `internal/widgets`, and `noteSourceFor` for single-item widgets like `folderSourceFor`; verify with `go test ./internal/widgets` for owner, shared, lost access, other viewer with and without access, and signed-out viewer
- [x] 1.2 Add `checkNote` and `checkCategory` for `Normalize` (foreign IDs need access, stored IDs aren't checked again, missing IDs allowed); verify with tests

## 2. Widget kinds

- [x] 2.1 Note widget: show a shared note with the widget owner's flags and `owner`, "missing: access" for lost access; verify with tests
- [x] 2.2 Note list: a shared category with and without subcategories, "All notes" with shared notes, "Uncategorized" own only, per-note filtering for other viewers, "missing: access"; verify with tests
- [x] 2.3 Recent notes: shared notes included, sorted by their own creation or change time, with the owner's flags, filtered per note for other viewers and dropped for public visitors; verify with tests including Carol, Dave and a public visitor
- [x] 2.4 Selected notes: shared notes in the list, filtered per note, skipped when the widget owner lost access; verify with tests

## 3. Export and import

- [x] 3.1 Verify with `go test ./internal/export ./internal/dataimport` that a widget on a shared note is exported with its ID and imported without the save check, and that the export format is unchanged

## 4. API documentation

- [x] 4.1 Update `boardly.yaml` with `owner` on the widget data of the four note kinds and `missing: access` for the note widget and note list; verify `TestOpenAPIDocumentsMatchRoutes` passes

## 5. Frontend

Load the `frontend-design` skill before the UI work.

- [x] 5.1 Show the share icon with "Shared by <name>" in the rows of note lists, recent notes and selected notes, and in the note widget; verify with component tests
- [x] 5.2 Offer shared notes, with share icon and owner, in the note widget and selected notes searches, and shared category trees under "Shared with me" in the note list's category setting; verify with dialog tests
- [x] 5.3 Follow the widget owner's level in the note widget (tasks need `edit`) and open the editor modal in the shared mode; verify with tests
- [x] 5.4 Show "This note is no longer available" and "This category is no longer available", and the hint about shared notes next to "Show to other viewers"; verify with tests

## 6. Docs and checks

- [x] 6.1 Update `README.md` (widgets and sharing notes sections) and `CHANGELOG.md`
- [x] 6.2 Run `make check` and `make test` once at the end and verify they pass
- [x] 6.3 Confirm in the running app that Bob's recent notes widget shows Ann's new note in the shared "Errands" with the share icon, that Carol with access sees it on Bob's shared dashboard and Dave without access doesn't, and that a public visitor doesn't

## Workflow follow-up

- Archive the change with `/opsx:archive` once it is done.
