# note-categories Specification

## Purpose
Lets a user group notes into nested categories of their own, unrelated to favourites folders: the category entity and API, the side panel on `/notes` for filtering and managing them, and the category badge on notes.
## Requirements
### Requirement: Category entity
A note category SHALL belong to one user and have a title (1 to 200 characters after trimming, required), an optional icon and an optional colour with the same choices as for notes, and an optional parent category of the same user. Categories can be nested to any depth. Categories SHALL be kept when no note uses them. Sibling categories are ordered by title, case-insensitively in the viewer's language. Titles need not be unique.

#### Scenario: Nested category
- **WHEN** Ann creates the category "Home" and then "Garden" with the parent "Home"
- **THEN** "Garden" is shown below "Home"

#### Scenario: Empty title
- **WHEN** a category is saved with the title "   "
- **THEN** the server responds 400 with `invalid_category`

#### Scenario: Unused category stays
- **WHEN** Ann moves the only note of "Work" to another category
- **THEN** "Work" still exists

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

### Requirement: Category side panel
`/notes` SHALL show a side panel with "All notes" / "Alle Notizen", "Uncategorized" / "Ohne Kategorie", the user's categories as a tree with their icon, title and number of notes, "Archived" / "Archiviert" with an archive icon and its number of notes below the tree, and a "New category" / "Neue Kategorie" button. When notes are shared with the user, the panel SHALL also show, between the tree and "Archived", the root entry "Shared with me" / "Mit mir geteilt" with a share icon, and below it one entry per owner with the owner's name, or their slug when they have no name, sorted by that name, ignoring case. These entries can't be managed, and the root entry can be collapsed and expanded. Categories with subcategories can be collapsed and expanded. Choosing an entry SHALL show only its notes in the grid: "All notes" every own and shared note that isn't archived, "Uncategorized" the own notes without a category that aren't archived, a category the own notes in it and in all its subcategories at every depth that aren't archived, "Shared with me" every shared note that isn't archived, an owner's entry the notes of that owner shared with the user that aren't archived, and "Archived" every archived own and shared note; for shared notes, archived means archived for the user. Each entry's number of notes counts the same notes. The choice SHALL be part of the address (`/notes?category=<id>`, `/notes?category=none`, `/notes?category=archived`, `/notes?category=shared`, `/notes?category=shared&owner=<owner slug>`), and "All notes" is the default. An owner who shares no note with the user in the address shows the notes of "Shared with me". At phone width the side panel SHALL be a drawer that opens from a button next to the heading and closes after a choice.

#### Scenario: Filter by a parent category
- **WHEN** "Home" has 1 note and its subcategory "Garden" has 2, and Ann chooses "Home"
- **THEN** the grid shows all 3 notes, and "Home" shows the count 3

#### Scenario: Uncategorized
- **WHEN** Ann chooses "Uncategorized"
- **THEN** the grid shows only notes without a category, and the address is `/notes?category=none`

#### Scenario: Unknown category in the address
- **WHEN** Ann opens `/notes?category=doesnotexist`
- **THEN** the page shows all notes and "All notes" is chosen

#### Scenario: Drawer on a phone
- **WHEN** Ann opens `/notes` 375 px wide, opens the drawer and chooses "Work"
- **THEN** the drawer closes and the grid shows the notes of "Work"

#### Scenario: Archived notes not counted
- **WHEN** "Home" has 3 notes and one of them is archived
- **THEN** "Home" shows the count 2, and "Archived" shows the count 1

#### Scenario: Choose the archive
- **WHEN** Ann chooses "Archived" while archived notes are in "Home" and uncategorized
- **THEN** the grid shows both archived notes, and the address is `/notes?category=archived`

#### Scenario: Shared with me
- **WHEN** Ann shared "Groceries" and Carl shared "Trip" with Bob, and Bob chooses "Shared with me"
- **THEN** the grid shows "Groceries" and "Trip", the panel shows the entries "Ann" and "Carl" below "Shared with me", and the address is `/notes?category=shared`

