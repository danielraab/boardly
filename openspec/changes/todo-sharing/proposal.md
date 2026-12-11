## Why

Todos are often shared work: a household's errands, a club's preparations, a small team's backlog. Boardly already shares dashboards, favourite folders, notes and note categories with people and groups. Todo projects should be shareable the same way in the first version, before the widget and CalDAV build on the access rules.

## What Changes

- The owner of a todo project can share it with people (through invitations) and with groups, at the level `read` or `edit`, with the same dialog, shares API and invitations as for note categories.
- A share covers the project, its subprojects at every depth, their sections and todos, also those added later. Levels are inherited, and the highest one wins, as for categories.
- **read** lets people see the project as a list or a board and open todos, without changing anything. **edit** lets them add, change, complete, move within the owner's shared tree, and delete todos, manage sections, and add and change subprojects below the shared project. Sharing, and renaming, moving or deleting the shared project itself, stay with the owner.
- Todos record who created them. "Added by <name>" is shown for todos created by someone other than the project's owner.
- People see projects shared with them in a "Shared with me" part of the `/todos` side panel, grouped by owner, and on the "Shared with me" page. "Show completed" and the view stay their own preferences.
- The projects API gains `owner`, `level` and `shared`, and the todos API `createdBy`, with `include=shared` on the project list.
- While the owner's account is scheduled for deletion, their projects aren't accessible through shares.

## Capabilities

### New Capabilities
- `todo-project-sharing`: what a project share gives access to, the levels, owner-only features, todos created by others, shared projects in the API and on `/todos`, and the project share dialog.

### Modified Capabilities
- `sharing`: project shares, the project shares API, shared projects on the "Shared with me" page, and projects of accounts scheduled for deletion.
- `invitations`: invitations to todo projects, with their email and page.
- `data-export`: who created a todo is listed as left out of the export.

## Impact

- **Backend**: migration `0039_todo_sharing.sql` that rebuilds `shares` and `invitations` with a `todo_project_id` column (their CHECK constraints list the resource columns) and adds `todos.created_by`; `shares.KindProject` (`project`), access checks in `backend/internal/todos` modelled on the category access code, `include=shared` on the project list, `createdBy` on todos, `/api/shares/project/{id}` routes and project invitations, and `GET /api/shared-with-me` with `projects`.
- **Frontend**: "Share project" in the project menu (owner only), the "Shared with me" part of the side panel, read-only rendering of list and board for `read`, "Added by" in the todo dialog, and the "Projects" section on `/shared`.
- **API docs**: the new share and invitation routes, and the new fields of projects, todos and `shared-with-me`, in `backend/internal/httpapi/openapi/boardly.yaml`.
- **Export and import**: shares and invitations are already left out of the export. Who created a todo is left out too, as for notes, and is added to the "Data left out" list. Todos of someone else's project aren't in the recipient's export. The import is unaffected: imported todos are created by the importing user. No version change.
