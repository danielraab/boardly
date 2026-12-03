# Spec Delta

## ADDED Requirements

### Requirement: Note shares
The owner of a note SHALL be able to share it with a group they belong to, and with a person who accepted an invitation (see the `invitations` capability), at the level `read` or `edit`. A note has at most one share per user and one per group. A share belongs to the note's owner, and only the owner can see, change the level of or remove the note's shares. Deleting the note, the user or the group removes the share. What a share gives access to is described in the `note-sharing` capability.

#### Scenario: Share through an accepted invitation
- **WHEN** Bob accepts Ann's invitation to the note "Groceries"
- **THEN** Bob can open `/notes/<id of Groceries>`

#### Scenario: Note deleted
- **WHEN** Ann shared "Groceries" with Bob and deletes "Groceries"
- **THEN** the share no longer exists and "Groceries" is no longer on Bob's "Shared with me" page or `/notes`

### Requirement: Note shares API
The API SHALL provide, for signed-in users only and for notes they own:
- `GET /api/shares/note/{id}`: responds as `GET /api/shares/dashboard/{id}` does.
- `POST /api/shares/note/{id}`: share with a group, from `groupId` and `level`. Responds 201 with the share.
- `PATCH /api/shares/note/{id}/{shareId}`: change a share's level, from `level`. Responds 200 with the share.
- `DELETE /api/shares/note/{id}/{shareId}`: remove a share. Responds 204.

The errors are those of the dashboard shares API. The ID of a note the user doesn't own responds 404 with `not_found`, also when the note is shared with the user.

#### Scenario: Share a note with a group
- **WHEN** Ann, a member of "Family", sends `POST /api/shares/note/{id}` for "Groceries" with its `groupId` and the level `edit`
- **THEN** the server responds 201 with the level `edit`, and the list of the note's shares contains "Family"

#### Scenario: Editor can't manage the note's shares
- **WHEN** Ann shared "Groceries" with Bob at the level `edit` and Bob requests `GET /api/shares/note/{id}` for it
- **THEN** the server responds 404 with `not_found`

### Requirement: Note share dialog
The menu of the note editor page SHALL offer "Share note" / "Notiz teilen" after "Archive note" / "Unarchive note" to the note's owner, also for a note that hasn't been shared yet. It opens the share dialog for the note, as for a dashboard but without the "Public" switch, titled with the note's display title. On `/notes/new`, the action is offered only once the note was created. People the note is shared with don't get the action.

#### Scenario: Share a note
- **WHEN** Ann chooses "Share note" on "Groceries", chooses "Can edit" and invites `bob@example.org`
- **THEN** the dialog lists `bob@example.org` as "Invited" with the level `edit`, and has no "Public" switch

#### Scenario: Not for others
- **WHEN** Bob opens the menu of "Groceries", which Ann shared with him
- **THEN** it has no "Share note"

### Requirement: Shared notes on the Shared with me page
The "Shared with me" page SHALL also list the notes shared with the user, directly or through a group, in a section "Notes" / "Notizen" below the folders. Each note is listed once, with its display title linking to `/notes/<id>`, the owner's name, or their slug when they have no name, and "Can edit" / "Kann bearbeiten" when the user's effective level on it is `edit`. The list is sorted by display title, ignoring case, then by owner slug.

`GET /api/shared-with-me` SHALL also respond with `notes`, each with `id`, `title` (the note's title, or `null` when it has none), `firstLine` (the first line of text of its content, cut to 80 characters, or `null` when it has no text), `ownerSlug`, `ownerName` and `level`. The web app builds the display title from `title` and `firstLine` as the `notes` capability describes.

#### Scenario: Shared note listed
- **WHEN** Ann shared "Groceries" with a group Bob belongs to, at the level `read`
- **THEN** Bob's page lists "Groceries" with Ann's name under "Notes", linking to `/notes/<id>`

#### Scenario: Shared twice
- **WHEN** Ann shared "Groceries" with Bob at the level `read` and with "Family", which Bob belongs to, at the level `edit`
- **THEN** Bob's page lists "Groceries" once, with "Can edit"

### Requirement: Notes of accounts scheduled for deletion
While the owner's account is scheduled for deletion, their notes SHALL NOT be accessible through shares, and they SHALL NOT appear on the "Shared with me" page or `/notes` of others. When the deletion is cancelled, the shares work again.

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann shared "Groceries" with Bob and Ann's account is scheduled for deletion
- **THEN** Bob's "Shared with me" page and `/notes` don't list "Groceries", and `/notes/<id>` shows him the not-found page

#### Scenario: Deletion cancelled
- **WHEN** Ann cancels the scheduled deletion
- **THEN** Bob can open "Groceries" again

## MODIFIED Requirements

### Requirement: Shared folders on the Shared with me page
The "Shared with me" page SHALL also list the folders shared with the user, directly or through a group, in a section "Folders" / "Ordner" below the dashboards. Each folder is listed once, with its name linking to `/favourites?shared=<id>`, the owner's name, or their slug when they have no name, and "Can edit" / "Kann bearbeiten" when the user's effective level on it is `edit`. A folder inside another folder that is also shared with the user is listed only when the user's level on it is higher than on the folder above it. The list is sorted by name, ignoring case, then by owner slug. The page shows its empty state only when it has no invitations, dashboards, folders or notes.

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

#### Scenario: Only notes shared
- **WHEN** Bob has no invitations, dashboards or folders shared with him, and Ann shared "Groceries" with him
- **THEN** the page lists "Groceries" and doesn't show its empty state
