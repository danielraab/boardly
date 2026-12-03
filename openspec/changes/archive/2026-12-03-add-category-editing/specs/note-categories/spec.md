# Spec Delta

## MODIFIED Requirements

### Requirement: Categories API
The server SHALL offer these endpoints to the signed-in owner, and to people a category is shared with as far as their level allows (see the `category-sharing` capability), and respond 401 without a session:
- `GET /api/note-categories` lists all of the user's categories with `id`, `title`, `icon`, `color` and `parentId`.
- `POST /api/note-categories` creates a category and responds 201 with it. With a `parentId` of someone else's category, the category is created as that category's owner's.
- `PATCH /api/note-categories/{id}` changes the given fields and responds 200 with the category.
- `DELETE /api/note-categories/{id}` deletes the category and responds 204.

Icons and colours follow the same rules as for notes. A category of another user that the user may not change, or one that doesn't exist, gets 404 `not_found`. An invalid title, icon or colour gets 400 `invalid_category`. A parent that isn't one of the user's categories or one they may use as the `category-sharing` capability describes, or that is the category itself or one of its subcategories, gets 400 `invalid_parent`.

#### Scenario: Move into own subcategory
- **WHEN** Ann sets the parent of "Home" to its subcategory "Garden"
- **THEN** the server responds 400 with `invalid_parent`, and nothing changes

#### Scenario: Move to the top level
- **WHEN** Ann sets the parent of "Garden" to `null`
- **THEN** "Garden" becomes a top-level category

#### Scenario: Subcategory in a shared category
- **WHEN** Ann shared "Errands" with Bob at the level `edit`, and Bob sends `POST /api/note-categories` with the title "Hardware store" and the `parentId` of "Errands"
- **THEN** the server responds 201 with the category, `owner` Ann and Bob's `level` `edit`

### Requirement: Delete categories
Deleting a category SHALL move every note in it and its direct subcategories to its parent category, or make the notes uncategorized and the subcategories top-level when it has none, without changing those notes' time of last change or version. Notes in the subcategories keep their category. Every active app token whose root category is the deleted category SHALL be revoked; tokens rooted at its subcategories keep working. The shares of the deleted category and its open invitations SHALL end with it; shares of its subcategories stay, and people who had access only through the deleted category lose access to the subcategories and their notes. The web app SHALL ask for confirmation and, when the category has notes or subcategories, say how many notes move to the parent category, naming it, or become uncategorized when it has none, and that the subcategories move up. When active app tokens use the category as their root category, the confirmation SHALL also say how many connected apps use it and that they will be revoked. When the category has shares or open invitations, the confirmation SHALL also say that sharing it ends. Revoked tokens stay in the user's token list, and their root category is shown as "Deleted category" / "Gelöschte Kategorie".

#### Scenario: Delete a top-level category with notes
- **WHEN** Ann deletes "Work", which has 3 notes and no parent, and confirms
- **THEN** the 3 notes have no category, and their order on `/notes` is unchanged

#### Scenario: Delete a subcategory with notes
- **WHEN** Ann deletes "Home/Garden", which has 2 notes, and confirms
- **THEN** the 2 notes are in "Home", and the confirmation had said that 2 notes move to "Home"

#### Scenario: Delete a category with subcategories
- **WHEN** Ann deletes "Home", whose subcategory "Garden" has 2 notes
- **THEN** "Garden" becomes a top-level category and keeps its 2 notes

#### Scenario: Delete revokes tokens
- **WHEN** Ann deletes "Inbox", which is the root category of her active Karakeep token "Phone", and confirms
- **THEN** "Phone" is revoked, requests with it are rejected, and the "Connected apps" tab lists it with the root category "Deleted category"

#### Scenario: Warning about connected apps
- **WHEN** Ann starts deleting "Inbox", which is the root category of 2 active tokens and 1 revoked token
- **THEN** the confirmation says that 2 connected apps use this category and will be revoked

#### Scenario: Subcategory root keeps working
- **WHEN** a token has the root category "Home/Garden" and Ann deletes "Home"
- **THEN** the token stays active, and "Garden" is now a top-level category

#### Scenario: Delete a shared category
- **WHEN** Ann deletes "Errands", which she shared with Bob, and confirms
- **THEN** the share no longer exists, its notes move to its parent or become Ann's uncategorized notes, and Bob no longer has access to them through "Errands"

#### Scenario: Warning about sharing
- **WHEN** Ann starts deleting "Errands", which is shared with "Family"
- **THEN** the confirmation says that sharing "Errands" ends

### Requirement: Manage categories
Each of the user's own categories in the side panel SHALL have a menu with "Edit" / "Bearbeiten", "New subcategory" / "Neue Unterkategorie" and "Delete" / "Löschen". "New category", "New subcategory" and "Edit" SHALL open a dialog with the title, the icon (the icon chooser with "Own image" and "Symbol"), the colour and the parent category ("None" / "Keine" or a category; for "Edit" without the category itself and its subcategories). "New subcategory" preselects the category as parent. The dialog can't be confirmed without a title. Shared categories have a menu only when the user has the level `edit` on them: "New subcategory" on every such category, and "Edit" and "Delete" when they also have the level `edit` on its parent. For them, the dialog offers only "Symbol" in the icon chooser, and as parents only the categories they may move it to, without "None". A delete answered with `category_in_use` shows that the category is shared on its own or used by a connected app of its owner, and can't be deleted.

#### Scenario: Rename
- **WHEN** Ann chooses "Edit" on "Work", changes the title to "Job" and confirms
- **THEN** the side panel and every badge of its notes show "Job"

#### Scenario: Move
- **WHEN** Ann edits "Garden" and chooses the parent "Projects"
- **THEN** "Garden" is shown below "Projects" with its notes

#### Scenario: Parent choices
- **WHEN** Ann edits "Home", whose subcategory is "Garden"
- **THEN** the parent choices contain neither "Home" nor "Garden"

#### Scenario: Menu of a shared category
- **WHEN** Bob has the level `edit` on Ann's "Errands" and opens the menu of "Errands" and of "Errands/Pharmacy"
- **THEN** "Errands" offers "New subcategory", and "Pharmacy" offers "Edit", "New subcategory" and "Delete"

#### Scenario: Dialog for a shared category
- **WHEN** Bob edits "Errands/Pharmacy"
- **THEN** the parent choices are "Errands" and its other subcategories he has the level `edit` on, without "None", and the icon chooser offers only "Symbol"

### Requirement: Share a category
The menu of each of the user's own categories in the side panel SHALL offer "Share" / "Teilen" after "New subcategory". It opens the share dialog for the category, as for a folder, titled with the category's title, explaining that sharing a category includes its subcategories and notes. The user's categories that have a share SHALL show a share icon in the tree. Shared categories of others have no "Share" action.

#### Scenario: Share from the side panel
- **WHEN** Ann chooses "Share" on "Errands", chooses "Can edit" and invites `bob@example.org`
- **THEN** the dialog lists `bob@example.org` as "Invited" with the level `edit`, and has no "Public" switch

#### Scenario: Shared icon
- **WHEN** Ann shared "Errands" with "Family"
- **THEN** "Errands" shows a share icon in her side panel
