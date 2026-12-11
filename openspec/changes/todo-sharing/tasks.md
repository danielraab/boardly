## 1. Database

- [x] 1.1 Add migration `0039_todo_sharing.sql`: rebuild `shares` and `invitations` with `todo_project_id` (`ON DELETE CASCADE`) and the extended CHECK, copy rows with explicit column lists, recreate every index, add partial unique indexes per project and user, group and email, and check foreign keys afterwards
- [x] 1.2 Add `todos.created_by` (`ON DELETE SET NULL`), filled with the project owner for existing todos
- [x] 1.3 Migration test on a database with shares and invitations of every existing kind, checking that they survive unchanged

## 2. Shares and invitations

- [x] 2.1 Add `shares.KindProject` (`project`) with its column, and the routes `/api/shares/project/{id}` (list, create, change, delete) with owner-only checks
- [x] 2.2 Add project invitations (create, delete, preview, list, accept with `projectId`), the email text in en and de, and deletion with the project
- [x] 2.3 Add `projects` to `GET /api/shared-with-me`, with the nested-share rule and sorting
- [x] 2.4 Tests for the scenarios of the `sharing` and `invitations` deltas, including owners scheduled for deletion

## 3. Access in the todos store

- [x] 3.1 Add the level resolution (owner, highest inherited share direct or through groups, none while the owner is scheduled for deletion) as one recursive query
- [x] 3.2 Route every project, section and todo read and write through it, with the rules of "What the read level allows" and "What the edit level allows" (including `project_in_use`, same-owner moves and the parent-level rule for subprojects)
- [x] 3.3 Record `created_by` on create and return `createdBy` for todos created by someone other than the owner
- [x] 3.4 Add `owner`, `level` and `shared` to projects, and `include=shared` with `parentId` `null` for the topmost shared projects
- [x] 3.5 Store and handler tests for every scenario of `todo-project-sharing`

## 4. API docs

- [x] 4.1 Add the project share and invitation routes, and the new fields of projects, todos, invitations and `shared-with-me`, to `backend/internal/httpapi/openapi/boardly.yaml`

## 5. Export and import

- [x] 5.1 Make sure the export contains only the user's own projects and todos and no `createdBy`, with a test for a todo added by someone else
- [x] 5.2 Confirm that the import sets `created_by` to the importing user, and that the table coverage test lists the new columns correctly

## 6. Frontend

- [x] 6.1 Load the `frontend-design` skill for the shared parts of the side panel and the read-only states
- [x] 6.2 Load projects with `include=shared` and show the "Shared with me" part of the side panel grouped by owner, and the share icon on the owner's shared projects
- [x] 6.3 Add "Share project" to the project menus for owners, opening the share dialog without "Public"
- [x] 6.4 Pass `canEdit` from the project's level to the list, the board and the todo dialog: disabled checkboxes with tooltip, no handles, add actions or menus for `read`, and menus limited to what `edit` allows
- [x] 6.5 Show "Shared by <name>" in the project header and "Added by <name>" in the todo dialog
- [x] 6.6 Add the "Projects" section and project invitations to `/shared`, and redirect to `/todos/<projectId>` after accepting
- [x] 6.7 Add every new string in en and de

## 7. Tests and docs

- [x] 7.1 Vitest tests: shared side panel, read-only list and board, owner-only share action, "Added by", `/shared` projects and invitations
- [x] 7.2 Run the backend checks and tests, then the frontend checks and tests
- [x] 7.3 Describe project sharing in `README.md`
