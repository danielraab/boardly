## 1. Backend widget kind

- [x] 1.1 Add the `todo_list` kind in `backend/internal/widgets` with `Normalize` (project, includeSubprojects, sort, count 1–100, title, size, showIfPublic) and register it
- [x] 1.2 Add a todos store query for the open todos of a project set the owner can reach (own and shared, subprojects optional), filtered in SQL
- [x] 1.3 Build the trees, sort siblings by `manual`, `due`, `priority` or `created` with the tie-breakers, flatten depth first and cut after `count`
- [x] 1.4 Resolve owner data (`id`, `projectId`, `projectTitle`, `depth`, `title`, `priority`, `due`, `hasDescription`, `version`, `canComplete`) and visitor data (depth, title, priority, due, project title), and leave the widget out for others when the flag is off or the project is gone
- [x] 1.5 Report a missing or inaccessible project to the owner as "project no longer exists"
- [x] 1.6 Tests for every scenario of `todo-widget`, including shared projects at `read` and `edit`, a removed share, and a dashboard editor's widget seen by the dashboard owner

## 2. API docs, export and import

- [x] 2.1 Add the todo list config and data schemas to the layout schemas in `backend/internal/httpapi/openapi/boardly.yaml`
- [x] 2.2 Import test: an export with a todo list widget imported with `parts` `todos,dashboards` refers to the imported project, and with `parts` `dashboards` only keeps the old ID

## 3. Frontend

- [x] 3.1 Load the `frontend-design` skill and settle the rows, indentation, sizes and the done state
- [x] 3.2 Add the "Todos" group with "Todo list" to the widget picker, and update the picker tests
- [x] 3.3 Build the settings dialog with the project tree picker (own projects, and shared projects under their owners), validation and the visitor hint
- [x] 3.4 Build the widget: title, indented rows with priority checkbox, due label, description icon and project title, sizes, empty and deleted states, and row activation
- [x] 3.5 Implement ticking and unticking with local state that keeps rows in place until reload, using the server's `changed` todos, with error and `version_conflict` handling, and disabled checkboxes for `read` and for visitors
- [x] 3.6 Add every new string in en and de

- [x] 3.7 Open a row's todo in the todo dialog on top of the dashboard (`?todo=<id>` in the dashboard's address, back closes it), with the dashboard reloaded on close, instead of going to `/todos`

## 4. Tests and docs

- [x] 4.1 Vitest tests: settings defaults and validation, indentation, ticking keeps rows and can be undone, disabled checkboxes for `read` and visitors, empty and deleted states
- [x] 4.2 Run the backend checks and tests, then the frontend checks and tests
- [x] 4.3 Describe the todo list widget in `README.md`
- [x] 4.4 Vitest tests: opening a todo from the widget shows its dialog on the dashboard, back and closing remove `todo`, and the parameter is ignored for visitors
