# Spec Delta

## ADDED Requirements

### Requirement: Category shares
The owner of a note category SHALL be able to share it with a group they belong to, and with a person who accepted an invitation (see the `invitations` capability), at the level `read` or `edit`. A category has at most one share per user and one per group. A share belongs to the category's owner, and only the owner can see, change the level of or remove the category's shares. Deleting the category, the user or the group removes the share. What a share gives access to is described in the `category-sharing` capability.

#### Scenario: Share through an accepted invitation
- **WHEN** Bob accepts Ann's invitation to the category "Errands"
- **THEN** Bob can open `/notes?category=<id of Errands>`

#### Scenario: Category deleted
- **WHEN** Ann shared "Errands" with Bob and deletes "Errands"
- **THEN** the share no longer exists and "Errands" is no longer on Bob's "Shared with me" page or `/notes`

#### Scenario: Category moved by its owner
- **WHEN** Ann moves the shared "Errands" below another of her categories
- **THEN** the share stays and Bob still has access to "Errands"

### Requirement: Category shares API
The API SHALL provide, for signed-in users only and for categories they own:
- `GET /api/shares/category/{id}`: responds as `GET /api/shares/dashboard/{id}` does.
- `POST /api/shares/category/{id}`: share with a group, from `groupId` and `level`. Responds 201 with the share.
- `PATCH /api/shares/category/{id}/{shareId}`: change a share's level, from `level`. Responds 200 with the share.
- `DELETE /api/shares/category/{id}/{shareId}`: remove a share. Responds 204.

The errors are those of the dashboard shares API. The ID of a category the user doesn't own responds 404 with `not_found`, also when the category is shared with the user.

#### Scenario: Share a category with a group
- **WHEN** Ann, a member of "Family", sends `POST /api/shares/category/{id}` for "Errands" with its `groupId` and the level `edit`
- **THEN** the server responds 201 with the level `edit`, and the list of the category's shares contains "Family"

#### Scenario: Editor can't manage the category's shares
- **WHEN** Ann shared "Errands" with Bob at the level `edit` and Bob requests `GET /api/shares/category/{id}` for it
- **THEN** the server responds 404 with `not_found`

### Requirement: Shared categories on the Shared with me page
The "Shared with me" page SHALL also list the categories shared with the user, directly or through a group, in a section "Categories" / "Kategorien" between the folders and the notes. Each category is listed once, with its icon and title linking to `/notes?category=<id>`, the owner's name, or their slug when they have no name, and "Can edit" / "Kann bearbeiten" when the user's effective level on it is `edit`. A category below another category that is also shared with the user is listed only when the user's level on it is higher than on the category above it. The list is sorted by title, ignoring case, then by owner slug.

`GET /api/shared-with-me` SHALL also respond with `categories`, each with `id`, `title`, `icon`, `color`, `ownerSlug`, `ownerName` and `level`.

#### Scenario: Shared category listed
- **WHEN** Ann shared "Errands" with a group Bob belongs to, at the level `read`
- **THEN** Bob's page lists "Errands" with Ann's name under "Categories", linking to `/notes?category=<id>`

#### Scenario: Nested share with the same level
- **WHEN** Ann shared "Errands" and "Errands/Pharmacy" with Bob, both at the level `read`
- **THEN** Bob's page lists only "Errands"

#### Scenario: Nested share with a higher level
- **WHEN** Ann shared "Errands" with Bob at the level `read` and "Errands/Pharmacy" at the level `edit`
- **THEN** Bob's page lists "Errands" and "Pharmacy" with "Can edit"

### Requirement: Categories of accounts scheduled for deletion
While the owner's account is scheduled for deletion, their categories SHALL NOT be accessible through shares, and they SHALL NOT appear on the "Shared with me" page or `/notes` of others. When the deletion is cancelled, the shares work again.

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann shared "Errands" with Bob and Ann's account is scheduled for deletion
- **THEN** Bob's "Shared with me" page and side panel don't list "Errands", and its notes aren't on his `/notes`

## MODIFIED Requirements

### Requirement: Shared folders on the Shared with me page
The "Shared with me" page SHALL also list the folders shared with the user, directly or through a group, in a section "Folders" / "Ordner" below the dashboards. Each folder is listed once, with its name linking to `/favourites?shared=<id>`, the owner's name, or their slug when they have no name, and "Can edit" / "Kann bearbeiten" when the user's effective level on it is `edit`. A folder inside another folder that is also shared with the user is listed only when the user's level on it is higher than on the folder above it. The list is sorted by name, ignoring case, then by owner slug. The page shows its empty state only when it has no invitations, dashboards, folders, categories or notes.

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

### Requirement: Shared notes on the Shared with me page
The "Shared with me" page SHALL also list the notes shared with the user, directly or through a group, in a section "Notes" / "Notizen" below the categories. A note in a category shared with the user is listed only when the user's level on the note is higher than on its category. Each note is listed once, with its display title linking to `/notes/<id>`, the owner's name, or their slug when they have no name, and "Can edit" / "Kann bearbeiten" when the user's effective level on it is `edit`. The list is sorted by display title, ignoring case, then by owner slug.

`GET /api/shared-with-me` SHALL also respond with `notes`, each with `id`, `title` (the note's title, or `null` when it has none), `firstLine` (the first line of text of its content, cut to 80 characters, or `null` when it has no text), `ownerSlug`, `ownerName` and `level`. The web app builds the display title from `title` and `firstLine` as the `notes` capability describes.

#### Scenario: Shared note listed
- **WHEN** Ann shared "Groceries" with a group Bob belongs to, at the level `read`
- **THEN** Bob's page lists "Groceries" with Ann's name under "Notes", linking to `/notes/<id>`

#### Scenario: Shared twice
- **WHEN** Ann shared "Groceries" with Bob at the level `read` and with "Family", which Bob belongs to, at the level `edit`
- **THEN** Bob's page lists "Groceries" once, with "Can edit"

#### Scenario: Note in a shared category
- **WHEN** Ann shared "Errands" with Bob at the level `read`, and "Groceries" in it at the level `read` too
- **THEN** Bob's page lists "Errands" under "Categories", and "Groceries" isn't listed under "Notes"
