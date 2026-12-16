# Tasks

## 1. Inbox and preferences on the account (backend)

- [x] 1.1 Add migration `0042_todo_inbox.sql` with `users.inbox_project_id` (FK to `todo_projects`, `ON DELETE SET NULL`) and `todos_include_shared` (1), `todos_show_subtasks` (1) and `todos_show_completed` (0), plus an index on `todos(project_id, done)` if none exists. Verify that the migration tests pass (`go test ./internal/db`).
- [x] 1.2 Extend `users.User` with `InboxProjectID` and `TodoPrefs`, and `users.Patch` with `InboxProjectID **string` (own projects only, else `invalid_project`) and a partial `TodoPrefs`. Wire both through `PATCH /api/me` in `httpapi/auth.go` with the `invalid_request` rules. Verify with tests for the default values, replacing and clearing the inbox, refusing a shared or another user's project, a non-boolean or empty `todoPrefs`, and the inbox cleared when the project or its parent is deleted (`go test ./internal/users ./internal/httpapi`).
- [x] 1.3 Update `boardly.yaml` (`User` schema: `inboxProjectId` and `todoPrefs`; `PATCH /api/me` body and errors). Verify that `TestOpenAPIDocumentsMatchRoutes` still passes.

## 2. All todos endpoint (backend)

- [x] 2.1 Add `todos.Store.AllTodos(ctx, viewerID, shared, all)` on top of `Projects`, returning the projects in side panel order with levels and the todos with section position, `subtaskCount` and `subtaskDoneCount`. Verify with store tests: own only, own plus shared, a share removed, done included or excluded, and the counts (`go test ./internal/todos`).
- [x] 2.2 Add the shared ordering in Go: the due key (date, all-day before timed, time in UTC, floating as local), priority rank, project index, section position, position path and ID, with subtasks placed by their own key and carrying their parents' titles. Verify with table-driven tests that cover the spec scenarios ("Same day by priority", "Time after all-day", a subtask by its own date).
- [x] 2.3 Add `GET /api/todos` with `done=open|all` and `shared=true|false` (400 `invalid_request` otherwise) and 401 without a session. Verify with httptest tests for the scenarios in the `todos` delta spec.
- [x] 2.4 Document `GET /api/todos` in `boardly.yaml`, with the `Todo` schema extended by the subtask counts for this response. Verify that `TestOpenAPIDocumentsMatchRoutes` passes.

## 3. Todo list widget (backend)

- [x] 3.1 Extend `todoListConfig` with `scope`, `includeShared`, `showSubtasks` and `groupByDue`. In `Normalize`, apply the defaults for missing fields, require `projectId` only for `scope: "project"` and drop it for `"all"`, and reject an unknown scope or `groupByDue` with a sort other than `due`. Verify in `TestTodoListConfig` that old configs normalize to the defaults and that invalid combinations give `invalid_layout`.
- [x] 3.2 In `Resolve`, use `AllTodos` for `scope: "all"`, leave out subtasks when `showSubtasks` is off, use the grouped flat ordering (subtasks as own rows with `parents`) when `groupByDue` is on, set project titles for "all" (owner only), and add `canAdd` and the target project ID to the owner's data. Verify with `TestTodoListResolve`/`TestTodoListShared` cases for all projects with and without shared ones, hidden subtasks, grouped order and count, visitors getting no project titles with "all", and `canAdd` false for `read` projects.
- [x] 3.3 Update the todo list widget config schema in `boardly.yaml` with the new fields. Verify that the YAML parses (OpenAPI test passes).

## 4. Export and import

- [x] 4.1 Raise `export.Version` to 6, add `Profile.InboxProjectID`, and select `inbox_project_id` in `export/read.go`. Verify that the export tests pass, including the version scenario, "Inbox in the profile", a widget with `scope: "all"`, and the table coverage test for the new `users` columns (preferences listed as intentionally not exported).
- [x] 4.2 Accept version 6 in `dataimport/parse.go` and set the inbox in the profile-defaults step only when `todos` is imported, the user has no inbox and the project was imported. Verify with import tests for "Inbox set", "Existing inbox kept", "Inbox without todos", version 7 rejected, and an imported todo list with `scope: "all"` as well as an old one without the new fields.
- [x] 4.3 Run the backend checks once for groups 1–4: `cd backend && go vet ./... && test -z "$(gofmt -l .)" && go test ./...`.

## 5. Shared frontend pieces

- [x] 5.1 Load the `frontend-design` skill before the UI work in groups 5–8.
- [x] 5.2 Add to `features/todos/api.ts` and `features/auth` the `inboxProjectId` and `todoPrefs` fields of the user, a `setInbox`/`saveTodoPrefs` helper via `PATCH /api/me`, and `allTodosQueryOptions({ shared, done })` for `GET /api/todos`. Verify with `pnpm exec tsc --noEmit`.
- [x] 5.3 Add `features/todos/allTodos.ts` with the TypeScript ordering (the same key as in Go) and `groupByDue(rows, now)` that splits into the due date groups (done todos never overdue). Verify with `allTodos.test.ts`, which mirrors the Go table cases plus time zone cases for overdue times.
- [x] 5.4 Add en/de translations for every new string (all todos, groups, switches, inbox menu and label, widget settings, add action, share todo form). Verify that `pnpm check` passes and that no key is missing in `de`.

