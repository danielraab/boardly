## 1. Database

- [x] 1.1 Add migration `0037_todos.sql` with `todo_projects`, `todo_sections`, `todos` and `todo_project_prefs`, foreign keys with `ON DELETE CASCADE` from users, projects and parent todos, and indexes on (`user_id`, `parent_id`, `position`), (`project_id`, `position`) and (`project_id`, `section_id`, `parent_id`, `position`)
- [x] 1.2 Check that account deletion removes the new rows through the cascades, with a test in the account deletion tests

## 2. Description document

- [x] 2.1 Give the note document validator an options struct (allowed block types, size limit) and keep notes on today's options
- [x] 2.2 Add the description options (paragraph, heading, quote, code, divider, bullet and ordered list, 64 KB) and treat a document without text as no description
- [x] 2.3 Tests: task list, attachment and location rejected, size limit, empty document stored as none, notes unchanged

## 3. Projects and sections store

- [x] 3.1 Create package `backend/internal/todos` with project create, update, move (depth limit of 3 over the subtree, no move below itself, dense renumbering of old and new siblings) and delete
- [x] 3.2 Add section create, update, reorder and delete (deleting its todos with their subtasks), with counts for the confirmations
- [x] 3.3 Add per-user project preferences (`showCompleted`) with the default when no row exists
- [x] 3.4 Add the project list with `openCount` per project
- [x] 3.5 Store tests for every scenario of the `todo-projects` spec

## 4. Todos store

- [x] 4.1 Add todo validation: title, priority, due date (date, `HH:MM`, IANA zone through `time.LoadLocation`, zone only with time) and description
- [x] 4.2 Add todo create with position (end of siblings by default) and the subtask rules (same project, section of the parent, depth of 5)
- [x] 4.3 Add one subtree move function that updates `project_id`, `section_id` and `parent_id` of the whole subtree in one transaction, checks depth and cycles, and renumbers old and new siblings
- [x] 4.4 Add the done cascade (down on done, up on open) in one transaction, returning every changed todo, with versions and `completed_at`
- [x] 4.5 Add `PATCH` with version check (`version_conflict`), delete of the subtree, and the project's todos query with `done=open|all`
- [x] 4.6 Store tests for every scenario of the `todos` spec, plus an invariant check (subtasks share project and section, no open subtask under a done todo) after each kind of move and cascade

## 5. HTTP API

- [x] 5.1 Add the handlers for `/api/todo-projects`, `/api/todo-projects/{id}/prefs`, `/api/todo-projects/{id}/todos`, `/api/todo-sections` and `/api/todos` with the error codes of the specs
- [x] 5.2 Handler tests with `httptest` for auth (401), other users' items (404), validation errors and the `PATCH` response with `changed`
- [x] 5.3 Describe all new routes with request and response schemas in `backend/internal/httpapi/openapi/boardly.yaml` (tag "Todos") and run `TestOpenAPIDocumentsMatchRoutes`

## 6. Export and import

- [x] 6.1 Raise the export format version to 5 and export `todoProjects`, `todoSections` and `todos` in `backend/internal/export`
- [x] 6.2 Add the new tables to the export's table coverage test, with `todo_project_prefs` listed as left out
- [x] 6.3 Export tests for the todos scenario and the left-out preferences
- [x] 6.4 Accept version 5 in the import, add the part `todos`, import projects, sections and todos with new IDs and remapped references, clamp depths, drop invalid descriptions and due dates, and count them in the report
- [x] 6.5 Remap project IDs in imported widget configurations through the existing reference mapping (ready for `todo-widget`)
- [x] 6.6 Import tests: tree kept, imported twice, done todo kept, version 4 without todos, part not chosen
- [x] 6.7 Add the "Todos" checkbox to the Boardly format of the import form, reload todo projects after an import, and update its tests

## 7. Frontend: page and side panel

- [x] 7.1 Load the `frontend-design` skill and settle the layout of the page, side panel, rows and dialog
- [x] 7.2 Add API client functions and types for projects, sections, todos and preferences in `frontend/src/features/todos/api.ts` (next to the other features' clients; `lib/api.ts` holds only the generic `api` function)
- [x] 7.3 Add the routes `todos.tsx`, `todos.index.tsx` and `todos.$projectId.tsx` with sign-in redirect, empty states, not-found and document titles
- [x] 7.4 Build the project side panel: tree, counts, colours, collapse state, menu (rename, colour, add subproject, delete with counts), drag and drop with keyboard and blocked drops, and the mobile drawer
- [x] 7.5 Add "Todos" to the user menu after "Notes" and update the app shell tests

## 8. Frontend: list view

- [x] 8.1 Build the list view: groups by section, section headings and menus, "Add section", "Show completed" switch saving the preference, collapse state of todos
- [x] 8.2 Build the todo row: priority-coloured checkbox, title, due label in the browser's zone (today, tomorrow, yesterday, weekday, date, time, overdue in red, tooltip for other zones), description icon and subtask count
- [x] 8.3 Implement completing on the page: optimistic update with the server's `changed` todos, 2 second fade when completed todos are hidden, "Undo" message, error and `version_conflict` handling
- [x] 8.4 Build quick add (title, due, priority, Enter keeps the form open) and "Add subtask"
- [x] 8.5 Implement drag and drop with `@dnd-kit/core` draggables and droppables, like the favourites tree: reorder, move between sections, depth by sideways offset, blocked drops, keyboard (Space, arrows, Escape), Tab and Shift+Tab, and "Move to project…"

## 9. Frontend: todo dialog

- [x] 9.1 Build the todo dialog with `?todo=<id>` in the URL, parent link, title, project and section picker, due date and priority pickers, subtasks list, delete with confirmation
- [x] 9.2 Make the note content editor configurable (nodes, toolbar actions, Markdown shortcuts) and use the reduced set for the description, with the placeholder "Description"
- [x] 9.3 Autosave title and description 1 second after the last change and on close, with `version_conflict` handling

## 10. Translations and tests

- [x] 10.1 Add every new string in en and de under `todos.*`, plus the import form and user menu strings
- [x] 10.2 Vitest tests for the side panel, list view (grouping, show completed, completing with undo), quick add, keyboard nesting, due labels and the dialog's URL handling
- [x] 10.3 Run the backend checks and tests (`cd backend && go vet ./... && test -z "$(gofmt -l .)" && go test ./...`)
- [x] 10.4 Run the frontend checks and tests (`cd frontend && pnpm check && pnpm exec tsc --noEmit && pnpm test`)

## 11. Documentation

- [x] 11.1 Add a "Todos" section to `README.md` (projects, sections, subtasks, due dates, priorities) and mention todos in the feature list
