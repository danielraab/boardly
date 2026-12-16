# Proposal

## Why

Todos can only be seen one project at a time, on the todos page and in the todo list widget, so there is no place that answers "what is overdue and what is next, across everything". Quick capture also has no obvious target: neither the share page nor a widget can add a todo without first picking a project.

## What Changes

- `/todos` shows an **"All todos"** view instead of the "Pick a project" placeholder, with an "All todos" entry at the top of the project side panel. It lists the todos of every project the user can open in a flat list, grouped into "Overdue", "Earlier" (done todos), "Today", "Tomorrow", "Upcoming" and "No date". Each row shows its project.
- The all view has the switches "Include shared" / "Geteilte einbeziehen", "Show subtasks" / "Unteraufgaben anzeigen" and "Recently completed" / "Kürzlich erledigte" (todos completed in the last 7 days). They are saved as per-user preferences on the account. Subtasks are shown as rows of their own, with their parent's title in front of them. Ticking off, the todo dialog and "Move to project…" work as in a project. There is no drag and drop.
- A new endpoint `GET /api/todos` lists the todos of all projects the user can open, own ones and optionally shared ones, open ones or all.
- **Inbox**: the user can mark exactly one of their own projects as the inbox ("Set as inbox" / "Als Eingang festlegen" in the project menu). It is stored on the account as `inboxProjectId` (in `GET`/`PATCH /api/me`) and cleared when the project is deleted. The inbox shows an inbox icon in the side panel. Quick add in the all view adds to the inbox, and without an inbox it asks for a project.
- The share page `/share` gets a third choice, **"Todo" / "Todo"**, next to "Link" and "Note". It creates a todo from the shared title, text and URL in the inbox or in a chosen project, with a due date and a priority.
- The **todo list widget** gets:
  - a scope, "Project" / "Projekt" (as today) or "All projects" / "Alle Projekte", and with "All projects" the setting "Include shared projects" / "Geteilte Projekte einbeziehen",
  - "Show subtasks" / "Unteraufgaben anzeigen" (default on, so existing widgets keep showing them),
  - "Group by due date" / "Nach Fälligkeit gruppieren", available with the sort "Due date", which shows the groups "Overdue", "Earlier", "Today", "Tomorrow", "Upcoming" and "No date",
  - an "Add todo" / "Todo hinzufügen" action for the widget's owner, which adds to the widget's project, or with "All projects" to the inbox.
  Visitors of public dashboards don't get project titles from a widget with "All projects".
- The export format goes to **version 6**. It adds the profile's `inboxProjectId` and carries the new widget settings. Imports accept versions 1 to 6 and set the inbox when the user has none.

## Capabilities

### New Capabilities
- `todo-inbox`: the inbox project. Marking and clearing it, its rules (own projects only, at most one, cleared on deletion), its API on `/api/me`, and its use as the default target for capturing todos.

### Modified Capabilities
- `todo-page`: `/todos` shows the all-todos view, and the side panel gets the "All todos" entry and the inbox marker and menu entry.
- `todos`: a new endpoint that lists the todos of all accessible projects.
- `todo-projects`: per-user preferences for the all-todos view.
- `todo-widget`: scope, shared projects, subtasks, due-date grouping, the add action and what visitors see with "All projects".
- `pwa`: the share page switch gets "Todo", and a new "Save todo from a share" form.
- `data-export`: version 6, with the inbox in the profile.
- `data-import`: accepts version 6 and imports the inbox as a profile default.

## Impact

- **Backend**: a migration adds `users.inbox_project_id` (FK with `ON DELETE SET NULL`) and the all-view preference columns. `users` (me, patch, validation), `todos` (a new `AllTodos` store query next to `OpenTodos`, a list handler), `widgets/todolist.go` (config, resolve, grouping) and `httpapi` routes.
- **Frontend**: `features/todos` (the all view, side panel entry, inbox menu entry and marker, quick add with a project picker), `features/dashboards/widgets/todoList` (settings, draft view, grouping, add action), `features/share/SharePage.tsx` (the Todo form), and en/de translations.
- **API**: `GET /api/todos` is new. `GET`/`PATCH /api/me` gain `inboxProjectId` and `todoPrefs`. `boardly.yaml` is updated for all of them, including the new todo list widget config fields.
- **Export/import**: the export document becomes version 6. `profile` gains `inboxProjectId`, and todo list widget configurations may have `scope: "all"` without a project, which a version 5 importer would reject. The import accepts version 6, remaps the inbox like the default folder and category (set only when the user has none and the project was imported), and imports the new widget settings, which older configurations without them get defaults for. The all-view preferences are not exported, like the project preferences.