## 6. Todos page

- [x] 6.1 In `ProjectPanel.tsx`, add the "All todos" entry above "Projects" (link to `/todos`, highlighted, open count, closes the drawer on mobile), the "Set as inbox" / "Remove as inbox" menu entries on own projects only, and the inbox icon in place of the colour dot. Verify with tests: the entry is highlighted on `/todos`, the menu entry is missing on a shared project, and the icon moves when the inbox changes.
- [x] 6.2 Replace `TodosHome` with the all-todos view: heading, the three switches saved through `todoPrefs`, the grouped list using `TodoRow` with the project chip and the "›" parent prefix or the "1/3" count, no drag handles, the "Move to project…" menu, ticking off with the 2 second hide and "Undo", disabled checkboxes for `read`, the "No open todos" state, and the empty state only without any projects. Verify with tests for the scenarios of "All todos view", "All todos groups", "Subtasks in all todos", "Rows in all todos" and "Completing in all todos".
- [x] 6.3 Add the todo dialog on `/todos?todo=<id>` (back closes it, the list reloads after changes). Verify with a test that opens it by URL.
- [x] 6.4 Add quick add above the groups with a project picker preset to the inbox, disabled "Add" without a project, and the picked project kept for the page's lifetime. Verify with the scenarios "Add to the inbox", "Pick another project" and "No inbox".

## 7. Todo list widget (frontend)

- [x] 7.1 Extend `TodoListConfig` and the settings dialog: the "Show" scope, the project and "Include subprojects" only for one project, "Include shared projects" only for all, "Show subtasks", and "Group by due date" only with the sort "Due date" (cleared when the sort changes). Verify with tests for the "Add a todo list", "All projects" and grouping-availability scenarios.
- [x] 7.2 Render grouped rows (group headings, "›" parent prefix) for the owner and for visitors, and project titles only when the server sends them. Update the edit-mode draft view so that it uses `GET /api/todos` for "all" and the shared ordering and grouping helpers. Verify with `TodoList.test.tsx` cases for groups, the count across groups, hidden subtasks, and a visitor view without project titles.
- [x] 7.3 Add the owner's "Add todo" inline form (title, due date, priority), targeting the widget's project or the inbox, or a picker without an inbox, hidden when `canAdd` is false, in edit mode and for visitors, keeping the title on failure and reloading the dashboard data after adding. Verify with tests for the "Add to the project", "Add to the inbox", "Read-only project", "Visitor" and "Failed save" scenarios.
- [x] 7.4 Show the project choice in the widget's add form always, preset to the widget's project (scope "One project") or the inbox, keeping a picked project while the form is open. Check the page and the widget at phone width: the all-todos heading gets its own line, and the add form keeps "Cancel" and "Add" together. Verify with tests for "Add to another project" and "No inbox".
- [x] 7.5 Split "Scheduled" into "Today", "Tomorrow" and "Upcoming", and show done todos with a past due date under "Earlier": `dueLabel` gains `days`, `dueGroups`/`dueGroup` use it, for the page and the widget, with en/de titles. Verify with `allTodos.test.ts` cases for each group (including a due time passed today and a time zone that moves the day) and the "Groups" scenarios of the page and the widget.
- [x] 7.6 Replace "Show completed" in the all view by "Recently completed": `GET /api/todos` takes `done=open|recent` (open todos plus those completed in the last 7 days, 400 otherwise), `Store.AllTodos` takes the cutoff, and the view's switch, its label and the query use it. Update the OpenAPI document. Verify with store and httptest tests for "Recently completed" and "Invalid parameter", and page tests for "Old done todo".

## 8. Share page

- [x] 8.1 Add "Todo" to the `/share` switch (never the starting choice, values kept when switching) and the "Save todo" form: title and description prefilled as specified, the project picker (own and editable shared projects, preset to the inbox), due date and priority (default normal), saving to `POST /api/todos` with the description from plain text, the confirmation with a link to `/todos/<project>?todo=<id>`, the error kept in the form, and the hint with a link to `/todos` without projects. Verify with `SharePage.test.tsx` cases for each scenario of "Save todo from a share", "Saving a todo from a share" and "Project choice for a shared todo".
- [x] 8.2 Run the frontend checks once for groups 5–8: `cd frontend && pnpm check && pnpm exec tsc --noEmit && pnpm test`.

## 9. Integration

- [ ] 9.1 Run the app and check by hand: set an inbox, share a URL into `/share` as a todo, see it under "No date" in the all view, add a todo-list widget with "All projects", grouped, add a todo from it, and view the dashboard as a visitor. Verify that the result matches the specs.
- [x] 9.2 Add a `CHANGELOG.md` entry for the all-todos view, the inbox, the share page todo option and the widget options. Verify that the entry is under the unreleased section.

## Workflow follow-up

- Archive the change with `/opsx:archive` after review, which syncs the deltas into `openspec/specs/`.
