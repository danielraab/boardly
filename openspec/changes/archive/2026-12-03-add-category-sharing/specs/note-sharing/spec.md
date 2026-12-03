# Spec Delta

## MODIFIED Requirements

### Requirement: Shareable notes
The owner of a note SHALL be able to share it at the level `read` or `edit` (see "Note shares" in the `sharing` capability). A share of a note gives access to that note only. A note is also shared when its category, or a category above it, is shared (see the `category-sharing` capability). A note keeps its shares when its owner changes its category, pins, archives or edits it.

#### Scenario: Share a note
- **WHEN** Ann shares "Groceries" with Bob at the level `edit`
- **THEN** Bob can open and change "Groceries"

#### Scenario: Category changed
- **WHEN** Ann shared "Groceries" with Bob and moves it from "Home" to "Errands"
- **THEN** Bob still has access to "Groceries"

### Requirement: Access to a shared note
A person's level on someone else's note SHALL be the highest level among the shares of the note that match them, the share with them and the shares with every group they belong to, and their level on the note's category (see "Access through categories" in the `category-sharing` capability). Without any of these, the note behaves as if it didn't exist, and every response is the same as for a note that doesn't exist. Access never comes from public dashboards. While the note's owner is scheduled for deletion, nobody else has access.

#### Scenario: Access through a group
- **WHEN** Ann shared "Groceries" with "Family" at the level `read` and Bob is a member of "Family"
- **THEN** Bob can open "Groceries"

#### Scenario: Highest level wins
- **WHEN** Ann shared "Groceries" with Bob at the level `read` and with "Family", which Bob belongs to, at the level `edit`
- **THEN** Bob can change "Groceries"

#### Scenario: Access through the category
- **WHEN** Ann shared the category "Errands" with Bob, and "Groceries" is in "Errands"
- **THEN** Bob can open "Groceries"

#### Scenario: Share removed
- **WHEN** Ann removes the share of "Groceries" with Bob, and "Groceries" isn't in a category shared with him
- **THEN** Bob gets 404 `not_found` for `GET /api/notes/{id}`, and `/notes/<id>` shows him the not-found page

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann shared "Groceries" with Bob and Ann's account is scheduled for deletion
- **THEN** Bob gets 404 `not_found` for the note, and it isn't listed on his `/notes`

### Requirement: What the edit level allows
A person with the level `edit` on a note SHALL be able to do what the level `read` allows and to change its title, icon, colour and content, tick its tasks, and add attachments to it (see "Attachments added to shared notes"). An icon they set SHALL be a symbol or no icon; an image icon, which would have to be an upload of the note's owner, responds 400 `invalid_note`. They can't see or manage its shares and invitations; such requests respond 404 `not_found`. Deleting the note and changing its category need the level `edit` on its category (see "What the edit level allows in a category" in the `category-sharing` capability). Without it, deleting responds 404 `not_found`, and a `categoryId` in a `PATCH` responds 400 `invalid_note`. Their changes are merged with changes made elsewhere as the `note-merge` capability describes, and every change counts as a change of the note, with its version and time of last change.

#### Scenario: Edit the content
- **WHEN** Ann shared "Groceries" with Bob at the level `edit` and Bob adds "bread"
- **THEN** the note contains "bread", and Ann sees it the next time she opens the note

#### Scenario: Edited at the same time
- **WHEN** Ann adds "milk" at the start of "Groceries" while Bob adds "bread" at the end
- **THEN** after both saves the note contains "milk" and "bread"

#### Scenario: Delete refused
- **WHEN** Bob has the level `edit` on "Groceries" only through a share of the note, and sends `DELETE /api/notes/{id}` for it
- **THEN** the server responds 404 with `not_found`, and the note still exists

#### Scenario: Category refused
- **WHEN** Bob has the level `edit` on "Groceries" only through a share of the note, and sends a `PATCH` with a `categoryId` for it
- **THEN** the server responds 400 with `invalid_note`, and the note is unchanged

### Requirement: Category of a shared note
For anyone other than the owner, a note in a category they have access to SHALL carry its `categoryId`, and its category is shown with title, icon, colour and the path from the topmost category shared with them (see the `category-sharing` capability). A note in a category they have no access to SHALL carry only the category's title, as `categoryTitle`, and `categoryId` `null`; its icon, colour, path, parent and the owner's other categories SHALL NOT be revealed. A note without a category has `categoryId` and `categoryTitle` `null`.

#### Scenario: Category title
- **WHEN** "Groceries" is in Ann's category "Errands", below "Home", and Ann shared only the note with Bob
- **THEN** Bob's response for "Groceries" has `categoryTitle` "Errands", `categoryId` `null`, and nothing about "Home"

#### Scenario: Category shared too
- **WHEN** Ann shared the category "Errands" with Bob, and "Groceries" is in "Errands"
- **THEN** Bob's response for "Groceries" has the `categoryId` of "Errands"
