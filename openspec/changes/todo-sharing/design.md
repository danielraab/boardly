## Context

Sharing exists for dashboards, favourite folders, notes and note categories (`backend/internal/shares`, one `shares` table and one `invitations` table with a nullable column per resource kind). Category sharing is the closest model: a tree, inherited levels, owner-only changes to the shared root, items created by others belonging to the owner, and `created_by` on notes. Todo projects are trees too, so this change follows category sharing almost rule for rule.

## Goals / Non-Goals

**Goals:**
- Project sharing with the same semantics and UI as category sharing.
- One access function in the todos store that every todo, section and project query and the later widget and CalDAV code go through.

**Non-Goals:**
- Sharing a single todo, assignees, per-user done state, comments and activity logs.
- Live updates while two people look at the same project (the page reloads after its own changes, and `version_conflict` catches the rest).

## Decisions

### Storage: rebuild `shares` and `invitations`

Both tables have a CHECK constraint that exactly one resource column is set. SQLite can't change a CHECK constraint, so the migration rebuilds both tables: create a new table with `todo_project_id TEXT REFERENCES todo_projects (id) ON DELETE CASCADE` and the extended CHECK, copy the rows, drop the old table, rename, and recreate every index, including the new partial unique indexes per project and user, project and group, and project and email. The migration runs with foreign keys off, as earlier rebuilds did, and checks `PRAGMA foreign_key_check` afterwards.

`todos.created_by TEXT REFERENCES users (id) ON DELETE SET NULL` is filled with the project owner for existing rows.

### Access resolution

```
 level(user, project) = owner                       if project.user_id = user
                      = max(share levels on project and all its ancestors,
                            direct or via the user's groups)   otherwise
                      = none                        if no share, or owner scheduled for deletion
```

This is one recursive CTE over `todo_projects` joined with `shares`, as categories do. Todos and sections take the level of their project. The store's read functions take a viewer and return `not_found` for `none`. The write functions check the required level, and for structural changes (renaming, moving or deleting a subproject) the level on the parent, exactly as for categories:

| Action | Needs |
|---|---|
| see project, sections, todos | `read` on the project |
| add, change, complete, delete todos; add, rename, reorder, delete sections | `edit` on the project |
| move a todo | `edit` on source and target project, same owner |
| add a subproject | `edit` on the parent project; it belongs to the owner |
| rename, recolour, move, delete a project | owner, or `edit` on its parent project |
| share, invite | owner |

A project that has, or has a subproject with, shares or open invitations of its own can't be deleted by an editor (`409 project_in_use`), so a share that someone else made doesn't disappear without the owner noticing. The owner can delete it.

### What recipients see

The topmost project shared with a user has `parentId` `null` for them, so ancestors are never revealed. The projects list with `include=shared` returns the user's own projects followed by the shared trees, each with `owner`, `level` and `shared`. The side panel groups shared trees under the owner's name, as `/notes` does for categories.

Preferences (`todo_project_prefs`) are already keyed by user, so recipients get their own "Show completed" and view without any change.

### Read-only rendering

With `read`, the list and the board render the same rows and cards. Checkboxes are shown but disabled, with a tooltip "You can only view this project" / "Du kannst dieses Projekt nur ansehen". There are no drag handles, "Add" actions or section and project menus, and the todo dialog's fields are read-only. This is one `canEdit` flag passed down from the project's `level`.

### Created by

Every todo created through the API records the signed-in user. Todos created by the owner leave `createdBy` out of the response, as for notes. The dialog shows "Added by <name>" below the title.

## Risks / Trade-offs

- [Rebuilding `shares` and `invitations` is the riskiest kind of SQLite migration] → Copy with explicit column lists, recreate every index, check foreign keys afterwards, and test the migration on a database with shares of every kind.
- [Concurrent edits from several people] → Per-todo versions with `version_conflict` and a reload. No merge in this version.
- [An editor moving a todo between two shared projects of the same owner can move it out of a third person's reach] → Same behaviour as for categories, and accepted there.

## Migration Plan

Run the migration, which needs no backfill beyond `created_by`. To roll back, rebuild the tables without the column, which is only possible after deleting the project shares.

## Open Questions

None.
