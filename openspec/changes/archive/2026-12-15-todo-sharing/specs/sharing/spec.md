## ADDED Requirements

### Requirement: Project shares
The owner of a todo project SHALL be able to share it with a group they belong to, and with a person who accepted an invitation (see the `invitations` capability), at the level `read` or `edit`. A project has at most one share per user and one per group. A share belongs to the project's owner, and only the owner can see, change the level of or remove the project's shares. Deleting the project, the user or the group removes the share. What a share gives access to is described in the `todo-project-sharing` capability.

#### Scenario: Share through an accepted invitation
- **WHEN** Bob accepts Ann's invitation to the project "Home"
- **THEN** Bob can open `/todos/<id of Home>`

#### Scenario: Project deleted
- **WHEN** Ann shared "Home" with Bob and deletes "Home"
- **THEN** the share no longer exists and "Home" is no longer on Bob's "Shared with me" page or `/todos`

#### Scenario: Project moved by its owner
- **WHEN** Ann moves the shared "Home" below another of her projects
- **THEN** the share stays and Bob still has access to "Home"

### Requirement: Project shares API
The API SHALL provide, for signed-in users only and for projects they own:
- `GET /api/shares/project/{id}`: responds as `GET /api/shares/dashboard/{id}` does.
- `POST /api/shares/project/{id}`: share with a group, from `groupId` and `level`. Responds 201 with the share.
- `PATCH /api/shares/project/{id}/{shareId}`: change a share's level, from `level`. Responds 200 with the share.
- `DELETE /api/shares/project/{id}/{shareId}`: remove a share. Responds 204.

The errors are those of the dashboard shares API. The ID of a project the user doesn't own responds 404 with `not_found`, also when the project is shared with the user.

#### Scenario: Share a project with a group
- **WHEN** Ann, a member of "Family", sends `POST /api/shares/project/{id}` for "Home" with its `groupId` and the level `edit`
- **THEN** the server responds 201 with the level `edit`, and the list of the project's shares contains "Family"

#### Scenario: Editor can't manage the project's shares
- **WHEN** Ann shared "Home" with Bob at the level `edit` and Bob requests `GET /api/shares/project/{id}` for it
- **THEN** the server responds 404 with `not_found`

### Requirement: Shared projects on the Shared with me page
The "Shared with me" page SHALL also list the todo projects shared with the user, directly or through a group, in a section "Projects" / "Projekte" after the notes. Each project is listed once, with a dot in its colour and its title linking to `/todos/<id>`, the owner's name, or their slug when they have no name, and "Can edit" / "Kann bearbeiten" when the user's effective level on it is `edit`. A project below another project that is also shared with the user is listed only when the user's level on it is higher than on the project above it. The list is sorted by title, ignoring case, then by owner slug.

`GET /api/shared-with-me` SHALL also respond with `projects`, each with `id`, `title`, `color`, `ownerSlug`, `ownerName` and `level`.

#### Scenario: Shared project listed
- **WHEN** Ann shared "Home" with a group Bob belongs to, at the level `read`
- **THEN** Bob's page lists "Home" with Ann's name under "Projects", linking to `/todos/<id of Home>`

#### Scenario: Nested share with the same level
- **WHEN** Ann shared "Home" and "Home/Garden" with Bob, both at the level `read`
- **THEN** Bob's page lists only "Home"

### Requirement: Projects of accounts scheduled for deletion
While the owner's account is scheduled for deletion, their todo projects SHALL NOT be accessible through shares, and they SHALL NOT appear on the "Shared with me" page or `/todos` of others. When the deletion is cancelled, the shares work again.

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann shared "Home" with Bob and Ann's account is scheduled for deletion
- **THEN** Bob's "Shared with me" page and side panel don't list "Home", and its todos respond 404 for him
