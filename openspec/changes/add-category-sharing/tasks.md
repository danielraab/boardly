# Tasks

Archive `add-note-sharing` before archiving this change: its delta specs modify the `note-sharing` capability that change adds.

## 1. Database

- [x] 1.1 Add `0036_category_sharing.sql` with `notes.created_by` (backfilled with `user_id`, `ON DELETE SET NULL`, partial index), the partial unique indexes `shares_category_user`, `shares_category_group`, `invitations_category_email` and the index `shares_category`; verify with a migration test that existing notes have `created_by = user_id` and a second category share with the same user or group fails
- [x] 1.2 Verify with a test in `internal/db` that deleting a category deletes its shares and invitations, and that deleting the creator sets `created_by` to `NULL` and keeps the note

## 2. Access through categories

- [x] 2.1 Add `notes.CategoryAccess` (owner, highest level of the category's and its ancestors' shares, topmost shared category, none while the owner is scheduled for deletion); verify with `go test ./internal/notes` for owner, direct, group, inherited, higher level further down, outside the shared subtree and owner scheduled for deletion
- [x] 2.2 Change `notes.Access` to return `OwnerID`, `Level` (highest of the note's shares and its category level) and `Category`, and adapt its callers (notes, presence, attachments, Memos, Karakeep); verify with tests for a note reached only through its category, a note share higher than the category level, and a category level higher than the note share
- [x] 2.3 Add `SharedCategories(viewer)` (the viewer's shared subtrees with level and the parent as the viewer sees it) and extend `ViewedNotes` and `View` to notes of shared subtrees with their real `categoryId`; verify that a category above the shared root is never returned and that a single shared note outside a shared subtree keeps `categoryTitle` only

## 3. Notes and categories API

- [x] 3.1 Accept the `categoryId` of a shared category with `edit` on `POST /api/notes`, creating the note as the category's owner with `created_by` = viewer and flags sent on create in the viewer's `note_flags`; 400 `invalid_note` with `read` or no access; verify with handler tests
- [x] 3.2 Allow `DELETE` and a `categoryId` in `PATCH` for non-owners only with `edit` on the note's category, and a target category of the same owner with `edit`; `null` and other targets 400 `invalid_note`; verify with handler tests for move within, move out, move to `null`, move to a `read` category, delete through the category, and delete with only a note share
- [x] 3.3 Add `createdBy` to note responses (left out for the owner's own notes and when the creator was deleted); verify with handler tests
- [x] 3.4 Add `GET /api/note-categories?include=shared` with `owner`, `level` and `shared`, and keep `PATCH` and `DELETE` of others' categories at 404; verify with handler tests, including that the list without the parameter is unchanged
- [x] 3.5 Verify with handler tests that a shared category is refused as default category for new notes and as token root category (`invalid_root_category`)

## 4. Shares and invitations for categories

- [x] 4.1 Add `shares.KindCategory` (type `category`, owner check, 404 for others' categories, the title) for list, create, patch and delete; verify with `go test ./internal/shares ./internal/httpapi`
- [x] 4.2 Add category invitations to `internal/invitations` (create, revoke, preview, list, accept with raising, `deletion_scheduled`, redirect data `categoryId`); verify with `go test ./internal/invitations`
- [x] 4.3 Add the category variant of the invitation email (en, de, text and HTML) with golden files; verify with `go test ./internal/mail`
- [x] 4.4 Add `categories` to `GET /api/shared-with-me` (share roots, nested shares only with a higher level, owners scheduled for deletion left out) and leave out notes whose own level isn't higher than their category level; verify with handler tests

## 5. Connected apps

- [x] 5.1 Verify with Memos and Karakeep handler tests that `includeShared` lists notes of shared categories with the token owner's flags, that delete through a token stays not found for them, and that creating never lands in a shared category

## 6. Export and import

- [x] 6.1 Leave `created_by` out of the export and verify with a test that Ann's export contains a note Bob created in her shared category without its creator, and that Bob's export contains nothing from it; keep the format version
- [x] 6.2 Set `created_by` to the importing user on import, and verify with `go test ./internal/dataimport` that importing an export still works

## 7. API documentation

- [x] 7.1 Update `backend/internal/httpapi/openapi/boardly.yaml`: the share type `category` and its routes, category invitations, the type `category` in preview, list and accept with `categoryId`, `include` on `GET /note-categories` with `owner`, `level` and `shared`, `createdBy` on notes, and `categories` in shared-with-me; verify `TestOpenAPIDocumentsMatchRoutes` passes

## 8. Frontend: side panel and notes page

Load the `frontend-design` skill before the UI work in groups 8 to 11.

- [x] 8.1 Add the API client and types for `include=shared` on categories, `owner`, `level`, `shared` and `createdBy`, category shares and invitations, and `categories` in shared-with-me; verify with `pnpm exec vitest run src/features/notes src/features/sharing`
- [x] 8.2 Show each owner's shared category trees under their entry in "Shared with me" with icons, colours, counts and collapsing, filter by `?category=<id>` across own and shared categories, and show the share icon on the user's own shared categories; verify with page tests
- [x] 8.3 Start "New note" in a shared category with `edit`, and without a category with `read`; verify with page tests
- [x] 8.4 Show full category badges for notes in shared categories, with the picker limited to the shared subtree categories with `edit` and without "No category"; keep the title-only badge for notes outside; verify with component tests

## 9. Frontend: editor

- [x] 9.1 Offer "Delete note" for notes the user may delete through the category, show "Added by <name>" for notes with `createdBy`, and keep uploads of shared notes on `noteId` for new notes in shared categories; verify with page tests

## 10. Frontend: sharing categories

- [x] 10.1 Add "Share" to the menu of own categories in the side panel, opening the share dialog for the type `category` without "Public" and with the category hint; verify with tests
- [x] 10.2 Add the "Categories" section to the "Shared with me" page, category invitations there and on `/invitation` (wording and redirect to `/notes?category=<id>`), and the updated empty state; verify with page tests
- [x] 10.3 Add the line about ending the sharing to the delete confirmation of a shared category; verify with a test

## 11. Docs and checks

- [x] 11.1 Update `README.md` (sharing notes section) and `CHANGELOG.md` for category sharing
- [x] 11.2 Run `make check` and `make test` once at the end and verify they pass
- [ ] 11.3 Confirm in the running app that Bob with `edit` on Ann's "Errands" sees its tree under "Ann", creates "Hardware" there that Ann sees with "Added by Bob", can move it to "Errands/Pharmacy" but not out, and that with `read` he can only pin and archive for himself

## Workflow follow-up

- Archive the change with `/opsx:archive` once it is done, which syncs the delta specs into `openspec/specs/`.
