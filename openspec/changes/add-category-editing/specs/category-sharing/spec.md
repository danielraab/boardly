# Spec Delta

## MODIFIED Requirements

### Requirement: What the edit level allows in a category
A person with the level `edit` on a category SHALL be able to do what the level `read` allows and:
- create notes in it and its subcategories; such a note belongs to the category's owner (see "Notes created by others");
- change notes there as the level `edit` on a note allows;
- delete notes there;
- move notes between categories they have the level `edit` on, within the same owner's tree;
- create subcategories in it and its subcategories; such a category belongs to the category's owner;
- rename, change the icon and colour of, move and delete a category, when they have the level `edit` on its parent category.

So the category a share is on, and every category they have the level `edit` on only through that share, can't be renamed, moved or deleted by them. A category's icon they set SHALL be a symbol or no icon; an image icon responds 400 `invalid_category`. Moving a category is possible only to a parent of the same owner on which they have the level `edit`; the top level, a category of another owner and one of their own respond 400 `invalid_parent`. They can't delete a category that has shares or open invitations of its own, or that is the root category of an active app token; such a delete responds 409 `category_in_use` and changes nothing.

Moving a note to "No category", to a category of another owner, to one of their own categories, or to a category where they have only `read` SHALL respond 400 `invalid_note` and change nothing. A note they have the level `edit` on only through a share of the note itself, and not through its category, can't be deleted or moved by them, as before. Sharing categories stays with the owner. Other requests the level doesn't allow respond 404 `not_found`.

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

#### Scenario: Shared category stays fixed
- **WHEN** Bob with the level `edit` on "Errands" sends `PATCH /api/note-categories/{id}` to rename "Errands"
- **THEN** the server responds 404 with `not_found`, and "Errands" is unchanged

#### Scenario: Editor adds a subcategory
- **WHEN** Bob with the level `edit` on "Errands" creates "Hardware store" with the parent "Errands"
- **THEN** "Hardware store" is in Ann's tree below "Errands", and Ann sees it in her side panel

#### Scenario: Editor renames a subcategory
- **WHEN** Bob with the level `edit` on "Errands" renames "Errands/Pharmacy" to "Drugstore"
- **THEN** Ann's side panel shows "Drugstore" below "Errands"

#### Scenario: Higher level only further down
- **WHEN** Bob has the level `read` on "Errands" and `edit` on "Errands/Pharmacy", and renames "Pharmacy"
- **THEN** the server responds 404 with `not_found`, because he doesn't have the level `edit` on "Errands"

#### Scenario: Move a category out
- **WHEN** Bob with the level `edit` on "Errands" sets the parent of "Errands/Pharmacy" to `null`
- **THEN** the server responds 400 with `invalid_parent`, and "Pharmacy" stays below "Errands"

#### Scenario: Delete a subcategory
- **WHEN** Bob with the level `edit` on "Errands" deletes "Errands/Pharmacy", which holds "Prescriptions"
- **THEN** "Pharmacy" no longer exists, and "Prescriptions" is in "Errands"

#### Scenario: Subcategory shared on its own
- **WHEN** Ann also shared "Errands/Pharmacy" with Carol, and Bob deletes "Pharmacy"
- **THEN** the server responds 409 with `category_in_use`, and Carol's share stays

### Requirement: Owner-only category features
Sharing categories, inviting people to them, and changing a category that the user has the level `edit` on only through a share on that category itself, SHALL stay with the category's owner (see "What the edit level allows in a category"). The default category for new notes and the root category of app tokens SHALL be one of the user's own categories; a shared category responds 400 as an unknown category does.

#### Scenario: Shared category as default
- **WHEN** Bob sets the `categoryId` of Ann's shared "Errands" as his default category for new notes
- **THEN** the server responds as for a category that doesn't exist, and his default is unchanged

#### Scenario: Shared category as token root
- **WHEN** Bob creates a Memos token with `rootCategoryId` of Ann's shared "Errands"
- **THEN** the server responds 400 with `invalid_root_category`
