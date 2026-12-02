# Tasks

## 0. Prerequisite

- [ ] 0.1 Verify that `add-dashboard-editing` is archived and that `openspec/specs/widget-ownership/spec.md` exists, so this change's deltas apply to it

## 1. Database

- [ ] 1.1 Add `0033_folder_sharing.sql` with `favourite_nodes.created_by` (nullable, `ON DELETE SET NULL`, filled from `user_id`) and the partial unique indexes `shares_folder_user`, `shares_folder_group` and `invitations_folder_email`; verify with a migration test that existing nodes have `created_by = user_id` and that a second folder share with the same user or group fails
- [ ] 1.2 Set `created_by` in `favourites.Create` from the acting user, and to the owner in the bookmark import, the Boardly import and the app-token APIs (Karakeep, Linkwarden); verify with `go test ./internal/favourites ./internal/dataimport`
- [ ] 1.3 Verify with a test in `internal/db` that deleting Bob keeps the node he added to Ann's tree with `created_by` NULL

## 2. Access to shared nodes

- [ ] 2.1 Add `favourites.Access`: resolve a node's owner and a viewer's level (highest share on the node or an ancestor, for the viewer and their groups, none while the owner is scheduled for deletion) and the topmost shared ancestor as `Scope.RootID`; verify with `go test ./internal/favourites` for owner, direct share, group share, nested shares with a higher level further down, a node outside, a link ID and an owner scheduled for deletion
- [ ] 2.2 Add the operation checks from design.md (read, create in F, change/delete with `edit` on the parent, move with `edit` on both and the same owner, bulk, offline read and capture), answering `root_immutable` for a share root and `ErrNotFound` otherwise; verify with table tests covering every row
- [ ] 2.3 Add `SuggestTagsIn` and a tag list limited to the scope; verify that tags only used outside the shared folder never appear, and that an editor's tag name in another case attaches the owner's tag

## 3. Favourites API

- [ ] 3.1 Route `POST /api/favourites`, `PATCH/DELETE /api/favourites/{id}`, `/move` and `/bulk` through `Access` for nodes the caller doesn't own, calling the store as the owner with the caller as actor; verify with handler tests for reader 404, editor success, share root `root_immutable`, move into another tree 404 and a mixed bulk 404 with nothing changed
- [ ] 3.2 Add `GET /api/favourites?shared=<id>` with `node`, `owner`, `level` and per-folder `level` where it rises, 404 for anything not shared with the caller; verify with handler tests, including mixed levels
- [ ] 3.3 Add `createdBy` (`id`, `slug`, `name`) to favourite nodes when it differs from the owner and still exists, in the tree, the shared listing and the details; verify that the dashboard lookup never contains it
- [ ] 3.4 Allow the offline copy routes for share holders (GET for `read`, POST for `edit`, the rate limit on the caller); verify with handler tests
- [ ] 3.5 Keep `/api/tags`, the bookmark import and app-token roots owner-only; verify with tests that an editor gets 404 for `PATCH /api/tags/{id}` and 400 `invalid_root` for an app token on Ann's folder

## 4. Shares and invitations for folders

- [ ] 4.1 Add the share type `folder` to `internal/shares` (owner check, `cannot_share_root` for the root, 404 for links and others' folders) for list, create, patch and delete; verify with `go test ./internal/shares ./internal/httpapi`
- [ ] 4.2 Add folder invitations to `internal/invitations` (create, revoke, preview, list, accept with raising, `deletion_scheduled`, redirect data `folderId`); verify with `go test ./internal/invitations`
- [ ] 4.3 Add the folder variant of the invitation email (en, de, text and HTML) with golden files; verify with `go test ./internal/mail`
- [ ] 4.4 Add `folders` to `GET /api/shared-with-me`, listing a nested share only when its level is higher, and leaving out owners scheduled for deletion; verify with handler tests

## 5. Widgets on shared folders

- [ ] 5.1 Add the viewer's user ID to `dashboards.Viewer`, and resolve explorer, link list and recent favourites widgets on someone else's folder by the table in design.md (data as the folder owner, shown to the widget owner, to others only with the flag on and their own access, never signed out, placeholder for editors, "no longer available" for an owner without access), caching `Access` per request; verify with store tests for every row
- [ ] 5.2 Validate on layout save that a new or changed widget on someone else's folder has `read` access for its owner, and that a link list's tag is on a link inside that folder; verify `invalid_layout` for an unshared folder and that saving still works after access was lost
- [ ] 5.3 Verify with a test that a public visitor's and an unauthorised viewer's response has no trace of such a widget, and that it has no details or add data

## 6. Export and import

- [ ] 6.1 Keep `created_by` out of the export, list it as left out in the table coverage test in `backend/internal/export`, and verify that Ann's export contains a node Bob added and Bob's export contains nothing from Ann's tree; keep the format version
- [ ] 6.2 Verify with `go test ./internal/dataimport` that imported nodes get the importing user as `created_by` and show no `createdBy`

## 7. API documentation

- [ ] 7.1 Update `backend/internal/httpapi/openapi/boardly.yaml`: the share type `folder` and its routes, `cannot_share_root`, folder invitations, `GET /api/favourites?shared=`, `createdBy` on nodes, `folders` in shared-with-me, the type `folder` in preview, list and accept; verify `TestOpenAPIDocumentsMatchRoutes` passes

## 8. Frontend: shared folder view

Load the `frontend-design` skill before the UI work in groups 8 to 10.

- [ ] 8.1 Add the API client and types for the shared listing, `createdBy`, folder shares and `folders` in shared-with-me; verify with `pnpm exec vitest run src/features/favourites src/features/sharing`
- [ ] 8.2 Add the shared mode of `/favourites?shared=<id>`: header with folder name, "Shared by <name>" and level, actions per node from the derived level, no tag management, import or share actions, search and tag filter within the folder, `?folder=` inside it, and the "isn't available" state; verify with page tests for reader, editor and mixed levels
- [ ] 8.3 Show "Added by <name>" in tree rows and the details dialog; verify with component tests

## 9. Frontend: sharing folders

- [ ] 9.1 Add the "Share" action to own folders except the root, open the share dialog for the type `folder` without "Public" and with the hint that the contents are included, and show a share icon on shared folders; verify with tests
- [ ] 9.2 Add the "Folders" section to the "Shared with me" page and folder invitations there and on `/invitation` (wording and redirect to the shared view); verify with page tests

## 10. Frontend: widgets

- [ ] 10.1 Offer shared folders under "Shared with me" in the folder picker of the explorer, link list and recent favourites settings, limit the link list's tag choice to tags inside the folder, and show the "only people who also have access" hint; verify with dialog tests
- [ ] 10.2 Hide details buttons and "add" in widgets on shared folders, and show "This folder is no longer available"; verify with widget tests

## 11. Docs and checks

- [ ] 11.1 Update `README.md` (sharing section) and `CHANGELOG.md` for folder sharing and "Added by"
- [ ] 11.2 Run `make check` and `make test` once at the end and verify they pass
- [ ] 11.3 Confirm in the running app that Bob with `read` on Ann's "Recipes" can browse but not change it, that with `edit` he can add a link that Ann sees with "Added by Bob" but can't rename "Recipes", that Carol sees Bob's link list on "Recipes" only while she has her own access, and that a signed-out visitor never sees it

## Workflow follow-up

- Archive the change with `/opsx:archive` once it is done, which syncs the delta specs into `openspec/specs/`.