#### Scenario: One owner
- **WHEN** Bob chooses "Ann" below "Shared with me"
- **THEN** the grid shows only "Groceries", and the address is `/notes?category=shared&owner=ann`

#### Scenario: Nothing shared
- **WHEN** no note is shared with Ann
- **THEN** her side panel has no "Shared with me" entry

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

### Requirement: Category badge
A note with a category SHALL show a badge with the category's icon, if any, and its title, with the category's colour as background, or `surface` with a `line` border when it has none. Its tooltip SHALL be the category's path, e.g. "Home › Garden". For a note shared with the user in a category they have no access to, the badge SHALL show only the category's title, with `surface` and a `line` border, its tooltip is the title, and it can't be activated. For a note in a category shared with the user, the badge shows the category as for own notes, with the path from the topmost category shared with them as tooltip; activating it opens a picker only when they may move the note (see the `category-sharing` capability), with the categories they may move it to and without "No category". A shared note without a category shows no badge and no "Add category" button. For the user's own notes, in the editor and on the card, activating the badge SHALL open a picker with "No category" / "Keine Kategorie" and the user's categories as a tree; choosing one SHALL change the note's category right away. In the editor, a note without a category SHALL show an "Add category" / "Kategorie hinzufügen" button in the badge's place that opens the same picker. Activating the badge on a card SHALL NOT open the note.

#### Scenario: Badge path
- **WHEN** a note is in "Garden" below "Home"
- **THEN** its badge shows "Garden" with the tooltip "Home › Garden"

#### Scenario: Change from the card
- **WHEN** Ann activates the badge "Work" on a card and chooses "Home"
- **THEN** the card shows the badge "Home", and the note stays closed

#### Scenario: Remove the category
- **WHEN** Ann activates the badge in the editor and chooses "No category"
- **THEN** the badge is replaced by "Add category"

#### Scenario: Badge of a shared note
- **WHEN** "Groceries" is in Ann's "Errands" below "Home", and Bob looks at it
- **THEN** its badge shows "Errands" without an icon or colour, with the tooltip "Errands", and activating it does nothing

#### Scenario: Badge in a shared category
- **WHEN** Bob has the level `edit` on Ann's "Errands" and activates the badge "Errands" of "Groceries"
- **THEN** the picker offers "Errands" and its subcategories, and no "No category"

### Requirement: Shared categories in the API
`GET /api/note-categories?include=shared` SHALL also list the categories shared with the user, directly, through a group or through a category above them (see the `category-sharing` capability), with `id`, `title`, `icon`, `color`, `parentId`, `owner` (`id`, `slug`, `name`) and `level` (`read` or `edit`, the user's level on it). A shared category whose parent isn't shared with the user has `parentId` `null`. Every category of the user carries `owner` and `level` `owner` too, and `shared`, which is `true` when it has at least one share. Without `include=shared` the list is unchanged. `PATCH` and `DELETE /api/note-categories/{id}` for a category of someone else respond 404 `not_found`, whatever the level.

#### Scenario: Shared categories on request
- **WHEN** Ann shared "Errands", below her "Home", with Bob, and Bob sends `GET /api/note-categories?include=shared`
- **THEN** the list contains "Errands" with `parentId` `null`, `owner` Ann and Bob's `level`, and not "Home"

#### Scenario: Own shared category
- **WHEN** Ann shared "Errands" and requests her categories
- **THEN** "Errands" has `shared` `true`

### Requirement: Share a category
The menu of each of the user's own categories in the side panel SHALL offer "Share" / "Teilen" after "New subcategory". It opens the share dialog for the category, as for a folder, titled with the category's title, explaining that sharing a category includes its subcategories and notes. The user's categories that have a share SHALL show a share icon in the tree. Shared categories of others have no "Share" action.

#### Scenario: Share from the side panel
- **WHEN** Ann chooses "Share" on "Errands", chooses "Can edit" and invites `bob@example.org`
- **THEN** the dialog lists `bob@example.org` as "Invited" with the level `edit`, and has no "Public" switch

#### Scenario: Shared icon
- **WHEN** Ann shared "Errands" with "Family"
- **THEN** "Errands" shows a share icon in her side panel
