## Why

Todos are most useful where they're seen every day. Boardly's dashboards are people's start page, so a widget that lists the open todos of a project, and lets them be ticked off right there, brings the todo feature to where the user already is.

## What Changes

- A new widget kind **"Todo list" / "Todoliste"** in a new "Todos" group of the widget picker.
- Settings: the project (own projects, and projects shared with the widget's owner), "Include subprojects", the sort ("Manual", "Due date", "Priority", "Added"), the number of todos (1–100, default 10), an optional title, a size (`S`, `M`, `L`), and "Show to other viewers".
- It lists the **open** todos of the project, with subtasks indented below their parent, and with the project's name when subprojects are included.
- The widget's owner can **tick todos off** in the widget, when their level on the project allows it. A ticked todo stays visible, checked and struck through, and can be unticked again until the page is reloaded. Activating a row opens the todo's dialog on top of the dashboard, without leaving it.
- Visitors see the widget only with "Show to other viewers" on, and then only the titles, due dates, priorities and nesting of the listed todos.

## Capabilities

### New Capabilities
- `todo-widget`: the todo list widget kind: settings, which todos are shown and in which order, rows, ticking off, empty and deleted states, and what visitors get.

### Modified Capabilities
- `dashboard-editing`: the widget picker gets the group "Todos" with "Todo list".
- `widget-ownership`: a todo list on a project shared with its owner shows the project owner's todos, and ticking off a todo is one of the actions only the widget's owner gets.

## Impact

- **Backend**: a new widget kind `todo_list` in `backend/internal/widgets` (normalize, and resolve for owner and visitors) using the todos store's access checks, and registration in the dashboard store.
- **Frontend**: the widget component, its settings dialog with a project tree picker (own and shared), the picker group, ticking with the existing todo `PATCH`, and en and de strings.
- **API docs**: the widget's config and data schemas in the layout schemas of `backend/internal/httpapi/openapi/boardly.yaml`. No new routes.
- **Export and import**: the widget's configuration is exported as stored, like every widget's. The import already maps every ID in a widget's configuration to the imported item ("References between imported items"). `todo-projects` prepared the project mapping for this, and this change adds a test with a todo list widget. No change to the format or its version.
