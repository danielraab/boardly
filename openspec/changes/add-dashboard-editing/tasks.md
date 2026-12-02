# Tasks

## 1. Widget owner in the database

- [x] 1.1 Add `0032_widget_owner.sql`, which rebuilds `dashboard_widgets` with `owner_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE` (filled from `dashboards.user_id`), `added_version INTEGER NOT NULL DEFAULT 0` and an index on `owner_id`, keeping IDs, parents and positions; verify with a migration test that existing widgets keep their tree and belong to the dashboard's owner
- [x] 1.2 Set `owner_id` and `added_version` in `insertWidgets` and in the dashboard import (`dashboards/import.go`), with sections always owned by the dashboard's owner; verify with `go test ./internal/dashboards` that imported widgets belong to the importer
- [x] 1.3 Verify with a test in `internal/db` that deleting a user removes their widgets on another user's dashboard and leaves that dashboard's sections and other widgets unchanged

## 2. Access and the lookup

- [x] 2.1 Add the effective level of a viewer (`owner`, `edit`, `read`, `public`) to the dashboard lookup, extending the `sharedWithViewer` query to return the highest level, and return `access` and, for `edit`, the dashboard's `id` in `View`; verify with `go test ./internal/dashboards` for owner, editor through a person share, editor through a group, reader and public visitor
- [x] 2.2 Resolve each content widget as its owner (`Viewer` per widget) with the rules in design.md: never public for others' widgets, `hidden` placeholders for viewers who can edit, `unavailable` for owners without edit access, `mine`, and `owner` (slug, name) only for viewers who can edit; load the widget owners' access once per lookup; verify with store tests covering every row of the design table, including an owner scheduled for deletion keeping access
- [x] 2.3 Verify with a test that placeholders and unavailable widgets carry no `config` or `data`, and that a public visitor's response has no trace of an editor's widget whose "Show to other viewers" is on

## 3. Layout save merge

- [x] 3.1 Let `SaveLayout` accept the dashboard's owner and anyone with edit access (404 for everyone else), plus `override`, and implement the merge rules from design.md: new widgets with empty IDs owned by the saver, stored config/owner/kind for others' widgets, unknown content IDs dropped, unknown section IDs saved as new sections; verify with `go test ./internal/dashboards`
- [x] 3.2 Implement deleting by omission: allowed for the widget's owner and the dashboard's owner, 403 `layout_forbidden` for a seen widget the saver may not delete, and unseen widgets (`added_version` above the base version) kept at the end of their stored section, the first top-level section or a new untitled section; verify with tests for an editor removing someone else's widget, the owner overriding with an editor's new widget, and a section deleted in the draft while a widget was added to it
- [x] 3.3 Wire `override` and `layout_forbidden` into `PUT /api/dashboards/{id}/layout` in `httpapi`, and verify with handler tests for editor save, reader 404, conflict 409, override 200 and forbidden 403

## 4. Shares and invitations with `edit`

- [x] 4.1 Accept `edit` in `POST /api/shares/dashboard/{id}` and in dashboard invitations, and add `PATCH /api/shares/dashboard/{id}/{shareId}` (owner only, 404 for editors and others); verify with `go test ./internal/shares ./internal/httpapi`
- [x] 4.2 Raise an existing lower share when accepting an `edit` invitation and never lower one; verify with `go test ./internal/invitations`
- [x] 4.3 Return the effective level in `GET /api/shared-with-me` and the level in the invitation preview and list; verify with handler tests
- [x] 4.4 Change the invitation email (en, de, text and HTML) to say "edit" for `edit` invitations, and add golden files for it; verify with `go test ./internal/mail`

## 5. API documentation

- [x] 5.1 Update `backend/internal/httpapi/openapi/boardly.yaml`: the layout request (`override`, empty `id` for new widgets, 403 `layout_forbidden`), the lookup response (`access`, `id` for editors, widget `mine`, `state`, `owner`), the share level `edit`, the new `PATCH` share route and the levels in shared-with-me and invitations; verify `TestOpenAPIDocumentsMatchRoutes` passes

## 6. Export

- [x] 6.1 Export only the widgets a dashboard's owner owns (sections always), and nothing for widgets the user owns on others' dashboards; keep the format version; verify with `go test ./internal/export`, including the table coverage test and a test with an editor's widget on the exported dashboard

## 7. Frontend: access and widgets

Load the `frontend-design` skill before the UI work in groups 7 to 9.

- [x] 7.1 Add `access`, widget `mine`, `state` and `owner` to the dashboard types and the API client, and send new widgets with an empty `id` on save (keep the local UUIDs while editing); verify with `pnpm exec vitest run src/features/dashboards`
- [x] 7.2 Replace `useCurrentDashboard()?.isOwner` in every widget kind with the widget's `mine`, both for loading the owner's data in edit mode and for actions on the data; verify with the widget tests, including a test that a widget that isn't `mine` offers no actions to the dashboard's owner (every kind reads ownership through the same `useOwnsWidget` hook)
- [x] 7.3 Render `hidden` placeholders ("Only visible to <name>") and `unavailable` widgets ("This content isn't available", plus "<name> no longer has access." for viewers who can edit), in en and de; verify with component tests

## 8. Frontend: editing as an editor

- [x] 8.1 Show "Dashboard actions" with only "Edit layout" for `access` `edit`, and honour `?edit=true` for editors; verify with tests for owner, editor and reader
- [x] 8.2 Lock the settings dialog of others' widgets to the width with "This widget belongs to <name>…", offer delete only for own widgets or to the dashboard's owner, and show the "never publicly" hint next to "Show to other viewers" on widgets not owned by the dashboard's owner; verify with dialog tests
- [x] 8.3 Disable deleting a section that contains others' widgets for non-owners, with the explanation; verify with a test
- [x] 8.4 Replace the conflict message with the question and "Save anyway", "Discard my changes" and "Keep editing", where "Save anyway" resends with `override`; verify with `LayoutEditor` tests for each action

## 9. Frontend: share dialog and shared pages

- [x] 9.1 Add the level choice ("Can view" / "Can edit") for invitations and groups, and per entry in the list (saving right away through `PATCH`); verify with share dialog tests
- [x] 9.2 Show "Can edit" on the "Shared with me" page, and the view/edit wording for invitations on that page and on `/invitation`; verify with page tests

## 10. Docs and checks

- [x] 10.1 Update `README.md` (sharing section) and `CHANGELOG.md` for editing shared dashboards, and verify they describe the edit level and widget ownership
- [x] 10.2 Run `make check` and `make test` once at the end and verify they pass
- [ ] 10.3 Confirm in the running app that Bob, with an edit share, can add a widget, move Ann's widgets but not change or delete them, that Ann sees Bob's hidden widget as a placeholder and can delete it, that Bob's widget is not shown on the public dashboard, that lowering Bob's share to read shows his widget as not available, and that a conflict offers "Save anyway" and keeps a widget added in the meantime

## Workflow follow-up

- Archive the change with `/opsx:archive` once it is done, which syncs the delta specs into `openspec/specs/`.
