# Design

## Context

See proposal.md for the motivation. The relevant parts of the current code:

- `todos.Store.Projects(ctx, userID, shared)` already returns the user's own projects and, with `shared`, the projects shared with them, each with the user's `Level`. `todos.Store.OpenTodos` (used only by the widget) starts from one root project with a recursive CTE and returns `ListedProject`s plus the open `ListedTodo`s.
- `widgets/todolist.go` turns those into rows with `listTodos` (tree, sort per level, flatten, cut at `count`). The frontend's edit-mode draft view (`dashboards/widgets/todoList/list.ts`) repeats that logic over `GET /api/todo-projects/{id}/todos`, because a draft widget has no server data yet.
- The project page always loads `?done=all` and filters done todos in the browser, so its "1/3" counts come from the loaded list.
- Account-level defaults (`share_folder_id`, `note_category_id`) live on `users`, are returned by `GET /api/me`, changed by `PATCH /api/me`, exported in `profile`, and set on import only when the user has none.
- Export version 5. The importer rejects versions above `export.Version`, and the todo list kind's `Normalize` rejects a config without `projectId`.

## Goals / Non-Goals

**Goals:**
- One query for "all todos the user can open", shared by the page endpoint and the widget, so both agree on which todos count and in which project order.
- One grouping and ordering rule for "Overdue / Earlier / Today / Tomorrow / Upcoming / No date", written once on each side (Go for the widget's server data, TypeScript for the page and the widget's draft view), with the same tests on both sides.
- Existing todo list layouts keep working without a data migration.

**Non-Goals:**
- No drag and drop and no sections in the all view.
- No inbox for other users' projects. No per-device preferences.
- No change to CalDAV: the inbox is not exposed there.

## Decisions

### Inbox stored on `users`, not as a project flag
A nullable `users.inbox_project_id REFERENCES todo_projects(id) ON DELETE SET NULL`. A single column enforces "at most one" without a partial unique index or a transaction that clears the old flag, and deleting the project (directly or through a deleted parent, whose subprojects are deleted in SQL) clears it. "Own projects only" is checked in `users.Patch` with `SELECT 1 FROM todo_projects WHERE id = ? AND user_id = ?` → `invalid_project`. This matches `share_folder_id` and `note_category_id`, so export, import and `/api/me` follow their existing code paths.
*Alternative*: `todo_projects.is_inbox` with a unique partial index on `(user_id) WHERE is_inbox`. This was rejected because it needs a two-step update and would put an owner-only setting on a row that people with a share also read.

### All-view preferences as `users` columns, exposed as `todoPrefs` on `/api/me`
`todos_include_shared`, `todos_show_subtasks` and `todos_show_completed` are booleans with defaults 1/1/0. They're per-user, not per-project, so `todo_project_prefs` doesn't fit, and `/api/me` is already the account settings endpoint the frontend caches. `PATCH /api/me` takes a partial `todoPrefs` object. Like project preferences, they aren't exported.
*Alternative*: a new `PUT /api/todos/prefs`. That's one more route and query key for three booleans.

### `Store.AllTodos(ctx, viewerID, shared, all bool)`
It builds on `Projects(ctx, viewerID, shared)` to get the accessible projects in tree order with their levels (own projects first, then shared ones grouped by owner as in the side panel). Then it runs one query `WHERE t.project_id IN (...)` (with `t.done = 0` unless `all`), plus the section position for ordering and per-todo `subtaskCount`/`subtaskDoneCount` from a correlated `COUNT` over `todos` with `parent_id = t.id`. It returns the projects (as `ListedProject`, with depth-first order and level) and the `ListedTodo`s. `OpenTodos` stays for the single-project scope. The widget calls `AllTodos(owner, includeShared, false)` for `scope: "all"`.
The handler for `GET /api/todos` returns `{"todos": [...]}`. The frontend already has the project list from `GET /api/todo-projects`, which it needs for titles, colours and levels.
*Recently completed instead of all done*: with `done=recent` the query adds `OR (t.done = 1 AND t.completed_at >= ?)`, the cutoff being 7 days before the request, formatted with `db.FormatTime` like every stored `completed_at`, so the text comparison is a time comparison. A full done history across all projects would grow without bound and bury the open work under an "Earlier" group of thousands of rows; the project page keeps the full history per project. The preference keeps its name `showCompleted`, now meaning "Recently completed" in this view.

*Why counts in the response*: the all view loads only open todos by default. Loading `done=all` across every project, as the project page does, would grow without bound, and the counts are needed when "Show subtasks" is off.

