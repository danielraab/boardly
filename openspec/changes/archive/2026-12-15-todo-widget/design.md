## Context

Widget kinds live in `backend/internal/widgets`, each with `Normalize` (validates the config on save), `Resolve` (data for the owner or a visitor) and `VisitorConfig`. The note list widget is the closest model: a tree setting with "Include subcategories", a sort, a count, a size, a title and "Show to other viewers", and owner-only actions such as ticking a task. Todo access, including shares, is in the todos store since `todo-sharing`.

## Goals / Non-Goals

**Goals:**
- A todo list widget that follows the note list's settings and visitor rules, so it feels like the other widgets.
- Ticking off from the dashboard, without the list jumping while the user works through it.

**Non-Goals:**
- Adding or editing todos in the widget, filters by priority or due date, and cross-project lists such as "everything due today".
- Ticking by visitors or by dashboard editors who don't own the widget.

## Decisions

### Config

```json
{ "projectId": "…", "includeSubprojects": true, "sort": "manual|due|priority|created",
  "count": 10, "title": "", "size": "M", "showIfPublic": false }
```

The kind is `todo_list`, and "Show to other viewers" is `showIfPublic`, as in every other widget kind.

`Normalize` rejects a missing project, an unknown sort, a count outside 1–100, a title over 200 characters and a size other than `S`, `M` or `L` with `invalid_layout`. As with the note list, the project doesn't have to exist when the layout is saved.

### Which todos and in which order

```
 1. take the open todos of the project (and, with includeSubprojects, of every subproject
    the owner can reach)
 2. build the trees: subtasks stay below their parent (a done todo has no open subtask,
    so every open subtask's parent is listed too)
 3. sort siblings at every level by the sort:
      manual    project order (subprojects after their parent, depth first), then section
                order with "No section" first, then position
      due       due date and time (in the todo's zone; floating times at their time and
                date-only at the start of their day, in the server's zone), todos without
                a due date last
      priority  urgent, high, normal, low, then like due
      created   creation time, newest first
    ties are broken by position, then ID
 4. flatten depth first and cut after `count` rows
```

Cutting after the flattening means the count is the number of rows the user sees, subtasks included. A parent is always listed before its subtasks, so a cut never leaves an orphaned subtask.

Sorting siblings, rather than the flat list, keeps subtasks under their parent for every sort, which is what the user asked for (children indented). A subtask that is due sooner than its parent therefore doesn't move above it. The parent's own place is decided by its own due date.

### Data for the owner and for visitors

The owner gets, per row: `id`, `projectId`, `projectTitle` (only with `includeSubprojects`), `depth`, `title`, `priority`, `due`, `hasDescription`, `version` and `canComplete` (their level is `edit` or `owner`). Visitors get only `depth`, `title`, `priority` and `due`, and `projectTitle` when subprojects are included. They get no IDs, versions or descriptions, and nothing when "Show to other viewers" is off. The same applies when the widget's project is shared with its owner and the dashboard viewer is someone else (`widget-ownership`).

### Ticking without the list jumping

The widget keeps the rows it loaded in local state. Ticking sends `PATCH /api/todos/{id}` with `done: true` and the row's `version`, marks the row and the subtasks in `changed` as done, and keeps them in place. Unticking sends `done: false` and marks the row and any ancestors from `changed` as open. Nothing is removed or added until the widget's data is loaded again, which happens on a page reload or a dashboard reload. Done rows are struck through and in `muted`. On `version_conflict`, the row keeps its previous state, the widget shows a short error, and it loads the data again.

### Opening a todo on the dashboard

Like a note widget's note, a row opens the todo's dialog on the dashboard: the dashboard's search params get `todo` next to `note`, pushed as a history entry so back closes it. `DashboardTodoDialog` loads the todo (`GET /api/todos/{id}`) to learn its project, finds the project in the user's projects, and shows the todos page's `TodoDialog` with `useTodoActions` for that project, read-only at `read`. Failures show in a toast. Closing it invalidates the dashboard view, so the widget shows the changes. It is offered to anyone who can edit the layout outside edit mode, because only they can own a widget; for anyone else the parameter is dropped. A todo that doesn't exist or isn't accessible drops the parameter.

### Picker and settings dialog

The project picker shows the owner's project tree and, under "Shared with me", the shared projects as trees below their owners' names, as the note list's category picker does. "Include subprojects" can always be changed, because every choice is a project.

## Risks / Trade-offs

- [Due sort with mixed zones and floating times] → Floating times count at their time and date-only ones at the start of their day, in the server's zone (in the browser's zone for the draft preview in edit mode), which is close enough for ordering a short list. The rows still show each due date correctly in the browser's zone.
- [A widget with `includeSubprojects` on a large tree loads many todos] → The store query filters `done = 0` and the project set in SQL, and only `count` rows go to the client.
- [Stale rows after someone else changes the project] → A tick on a changed todo gets `version_conflict` and reloads the widget.

## Migration Plan

No migration. The widget kind is registered at start-up.

## Open Questions

None.
