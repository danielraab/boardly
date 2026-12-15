## Why

Many projects are easier to work on as a board: sections side by side as columns, and todos moved between them by dragging, as in Todoist's board layout. `todo-projects` built sections and the list view; this change adds the board as a second view of the same project.

## What Changes

- A **board view** for every project: one column per section, in section order, plus a "No section" column for todos without a section. Top-level todos are cards, and subtasks are shown as a "done/all" badge on their parent's card, as in Todoist.
- **Drag and drop** of cards within a column and between columns (which moves the todo to that section, with its subtasks), and of whole columns to reorder sections, with keyboard alternatives.
- Adding todos at the end of a column, adding a section as a new column, and renaming and deleting sections from the column header.
- A **view switch** "List / Board" in the project header, saved per user and project as a new preference `view` (default `list`).
- Done todos follow "Show completed" as in the list view.

## Capabilities

### New Capabilities
- `todo-board`: the board view: columns, cards, drag and drop of cards and columns, adding todos and sections on the board, completing on the board, and the view switch.

### Modified Capabilities
- `todo-projects`: the per-user project preferences get `view` (`list` or `board`).

## Impact

- **Backend**: a `view` column in `todo_project_prefs` (migration `0038_todo_board.sql`, default `list`), validation in `PUT /api/todo-projects/{id}/prefs`, and the preferences schema in `backend/internal/httpapi/openapi/boardly.yaml`. No new routes: moving cards and columns uses the existing todo and section `PATCH`.
- **Frontend**: board components (columns, cards, drag and drop with `@dnd-kit` across containers, horizontal scrolling with snapping on phones), the view switch in the project header, and en and de strings.
- **Export and import**: unaffected. The view is a per-user preference, which the export already leaves out, and the board adds no other data.