### Grouping rule
`group(todo, now)`: no `due` → "No date". An open todo whose due date is before today, or whose due time today has passed, in the viewer's browser → "Overdue". Otherwise by the due day in the browser's zone (`dueLabel(...).days`): before today (only done todos get here) → "Earlier", today → "Today", tomorrow → "Tomorrow", later → "Upcoming". Groups are computed **in the browser**, for the page and for the widget (owner and visitors). The server only sorts, by due date. Grouping buckets the already-sorted rows and keeps their order within each group, so it never changes which rows fall within `count`: those are still the first `count` by due date. Only "Overdue" can hold rows of today that sort after rows of "Earlier", which is harmless. This keeps the server's time zone out of the result.
Sort key, shared by Go and TypeScript: `(hasDue ? 0 : 1, due.date, hasTime, due time converted to UTC (floating times compared as local), priorityRank, projectIndex, sectionPosition, depth-first position path, id)`. With subtasks shown, each subtask is placed by its own key, and its `parents` (titles, top to bottom) are attached for the "›" prefix.

### Widget config shape
`todoListConfig` gains `Scope string` (`"project"`, default when empty), `IncludeShared *bool` (nil → true), `ShowSubtasks *bool` (nil → true) and `GroupByDue bool`. `Normalize` fills the defaults and writes them out, so stored layouts become explicit the next time they're saved, and `Resolve` treats missing fields as the defaults, so no migration is needed. `projectId` is required only for `scope: "project"`, and for `scope: "all"` it's dropped. The draft view in edit mode uses `GET /api/todos?shared=…` for `scope: "all"`.
For visitors with `scope: "all"`, `ProjectTitle` is never set. `Parents` (the titles of a subtask's parents, top to bottom) is sent only when grouped with subtasks shown, as the spec requires for the "›" prefix.

### Adding todos from the widget
The form always shows `TargetProjectSelect` (the same select as the all-todos quick add), preset to the widget's project or `me.inboxProjectId`, so the owner can add to any project from any widget. It uses `POST /api/todos` from the browser with the chosen project, then invalidates `dashboardViewQueryKey`. The resolve response gains `canAdd` and `projectId` (scope `project`) for the owner, so the widget knows whether to show the action without loading the project list. No new server route.

### Share page todo form
A third mode in `SharePage.tsx`. `sharedTodo` in `sharedLink.ts` builds on `sharedNote` for the title/text/URL split. The project choice is `TargetProjectSelect`, the select of the all-todos quick add (own and editable shared projects, as trees), not the widget's radio `ProjectPicker`. The due date and priority pickers come from `features/todos`. The note form leaves the plain-text conversion to the server (`POST /api/notes` with `text`), but `POST /api/todos` only takes a document. So `docFromText` in `features/notes/document/fromText.ts` ports the server's `notes.FromText` (paragraphs, line breaks, http(s) links), and the description is sent as a document. That keeps the API unchanged. It calls `POST /api/todos`.

### Export version 6
`export.Version = 6` and `Profile.InboxProjectID *string \`json:"inboxProjectId"\``. The reader selects `inbox_project_id`. The importer accepts version 6, and in the profile-defaults step sets `inbox_project_id` only when `todos` is among the parts, the user has none, and the file's ID was imported (it's in the todo importer's ID map). Widget configs are remapped generically. A config with `scope: "all"` has no project ID to remap. Older configs get their defaults from `Normalize`.

## Risks / Trade-offs

- [Large accounts make `GET /api/todos` heavy] → Only open todos by default, one query, and indexes on `todos(project_id, done)` (add one in the migration if it's missing). The count subquery uses the `parent_id` index.
- [The IN list exceeds SQLite's variable limit for users with thousands of shared projects] → Not realistic for a personal start page. If needed, chunk by 500.
- [Go and TS ordering drift apart] → Table-driven tests with the same cases in `widgets/todolist_test.go` and `todos/allTodos.test.ts`.
- [Owner/visitor group boundaries depend on the viewer's time zone] → Accepted. A todo due "today 23:30 floating" may be "Overdue" for a visitor in another zone. The order is the same for everyone.
- [Version 6 exports can't be imported by older servers] → That's what the version bump signals. Older exports still import.

## Migration Plan

Migration `0042_todo_inbox.sql`: add `users.inbox_project_id` (FK, `ON DELETE SET NULL`) and the three preference columns with defaults. The backend and frontend ship together in one binary. Rolling back the binary leaves unused columns behind, which is harmless. No backfill.
