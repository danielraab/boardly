# Spec Delta

## ADDED Requirements

### Requirement: Shareable categories
The owner of a note category SHALL be able to share it at the level `read` or `edit` (see "Category shares" in the `sharing` capability). A share covers the category, its subcategories at every depth, and every note in them, also notes and subcategories added later. When the owner moves a note or a subcategory out of the shared category, the share no longer covers it. When the owner moves the shared category itself, the share stays.

#### Scenario: Shared with its notes
- **WHEN** Ann shares "Errands", which holds "Groceries" and the subcategory "Pharmacy" with "Prescriptions", with Bob
- **THEN** Bob has access to "Errands", "Pharmacy", "Groceries" and "Prescriptions"

#### Scenario: Note added later
- **WHEN** Ann shared "Errands" with Bob and creates "Hardware" in "Errands"
- **THEN** Bob has access to "Hardware"

#### Scenario: Note moved out
- **WHEN** Ann moves "Groceries" from the shared "Errands" to her unshared "Home"
- **THEN** Bob no longer has access to "Groceries", unless it is shared with him on its own

### Requirement: Access through categories
A person's level on a category of someone else SHALL be the highest level among the shares that match them, directly or through one of their groups, on that category and on every category above it. Their level on a note SHALL be the highest of the shares of the note itself and their level on the note's category. A category without such a share behaves as if it didn't exist. While the owner is scheduled for deletion, nobody else has access to their categories.

#### Scenario: Inherited level
- **WHEN** Ann shared "Errands" with Bob at the level `read`
- **THEN** Bob has the level `read` on "Pharmacy" below it and on every note in both

#### Scenario: Higher level further down
- **WHEN** Ann shared "Errands" with Bob at the level `read` and "Errands/Pharmacy" at the level `edit`
- **THEN** Bob has the level `edit` on "Pharmacy" and its notes, and `read` on "Errands" and its other notes

#### Scenario: Note share higher than the category's
- **WHEN** Ann shared "Errands" with Bob at the level `read` and its note "Groceries" at the level `edit`
- **THEN** Bob can change the content of "Groceries"

#### Scenario: Category outside the shared category
- **WHEN** Ann shared "Errands" with Bob and Bob requests a note in Ann's "Home"
- **THEN** the server responds 404 with `not_found`

### Requirement: What people see in a shared category
A person with access to a category SHALL see its title, icon and colour, its subcategories with theirs, and every note in it as the `note-sharing` capability describes for shared notes. Categories above the topmost category shared with them SHALL NOT be revealed: for them, such a category has no parent. Its icon is shown when it is a symbol; an image icon of the owner is shown too, because it is part of the shared category. Their pinned and archived flags are their own, as for single shared notes.

#### Scenario: Subcategories with icons
- **WHEN** Ann shared "Errands", whose subcategory "Pharmacy" has a pill symbol and the colour green
- **THEN** Bob sees "Pharmacy" below "Errands" with the pill and green

#### Scenario: Nothing above
- **WHEN** "Errands" is below Ann's "Home" and Ann shared only "Errands" with Bob
- **THEN** Bob sees "Errands" as a top-level shared category and nothing about "Home"

### Requirement: What the read level allows in a category
A person with the level `read` on a category SHALL be able to see it, its subcategories and their notes, open those notes and filter by them on `/notes`. They can't create, change, move or delete notes or categories there; such requests respond as for the level `read` on a single note (see the `note-sharing` capability). Pinning and archiving for themselves works at every level.

#### Scenario: Reader can't add a note
- **WHEN** Bob has the level `read` on "Errands" and sends `POST /api/notes` with the `categoryId` of "Errands"
- **THEN** the server responds 400 with `invalid_note`, and no note is created

### Requirement: What the edit level allows in a category
A person with the level `edit` on a category SHALL be able to do what the level `read` allows and:
- create notes in it and its subcategories; such a note belongs to the category's owner (see "Notes created by others");
- change notes there as the level `edit` on a note allows;
- delete notes there;
- move notes between categories they have the level `edit` on, within the same owner's tree.

Moving a note to "No category", to a category of another owner, to one of their own categories, or to a category where they have only `read` SHALL respond 400 `invalid_note` and change nothing. A note they have the level `edit` on only through a share of the note itself, and not through its category, can't be deleted or moved by them, as before. Creating, renaming, moving and deleting categories, and sharing them, stay with the owner.

#### Scenario: Editor adds a note
- **WHEN** Ann shared "Errands" with Bob at the level `edit` and Bob creates "Hardware" in "Errands"
- **THEN** "Hardware" is in Ann's "Errands", belongs to Ann, and Ann sees it on her `/notes`

