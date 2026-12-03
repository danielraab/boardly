# Tasks

## 1. Database

- [x] 1.1 Add `0035_note_sharing.sql` with the partial unique indexes `shares_note_user`, `shares_note_group`, `invitations_note_email`, the index `shares_note`, the table `note_flags` and `app_tokens.include_shared` (default 0); verify with a migration test that a second note share with the same user or group fails and existing tokens have `include_shared = 0`
- [x] 1.2 Verify with a test in `internal/db` that deleting a note or a user deletes their `note_flags` rows and note shares

## 2. Access to shared notes

- [x] 2.1 Add `notes.Access` (owner, highest level of direct and group shares, none while the owner is scheduled for deletion); verify with `go test ./internal/notes` for owner, direct share, group share, highest of both, no share and an owner scheduled for deletion
- [x] 2.2 Add the own-flags store (`note_flags` upsert and read) and the shared listing query with the viewer's flags, `categoryTitle`, `owner` and `level`, and `shared` on own notes; verify that setting flags doesn't change the note's version or time of last change and that flags come back after access is lost and given again

## 3. Notes API

- [x] 3.1 Route `GET`, `PATCH` and `DELETE /api/notes/{id}` through `Access`, splitting a `PATCH` from someone else into own flags and a `SaveNote` as the owner, by the table in design.md; verify with handler tests for reader 404 on changes, reader flags 200 without a new version, editor content 200 with merge, editor `categoryId` 400, editor image icon 400, delete 404 and an unshared note 404
- [x] 3.2 Add `GET /api/notes?include=shared` and the fields `owner`, `level`, `shared` and `categoryTitle`; verify that without the parameter the list is unchanged and that `categoryId` is `null` for others
- [x] 3.3 Open the presence endpoints to everyone with access; verify with a handler test that Ann and Bob each see the other's name and that a person without access gets 404
- [x] 3.4 Accept `noteId` on `POST /api/attachments`, storing the file as the note's owner for `edit`, 404 for `read` or no access; verify with handler tests and that the owner can save content with that attachment

## 4. Shares and invitations for notes

- [x] 4.1 Add `shares.KindNote` (owner check, 404 for others' notes, the display title) for list, create, patch and delete; verify with `go test ./internal/shares ./internal/httpapi`
- [x] 4.2 Add note invitations to `internal/invitations` (create, revoke, preview, list, accept with raising, `deletion_scheduled`, redirect data `noteId`); verify with `go test ./internal/invitations`
- [x] 4.3 Add the note variant of the invitation email (en, de, text and HTML) with golden files; verify with `go test ./internal/mail`
- [x] 4.4 Add `notes` to `GET /api/shared-with-me` (each note once with the highest level, `title`, `firstLine`, owner, leaving out owners scheduled for deletion); verify with handler tests

## 5. Connected apps

- [x] 5.1 Add `includeShared` to app tokens (create, list, edit, 400 for `linkwarden` and non-booleans); verify with `go test ./internal/apptokens ./internal/httpapi`
- [x] 5.2 Extend `notes.Scope` with the shared notes of the token owner and route Memos and Karakeep note writes through `Access` (flags to `note_flags`, text and title need `edit`, delete and foreign attachments not found, creation unchanged); verify with Memos and Karakeep handler tests for list, pin, archive, read-level update, delete and a token without the setting

## 6. Export and import

- [x] 6.1 Leave `note_flags` out of the export, list it as left out on purpose in the table coverage test in `backend/internal/export`, and verify that Ann's export contains a change and an attachment Bob added to her shared note and that Bob's export contains nothing from it; keep the format version
- [x] 6.2 Verify with `go test ./internal/dataimport` that importing an export still works unchanged

## 7. API documentation

- [x] 7.1 Update `backend/internal/httpapi/openapi/boardly.yaml`: the share type `note` and its routes, note invitations, the type `note` in preview, list and accept, `include=shared`, `owner`, `level`, `shared` and `categoryTitle` on notes, `noteId` on attachment upload, `includeShared` on app tokens, and `notes` in shared-with-me; verify `TestOpenAPIDocumentsMatchRoutes` passes

## 8. Frontend: notes page

Load the `frontend-design` skill before the UI work in groups 8 to 11.

- [x] 8.1 Add the API client and types for `include=shared`, the new note fields, note shares, `noteId` uploads and `notes` in shared-with-me; verify with `pnpm exec vitest run src/features/notes src/features/sharing`
- [x] 8.2 Load shared notes on `/notes`, filter "All notes", "Archived", "Shared with me" and owner entries by the viewer's flags, and add the side panel entries with counts and the `?category=shared&owner=` address; verify with page tests
- [x] 8.3 Show the share icon with "Shared by <name>" or "Shared" on cards, the title-only category badge that can't be activated, and no inline editing or checkbox toggling for `read`; verify with component tests
- [x] 8.4 Start new notes from "Shared with me" without a category; verify with a page test

## 9. Frontend: editor

- [x] 9.1 Add the shared mode of `/notes/<id>`: "Shared by <name>" and level, read-only fields for `read`, only "Symbol" in the icon chooser for `edit`, no category picker, the menu without "Delete note" and "Share note", and own flags; verify with page tests for reader and editor
- [x] 9.2 Upload attachments of a shared note with its `noteId`; verify with a test

## 10. Frontend: sharing notes

- [x] 10.1 Add "Share note" to the editor menu of the owner, open the share dialog for the type `note` without "Public"; verify with tests
- [x] 10.2 Add the "Notes" section to the "Shared with me" page, note invitations there and on `/invitation` (wording and redirect to `/notes/<id>`), and the updated empty state; verify with page tests

## 11. Frontend: connected apps

- [x] 11.1 Add the "Include notes shared with me" checkbox to the create and edit dialogs of Karakeep and Memos tokens, and "Shared notes included" in the list; verify with dialog tests

## 12. Docs and checks

- [x] 12.1 Update `README.md` (sharing and connected apps sections) and `CHANGELOG.md` for note sharing
- [x] 12.2 Run `make check` and `make test` once at the end and verify they pass
- [x] 12.3 Confirm in the running app that Bob with `read` on Ann's "Groceries" sees it with the share icon and can pin it only for himself, that with `edit` his changes and Ann's merge while both see "Also open elsewhere", that an attachment he adds appears on Ann's `/attachments`, and that MoeMemos shows the note only with "Include notes shared with me"

## Workflow follow-up

- Archive the change with `/opsx:archive` once it is done, which syncs the delta specs into `openspec/specs/`.
