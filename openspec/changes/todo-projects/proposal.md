## Why

Boardly's notes can hold quick checklists, but there is no place to plan work the way Todoist does: projects with sections, todos with subtasks, due dates and priorities. This change adds that as its own area, `/todos`, and lays the data model that the board view, project sharing, the todo widget and CalDAV sync (the follow-up changes `todo-board`, `todo-sharing`, `todo-widget` and `todo-caldav`) build on.

## What Changes

- New **todo projects**: per user, nestable up to 3 levels, each with a title, an optional colour from the note palette, and an order among its siblings.
- New **sections** inside a project (Todoist style): named, ordered groups of todos. Todos can also be in no section. Sections are organisational only and say nothing about whether a todo is done.
- New **todos**: a title, an optional description (a reduced note document: no task lists, attachments or locations), a priority (`urgent`, `high`, `normal` (default), `low`), an optional due date with an optional time and time zone, and a done flag with the time it was completed. Todos nest Todoist style: up to 4 levels of subtasks below a top-level todo, children always in their parent's project and section. Completing a todo completes its subtasks, and reopening a subtask reopens its parents. Moving or deleting a todo takes its subtasks with it.
- New REST API under `/api/todo-projects`, `/api/todo-sections` and `/api/todos`, with optimistic versioning per todo (`version_conflict`, no merge).
- Per-user project preferences, starting with "Show completed". The board change adds the chosen view.
- New page `/todos` with a project side panel (tree), the project's list view (todos as an indented tree grouped by section, quick add, checkboxes, drag and drop to reorder, nest and move between sections, with keyboard alternatives), and a todo dialog with the description editor, linked in the URL.
- "Todos" link in the user menu after "Notes".
- Export format **version 5** with `todoProjects`, `todoSections` and `todos`. Import gets a new part `todos`.

## Capabilities

### New Capabilities
- `todo-projects`: the project and section entities, their nesting and order rules, their API, and per-user project preferences.
- `todos`: the todo entity (title, description, priority, due, done, nesting, order), the rules for completing, moving and deleting todos with their subtasks, and the todos API.
- `todo-page`: the `/todos` page: project side panel, list view, quick add, drag and drop, the todo dialog and the reduced description editor.

### Modified Capabilities
- `app-shell`: the signed-in user menu gets "Todos" / "Todos" linking to `/todos`, after "Notes".
- `data-export`: the export document gets `todoProjects`, `todoSections` and `todos` and its version becomes `5`. Per-user project preferences are listed as left out.
- `data-import`: the import accepts version `5`, has the new part `todos`, and imports projects, sections and todos with their references.
- `account-deletion`: deleting an account also deletes its todo projects, sections, todos and project preferences.

## Impact

- **Backend**: new package `backend/internal/todos` (store, validation, tree rules), new migration `0037_todos.sql` (tables `todo_projects`, `todo_sections`, `todos`, `todo_project_prefs`), new handlers in `backend/internal/httpapi`, the description validator built on `backend/internal/notes` document code with a reduced block set, and account deletion removing the new tables' rows through foreign keys.
- **Frontend**: new routes `todos.tsx`, `todos.index.tsx` and `todos.$projectId.tsx`, a project tree side panel, list view components with `@dnd-kit` (already a dependency), a todo dialog reusing the Lexical note editor with a reduced toolbar and node set, and en and de translations under `todos.*`.
- **API docs**: the new routes and their schemas go into `backend/internal/httpapi/openapi/boardly.yaml`.
- **Export and import**: the export gains three arrays and moves to version 5. The import accepts versions 1 to 5 and adds the part `todos`. The table coverage test in `backend/internal/export` gets the new tables, with `todo_project_prefs` listed as left out.
- **Dependencies**: none new.
