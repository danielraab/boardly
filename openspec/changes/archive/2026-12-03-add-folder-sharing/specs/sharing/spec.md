# Spec Delta

## ADDED Requirements

### Requirement: Folder shares
The owner of a folder in their favourites SHALL be able to share it with a group they belong to, and with a person who accepted an invitation (see the `invitations` capability), at the level `read` or `edit`. A folder has at most one share per user and one per group. A share belongs to the folder's owner, and only the owner can see, change the level of or remove the folder's shares. Deleting the folder, the user or the group removes the share. What a share gives access to is described in the `folder-sharing` capability.

#### Scenario: Share through an accepted invitation
- **WHEN** Bob accepts Ann's invitation to the folder "Recipes"
- **THEN** Bob can open the shared view of "Recipes"

#### Scenario: Folder deleted
- **WHEN** Ann shared "Recipes" with Bob and deletes "Recipes"
- **THEN** the share no longer exists and "Recipes" is no longer on Bob's "Shared with me" page

#### Scenario: Folder moved by its owner
- **WHEN** Ann moves the shared "Recipes" into another of her folders
- **THEN** the share stays and Bob still has access to "Recipes"

### Requirement: Folder shares API
The API SHALL provide, for signed-in users only and for folders of their own favourites:
- `GET /api/shares/folder/{id}`: responds as `GET /api/shares/dashboard/{id}` does.
- `POST /api/shares/folder/{id}`: share with a group, from `groupId` and `level`. Responds 201 with the share.
- `PATCH /api/shares/folder/{id}/{shareId}`: change a share's level, from `level`. Responds 200 with the share.
- `DELETE /api/shares/folder/{id}/{shareId}`: remove a share. Responds 204.

The errors are those of the dashboard shares API. In addition, the root folder of a tree responds 400 with `cannot_share_root`, and the ID of a link, or of a folder the user doesn't own, responds 404 with `not_found`, also when the folder is shared with the user.

#### Scenario: Share a folder with a group
- **WHEN** Ann, a member of "Family", sends `POST /api/shares/folder/{id}` for "Recipes" with its `groupId` and the level `edit`
- **THEN** the server responds 201 with the level `edit`, and the list of the folder's shares contains "Family"

#### Scenario: Editor can't manage the folder's shares
- **WHEN** Ann shared "Recipes" with Bob at the level `edit` and Bob requests `GET /api/shares/folder/{id}` for it
- **THEN** the server responds 404 with `not_found`

#### Scenario: Link
- **WHEN** Ann sends `POST /api/shares/folder/{id}` with the ID of a link
- **THEN** the server responds 404 with `not_found`

### Requirement: Folder share dialog
On the favourites page, each folder of the user's own tree except the root SHALL have a "Share" / "Teilen" action, which opens the share dialog for the folder, as for a dashboard but without the "Public" switch. The dialog explains that sharing a folder includes everything in it. Folders that are shared show a share icon in the tree. The action isn't offered in a shared folder view.

#### Scenario: Share a folder
- **WHEN** Ann chooses "Share" on "Recipes", chooses "Can edit" and invites `bob@example.org`
- **THEN** the dialog lists `bob@example.org` as "Invited" with the level `edit`, and has no "Public" switch

#### Scenario: Shared icon
- **WHEN** Ann shared "Recipes" with "Family"
- **THEN** "Recipes" shows a share icon in her tree

#### Scenario: Root folder
- **WHEN** Ann looks at the actions of the root folder
- **THEN** there is no "Share" action

### Requirement: Shared folders on the Shared with me page
The "Shared with me" page SHALL also list the folders shared with the user, directly or through a group, in a section "Folders" / "Ordner" below the dashboards. Each folder is listed once, with its name linking to `/favourites?shared=<id>`, the owner's name, or their slug when they have no name, and "Can edit" / "Kann bearbeiten" when the user's effective level on it is `edit`. A folder inside another folder that is also shared with the user is listed only when the user's level on it is higher than on the folder above it. The list is sorted by name, ignoring case, then by owner slug. The page shows its empty state only when it has no invitations, dashboards or folders.

`GET /api/shared-with-me` SHALL also respond with `folders`, each with `id`, `name`, `ownerSlug`, `ownerName` and `level`.

#### Scenario: Shared folder listed
- **WHEN** Ann shared "Recipes" with a group Bob belongs to, at the level `read`
- **THEN** Bob's page lists "Recipes" with Ann's name under "Folders", linking to its shared view

#### Scenario: Nested share with the same level
- **WHEN** Ann shared "Recipes" and "Recipes/Italian" with Bob, both at the level `read`
- **THEN** Bob's page lists only "Recipes"

#### Scenario: Nested share with a higher level
- **WHEN** Ann shared "Recipes" with Bob at the level `read` and "Recipes/Italian" at the level `edit`
- **THEN** Bob's page lists "Recipes" and "Italian" with "Can edit"

### Requirement: Folders of accounts scheduled for deletion
While the owner's account is scheduled for deletion, their folders SHALL NOT be accessible through shares, and they SHALL NOT appear on the "Shared with me" page of others. When the deletion is cancelled, the shares work again.

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann shared "Recipes" with Bob and Ann's account is scheduled for deletion
- **THEN** Bob's "Shared with me" page doesn't list "Recipes", and its shared view says the folder isn't available

#### Scenario: Deletion cancelled
- **WHEN** Ann cancels the scheduled deletion
- **THEN** Bob can open the shared view of "Recipes" again
