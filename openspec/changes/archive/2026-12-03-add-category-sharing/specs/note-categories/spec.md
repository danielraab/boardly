# Spec Delta

## ADDED Requirements

### Requirement: Shared categories in the API
`GET /api/note-categories?include=shared` SHALL also list the categories shared with the user, directly, through a group or through a category above them (see the `category-sharing` capability), with `id`, `title`, `icon`, `color`, `parentId`, `owner` (`id`, `slug`, `name`) and `level` (`read` or `edit`, the user's level on it). A shared category whose parent isn't shared with the user has `parentId` `null`. Every category of the user carries `owner` and `level` `owner` too, and `shared`, which is `true` when it has at least one share. Without `include=shared` the list is unchanged. `PATCH` and `DELETE /api/note-categories/{id}` for a category of someone else respond 404 `not_found`, whatever the level.

#### Scenario: Shared categories on request
- **WHEN** Ann shared "Errands", below her "Home", with Bob, and Bob sends `GET /api/note-categories?include=shared`
- **THEN** the list contains "Errands" with `parentId` `null`, `owner` Ann and Bob's `level`, and not "Home"

#### Scenario: Own shared category
- **WHEN** Ann shared "Errands" and requests her categories
- **THEN** "Errands" has `shared` `true`

### Requirement: Share a category
The menu of each of the user's own categories in the side panel SHALL offer "Share" / "Teilen" after "New subcategory". It opens the share dialog for the category, as for a folder, titled with the category's title, explaining that sharing a category includes its subcategories and notes. The user's categories that have a share SHALL show a share icon in the tree. Shared categories of others have no menu.

#### Scenario: Share from the side panel
- **WHEN** Ann chooses "Share" on "Errands", chooses "Can edit" and invites `bob@example.org`
- **THEN** the dialog lists `bob@example.org` as "Invited" with the level `edit`, and has no "Public" switch

#### Scenario: Shared icon
- **WHEN** Ann shared "Errands" with "Family"
- **THEN** "Errands" shows a share icon in her side panel

## MODIFIED Requirements

### Requirement: Delete categories
Deleting a category SHALL make every note in it uncategorized, without changing those notes' time of last change, and SHALL move its direct subcategories to its parent, or to the top level when it has none. Notes in the subcategories keep their category. Every active app token whose root category is the deleted category SHALL be revoked; tokens rooted at its subcategories keep working. The shares of the deleted category and its open invitations SHALL end with it; shares of its subcategories stay, and people who had access only through the deleted category lose access to the subcategories and their notes. The web app SHALL ask for confirmation and, when the category has notes or subcategories, say how many notes become uncategorized and that the subcategories move up. When active app tokens use the category as their root category, the confirmation SHALL also say how many connected apps use it and that they will be revoked. When the category has shares or open invitations, the confirmation SHALL also say that sharing it ends. Revoked tokens stay in the user's token list, and their root category is shown as "Deleted category" / "Gelöschte Kategorie".

#### Scenario: Delete a category with notes
- **WHEN** Ann deletes "Work", which has 3 notes, and confirms
- **THEN** the 3 notes have no category, and their order on `/notes` is unchanged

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
- **THEN** the share no longer exists, its notes are Ann's uncategorized notes, and Bob no longer has access to them

#### Scenario: Warning about sharing
- **WHEN** Ann starts deleting "Errands", which is shared with "Family"
- **THEN** the confirmation says that sharing "Errands" ends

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