#### Scenario: Editor moves a note within the category
- **WHEN** Bob with the level `edit` on "Errands" moves "Groceries" from "Errands" to "Errands/Pharmacy"
- **THEN** "Groceries" is in "Pharmacy", for Ann too

#### Scenario: Editor can't move a note out
- **WHEN** Bob with the level `edit` on "Errands" sends a `PATCH` with `categoryId` `null` for "Groceries"
- **THEN** the server responds 400 with `invalid_note`, and the note is unchanged

#### Scenario: Editor deletes a note
- **WHEN** Bob with the level `edit` on "Errands" deletes "Groceries"
- **THEN** the note no longer exists, for Ann too

#### Scenario: Only a note share
- **WHEN** Ann shared the note "Groceries" with Bob at the level `edit` and not its category, and Bob deletes it
- **THEN** the server responds 404 with `not_found`, and the note still exists

#### Scenario: Editor can't rename the category
- **WHEN** Bob with the level `edit` on "Errands" sends `PATCH /api/note-categories/{id}` for it
- **THEN** the server responds 404 with `not_found`

### Requirement: Notes created by others
Every note SHALL record who created it. Notes that existed before this capability, imported notes and notes created through app tokens are recorded as created by the note's owner. In the API, a note created by someone other than its owner has `createdBy` with that person's `id`, `slug` and `name`; otherwise `createdBy` is left out. When that person's account is deleted, the note stays and `createdBy` is left out. The editor page SHALL show "Added by <name>" / "Hinzugefügt von <name>", with the name, or the slug when there is no name, for such notes, to the owner and to everyone with access. Attachments added while creating such a note belong to the note's owner, as the `note-sharing` capability describes.

#### Scenario: Note added by an editor
- **WHEN** Bob created "Hardware" in Ann's shared "Errands" and Ann opens it
- **THEN** the editor shows "Added by Bob"

#### Scenario: Owner's own note
- **WHEN** Ann created "Groceries" herself
- **THEN** its editor shows no "Added by", and its API response has no `createdBy`

#### Scenario: Editor's account deleted
- **WHEN** Bob created "Hardware" in Ann's "Errands" and Bob's account is deleted
- **THEN** "Hardware" stays in Ann's "Errands" and shows no "Added by"

### Requirement: Shared categories on the notes page
Below each owner's entry under "Shared with me" (see the `note-categories` capability), the side panel SHALL show the categories that owner shares with the user, as trees from the topmost shared categories, with their icons, colours, titles and numbers of notes, sorted as the user's own categories are. They can be collapsed and expanded and have no menu. Choosing one shows the notes in it and its subcategories that aren't archived for the user, with the address `/notes?category=<id>`. The owner's entry keeps showing every note of that owner shared with the user, through categories and on their own. Notes of shared categories have category badges with icon, colour and the path from the topmost shared category; for someone with `edit` on the category, activating the badge opens a picker with the categories they may move the note to, without "No category". With `edit` on the chosen category, "New note" starts in it; with `read`, the new note starts without a category and is the user's own.

#### Scenario: Shared tree in the side panel
- **WHEN** Ann shared "Errands" with its subcategory "Pharmacy" with Bob
- **THEN** Bob's side panel shows "Errands" below "Ann", with "Pharmacy" below it

#### Scenario: Choose a shared category
- **WHEN** Bob chooses "Errands" in his side panel
- **THEN** the grid shows the notes of "Errands" and "Pharmacy", and the address is `/notes?category=<id of Errands>`

#### Scenario: New note in a shared category
- **WHEN** Bob has the level `edit` on "Errands", has chosen it and activates "New note" and types "nails"
- **THEN** the note is created in Ann's "Errands"

#### Scenario: Badge of a note in a shared category
- **WHEN** "Prescriptions" is in "Errands/Pharmacy" and Bob has the level `read` on "Errands"
- **THEN** its badge shows "Pharmacy" with its icon and colour and the tooltip "Errands › Pharmacy", and can't be activated

### Requirement: Owner-only category features
Creating, renaming, moving and deleting categories, changing their icon and colour, sharing them and inviting people to them SHALL stay with the category's owner. The default category for new notes and the root category of app tokens SHALL be one of the user's own categories; a shared category responds 400 as an unknown category does.

#### Scenario: Shared category as default
- **WHEN** Bob sets the `categoryId` of Ann's shared "Errands" as his default category for new notes
- **THEN** the server responds as for a category that doesn't exist, and his default is unchanged

#### Scenario: Shared category as token root
- **WHEN** Bob creates a Memos token with `rootCategoryId` of Ann's shared "Errands"
- **THEN** the server responds 400 with `invalid_root_category`
