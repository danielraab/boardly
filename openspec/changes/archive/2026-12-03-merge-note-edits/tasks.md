## 1. Kept versions

- [x] 1.1 Add migration `0034_note_revisions.sql` with `note_revisions` (note_id with `ON DELETE CASCADE`, version, sent, title, icon_symbol, icon_image_id, color, category_id without foreign key, content, pinned, archived; primary key note_id + version + sent)
- [x] 1.2 In `notes.Store.UpdateNote`, insert the replaced version and drop versions older than the newest 50 in the same transaction; add a store helper to read a kept version's content
- [x] 1.3 Store tests: version kept on every change (web, Memos, Karakeep paths), only the last 50 kept, versions removed with the note, deleting a category doesn't fail on revisions
- [x] 1.4 List `note_revisions` as left out in `backend/internal/export/coverage_test.go` (`TestEveryUserTableIsCovered`); export format version stays the same; add the "Earlier versions of notes" export test

## 2. Merge of documents

- [x] 2.1 Add `backend/internal/notes/merge.go`: canonical block/item comparison, LCS matching and diff3 walk over top-level blocks (one side changed, same change, remove vs change, inserts at the same place, conflict with marker)
- [x] 2.2 Add list-item merging: task items matched by ID, other items by LCS; per-item 3-way of `checked`, `content` and nested list; both versions kept on content conflicts, the copy loses its ID
- [x] 2.3 Table-driven tests in `merge_test.go` for every scenario in the `note-merge` spec, plus nested lists, attachment and location blocks, empty documents, and idempotence when mine already contains theirs' change

## 3. Saving from an earlier version

- [x] 3.1 Change `UpdateNote` to accept a base version: current base as before; kept base merges content (`MergeDoc`) and applies sent fields; otherwise `ErrVersionConflict`; return whether it merged and whether conflicts were kept
- [x] 3.2 Support `baseSent`: keep the sent content of a merged save as a `sent = 1` row, and use it as the base when asked, falling back to the version itself
- [x] 3.3 Pass the marker text from the handler, chosen by `Accept-Language` (`de` or else `en`)
- [x] 3.4 Add `merge` (`null | "clean" | "conflicts"`) to the `PATCH /api/notes/{id}` response only; keep Memos and Karakeep calls on the current version unchanged
- [x] 3.5 Handler tests: current base, earlier base clean, conflicts with English and German marker, base not kept, base from the future, `baseSent` after a merged save (no false conflict), merged content too large gives `invalid_document`, attachment references follow the merged content
- [x] 3.6 Update `boardly.yaml`: `version` described as the base, `baseSent`, response as `Note` plus `merge`, 409 only when the base isn't kept

## 4. Presence

- [x] 4.1 Add an in-memory presence registry (mutex-guarded map, 30 s expiry, lazy cleanup) and wire it into the API
- [x] 4.2 Add `POST /api/notes/{id}/presence` and `DELETE /api/notes/{id}/presence/{clientId}` with client ID validation, owner check and `{version, others}` answer
- [x] 4.3 Tests for the `note-presence` API scenarios (two clients, alone, expiry with an injectable clock, delete, version unchanged, other user's note 404, invalid client ID 400)
- [x] 4.4 Document both routes in `boardly.yaml` and make sure `TestOpenAPIDocumentsMatchRoutes` passes

## 5. Frontend: autosave and merging

- [x] 5.1 Load the `frontend-design` skill before the UI work of this group and group 6
- [x] 5.2 `updateNote` returns `merge`; extend the `Note` API types for the PATCH response
- [x] 5.3 `useAutosave`: keep `base = {version, sent}` apart from the saved note, send `version` and `baseSent`, move the base after every save as in the design, and take over the saved note when nothing is pending
- [x] 5.4 Note editor: take over a merged or newer note into Lexical, keeping the selection when its block is unchanged, otherwise at the end of the block at the same index or of the content
- [x] 5.5 Show the dismissible "both versions are kept" notice on `merge: "conflicts"` in the editor page and the note editor modal; keep the read-only flow for `version_conflict`
- [x] 5.6 Inline editing on cards: base on the version shown when editing started, show the saved note when editing ends, message on `"conflicts"`
- [x] 5.7 Cards and note widget checkbox saves: show the saved (merged) note afterwards
- [x] 5.8 Tests for `useAutosave` (typing during a merged save sends the new version with `baseSent`, taking over on idle, conflicts notice, `version_conflict` still read-only) and for cards and widget ticks on a changed note

## 6. Frontend: presence

- [x] 6.1 Presence hook: random client ID per editor, send on open and every 15 s while the tab is visible, `DELETE` with `keepalive` on close; take over a newer `version` when idle
- [x] 6.2 Show "Also open elsewhere" with icon and a tooltip of names in the toolbar row before the save status, in the editor page and the note editor modal; no presence for inline editing on cards
- [x] 6.3 Add en and de translations for the hint, the conflicts notice and the card message
- [x] 6.4 Tests: hint shown and hidden, no requests while hidden, taking over a newer version keeps the cursor block

## 7. Checks

- [x] 7.1 Run the backend checks and tests (`cd backend && go vet ./... && test -z "$(gofmt -l .)" && go test ./...`)
- [x] 7.2 Run the frontend checks and tests (`cd frontend && pnpm check && pnpm exec tsc --noEmit && pnpm test`)
