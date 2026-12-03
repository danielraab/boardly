# Tasks

Apply after `add-category-sharing`. Archive after it, because this change modifies the `category-sharing` capability it adds.

## 1. Access

- [ ] 1.1 Extend `notes.CategoryAccess` with `Parent`, the level on the parent category; verify with `go test ./internal/notes` for the owner, the shared category itself, a subcategory, and a higher level further down

## 2. Categories API

- [ ] 2.1 Route `POST`, `PATCH` and `DELETE /api/note-categories` through `CategoryAccess`, calling the store as the owner, by the table in design.md; verify with handler tests for create in a shared category, create with `read`, rename a subcategory, rename the shared category (404), image icon (400 `invalid_category`), move within (200), move to `null` or out (400 `invalid_parent`), and delete with `edit` on the parent
- [ ] 2.2 Answer 409 `category_in_use` for deletes by non-owners of categories with shares, open invitations or active token roots; verify with handler tests for each case and that the owner can still delete them

## 3. Deleting moves notes up

- [ ] 3.1 Move a deleted category's notes to its parent, or make them uncategorized without one, keeping their time of last change and version; verify with `go test ./internal/notes` for both cases and an existing handler test for the top level

## 4. Export and import

- [ ] 4.1 Confirm that export and import are unaffected: run `go test ./internal/export ./internal/dataimport` and verify that a category created by an editor is in the owner's export

## 5. API documentation

- [ ] 5.1 Update `boardly.yaml` with 409 `category_in_use` on `DELETE /note-categories/{id}` and the access rules on `POST`, `PATCH` and `DELETE`; verify `TestOpenAPIDocumentsMatchRoutes` passes

## 6. Frontend

Load the `frontend-design` skill before the UI work.

- [ ] 6.1 Add the menu of shared categories ("New subcategory" with `edit`, "Edit" and "Delete" with `edit` on the parent); verify with side panel tests
- [ ] 6.2 Limit the category dialog for shared categories to symbols and to the parents they may use, without "None"; verify with dialog tests
- [ ] 6.3 Say in the delete confirmation where the notes move, and show the `category_in_use` reason; verify with tests for a subcategory, a top-level category and a refused delete

## 7. Docs and checks

- [ ] 7.1 Update `README.md` (sharing notes section) and `CHANGELOG.md`, including the changed delete behaviour
- [ ] 7.2 Run `make check` and `make test` once at the end and verify they pass
- [ ] 7.3 Confirm in the running app that Bob with `edit` on Ann's "Errands" creates "Hardware store" below it, renames it, can't rename "Errands", and that deleting "Errands/Pharmacy" moves its notes to "Errands"

## Workflow follow-up

- Archive the change with `/opsx:archive` once it is done.
