## 1. Backend

- [x] 1.1 Add migration `0038_todo_board.sql` with `view TEXT NOT NULL DEFAULT 'list' CHECK (view IN ('list','board'))` on `todo_project_prefs`
- [x] 1.2 Accept `view` and `showCompleted` (each optional, at least one) in `PUT /api/todo-projects/{id}/prefs` and return `view` in `prefs`
- [x] 1.3 Tests for the default, saving one field without touching the other, and `invalid_request`
- [x] 1.4 Update the preferences schema in `backend/internal/httpapi/openapi/boardly.yaml`
- [x] 1.5 Confirm that export and import stay unaffected: preferences are already left out, and the table coverage test needs no change

## 2. Frontend: view switch

- [x] 2.1 Load the `frontend-design` skill and settle the board's columns, cards and drag states in light and dark themes
- [x] 2.2 Add the "List / Board" switch to the project header, save the `view` preference and render the chosen view

## 3. Frontend: board

- [x] 3.1 Build the columns: "No section" (only when needed), one per section, header with count and menu, "Add todo", and the "Add section" column
- [x] 3.2 Build the cards with priority checkbox, title, due label, description icon and the subtask badge counted over all depths
- [x] 3.3 Load the project's todos with `done=all` and filter done cards by "Show completed"
- [x] 3.4 Reuse completing, undo and error handling from the list view for cards
- [x] 3.5 Add horizontal scrolling, and column widths with scroll snapping on phones

## 4. Frontend: drag and drop

- [x] 4.1 Add card drag and drop within and between columns with `@dnd-kit`, `DragOverlay`, edge auto-scroll, and press-and-hold on touch
- [x] 4.2 Work out the target `position` from the full list including hidden done cards, send the todo `PATCH`, reload, and handle failures and `version_conflict`
- [x] 4.3 Add column drag and drop for section columns only, sending the section `PATCH`
- [x] 4.4 Add the keyboard sensor (Space, arrows across columns, Escape) and screen reader announcements in en and de

## 5. Translations, tests and docs

- [x] 5.1 Add every new string in en and de under `todos.board.*`
- [x] 5.2 Vitest tests: view switch saves and restores, column order and the "No section" rule, subtask badge, keyboard move between columns, position with hidden done cards
- [x] 5.3 Run the backend checks and tests, then the frontend checks and tests
- [x] 5.4 Describe the board view in the "Todos" section of `README.md`
