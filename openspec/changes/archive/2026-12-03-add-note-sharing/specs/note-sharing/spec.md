# Spec Delta

## ADDED Requirements

### Requirement: Shareable notes
The owner of a note SHALL be able to share it at the level `read` or `edit` (see "Note shares" in the `sharing` capability). A share gives access to that note only. Categories can't be shared. A note keeps its shares when its owner changes its category, pins, archives or edits it.

#### Scenario: Share a note
- **WHEN** Ann shares "Groceries" with Bob at the level `edit`
- **THEN** Bob can open and change "Groceries"

#### Scenario: Category changed
- **WHEN** Ann shared "Groceries" with Bob and moves it from "Home" to "Errands"
- **THEN** Bob still has access to "Groceries"

### Requirement: Access to a shared note
A person's level on someone else's note SHALL be the highest level among the shares of the note that match them: the share with them and the shares with every group they belong to. Without such a share, the note behaves as if it didn't exist, and every response is the same as for a note that doesn't exist. Access never comes from public dashboards. While the note's owner is scheduled for deletion, nobody else has access.

#### Scenario: Access through a group
- **WHEN** Ann shared "Groceries" with "Family" at the level `read` and Bob is a member of "Family"
- **THEN** Bob can open "Groceries"

#### Scenario: Highest level wins
- **WHEN** Ann shared "Groceries" with Bob at the level `read` and with "Family", which Bob belongs to, at the level `edit`
- **THEN** Bob can change "Groceries"

#### Scenario: Share removed
- **WHEN** Ann removes the share of "Groceries" with Bob
- **THEN** Bob gets 404 `not_found` for `GET /api/notes/{id}`, and `/notes/<id>` shows him the not-found page

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann shared "Groceries" with Bob and Ann's account is scheduled for deletion
- **THEN** Bob gets 404 `not_found` for the note, and it isn't listed on his `/notes`

### Requirement: What the read level allows
A person with the level `read` on a note SHALL be able to see its title, icon, colour, content, attachments, category title and owner, open its attachments, see who else has it open (see the `note-presence` capability), and pin, unpin, archive and unarchive it for themselves (see "Own pinned and archived flags"). They can't change its title, icon, colour, category or content, tick its tasks, add attachments, delete it or manage its shares. Such requests respond 404 `not_found`.

#### Scenario: Read the note
- **WHEN** Ann shared "Groceries" with Bob at the level `read` and Bob opens it
- **THEN** Bob sees its title, content and attachments

#### Scenario: Change refused
- **WHEN** Bob with the level `read` sends `PATCH /api/notes/{id}` with a new title for "Groceries"
- **THEN** the server responds 404 with `not_found`, and the note is unchanged

#### Scenario: Task can't be ticked
- **WHEN** Bob with the level `read` looks at the card of "Groceries"
- **THEN** its checkboxes show their state and can't be toggled

### Requirement: What the edit level allows
A person with the level `edit` on a note SHALL be able to do what the level `read` allows and to change its title, icon, colour and content, tick its tasks, and add attachments to it (see "Attachments added to shared notes"). An icon they set SHALL be a symbol or no icon; an image icon, which would have to be an upload of the note's owner, responds 400 `invalid_note`. They can't change its category, delete it, or see or manage its shares and invitations; such requests respond 404 `not_found`, and a `categoryId` in a `PATCH` responds 400 `invalid_note`. Their changes are merged with changes made elsewhere as the `note-merge` capability describes, and every change counts as a change of the note, with its version and time of last change.

#### Scenario: Edit the content
- **WHEN** Ann shared "Groceries" with Bob at the level `edit` and Bob adds "bread"
- **THEN** the note contains "bread", and Ann sees it the next time she opens the note

#### Scenario: Edited at the same time
- **WHEN** Ann adds "milk" at the start of "Groceries" while Bob adds "bread" at the end
- **THEN** after both saves the note contains "milk" and "bread"

#### Scenario: Delete refused
- **WHEN** Bob with the level `edit` sends `DELETE /api/notes/{id}` for "Groceries"
- **THEN** the server responds 404 with `not_found`, and the note still exists

#### Scenario: Category refused
- **WHEN** Bob with the level `edit` sends a `PATCH` with a `categoryId` for "Groceries"
- **THEN** the server responds 400 with `invalid_note`, and the note is unchanged

### Requirement: Own pinned and archived flags
Everyone a note is shared with SHALL have their own pinned and archived flags for it, whatever their level. Both are off until they set them. A `PATCH /api/notes/{id}` from them with `pinned` or `archived` SHALL set their own flags and never the note's; setting only flags SHALL NOT change the note, its version or its time of last change, and the `version` of such a request is not checked. Every response for a shared note SHALL contain the viewer's own flags as `pinned` and `archived`. The owner's flags stay those of the note and are never shown to others. The flags of a person without access are never used. They SHALL be kept, so they apply again when the person gets access again, and deleted with the note or with the person's account.

#### Scenario: Pin for myself
- **WHEN** Ann shared "Groceries" with Bob at the level `read` and Bob pins it
- **THEN** "Groceries" is pinned for Bob, isn't pinned for Ann, and its version is unchanged

#### Scenario: Owner archives
- **WHEN** Ann archives "Groceries", which she shared with Bob
- **THEN** "Groceries" is archived for Ann and not for Bob

#### Scenario: Flags and content together
- **WHEN** Bob with the level `edit` sends a `PATCH` with `pinned: true` and a new title, based on the current version
- **THEN** the note gets the new title and a new version, and only Bob's own flag is pinned

#### Scenario: Share removed and given again
- **WHEN** Bob had archived "Groceries", Ann removes his share and later shares it with him again
- **THEN** "Groceries" is archived for Bob again

### Requirement: Category of a shared note
For anyone other than the owner, a note with a category SHALL carry only the category's title, as `categoryTitle`, and `categoryId` `null`. Its icon, colour, path, parent and the owner's other categories SHALL NOT be revealed. A note without a category has `categoryTitle` `null`.

#### Scenario: Category title
- **WHEN** "Groceries" is in Ann's category "Errands", below "Home", and Ann shared it with Bob
- **THEN** Bob's response for "Groceries" has `categoryTitle` "Errands", `categoryId` `null`, and nothing about "Home"

### Requirement: Attachments added to shared notes
Attachments that someone with the level `edit` adds to a shared note SHALL belong to the note's owner, because a note's content only refers to its owner's attachments (see the `note-document` capability). They count as uploads of the owner, appear on the owner's `/attachments` page and are marked and deleted as the `note-attachments` capability describes. The person who added them can't list, keep or delete them on `/attachments`.

#### Scenario: Editor adds a photo
- **WHEN** Bob with the level `edit` adds `receipt.jpg` to Ann's note "Groceries"
- **THEN** the photo is shown in "Groceries" for both, it is listed on Ann's `/attachments`, and not on Bob's

### Requirement: Owner-only note features
Changing a shared note's category, deleting it, sharing it and inviting people to it SHALL stay with the note's owner. The note's earlier versions are not offered to anyone, as before.

#### Scenario: Editor can't share
- **WHEN** Bob with the level `edit` requests `GET /api/shares/note/{id}` for Ann's note
- **THEN** the server responds 404 with `not_found`

### Requirement: Shared notes on the notes page
`/notes` SHALL include the notes shared with the user. "All notes" shows the user's own notes and the shared notes that aren't archived for the user, and "Archived" shows both kinds that are archived for the user. Shared notes are ordered with the user's own notes as the `notes` capability describes, with the user's own pinned flag. A shared note's card SHALL show a share icon next to its title, with the tooltip "Shared by <name>" / "Geteilt von <name>" naming the owner, or their slug when they have no name, and the category badge with only the category's title. A card of the user's own note that has at least one share SHALL show the share icon with the tooltip "Shared" / "Geteilt". Inline editing, checkboxes and the category badge on a shared note's card follow the user's level: with `read` the card can't be edited inline and its checkboxes can't be toggled, and the badge can't be activated at any level.

#### Scenario: Shared note in All notes
- **WHEN** Ann shared "Groceries" with Bob and Bob opens `/notes`
- **THEN** "Groceries" is among his cards, with a share icon whose tooltip is "Shared by Ann"

#### Scenario: Archived for me
- **WHEN** Bob archived the shared note "Groceries"
- **THEN** "All notes" doesn't show it and "Archived" does

#### Scenario: Pinned for me
- **WHEN** Bob pinned the shared note "Groceries"
- **THEN** "Groceries" is among his first cards on `/notes`

#### Scenario: Own shared note
- **WHEN** Ann shared "Groceries" with Bob and Ann opens `/notes`
- **THEN** "Groceries" shows the share icon with the tooltip "Shared"

#### Scenario: Read-only card
- **WHEN** Bob has the level `read` on "Groceries" and clicks its content on `/notes`
- **THEN** the card doesn't turn into an inline editor

### Requirement: Shared note in the editor
`/notes/<id>` SHALL open a note shared with the user. Below the header, the page shows "Shared by <name>" / "Geteilt von <name>" with the owner's name or slug, and "Can view" / "Kann ansehen" or "Can edit" / "Kann bearbeiten" for the user's level. With `read`, the title field, the content, the icon button and the colour button can't be changed, and the toolbar offers no formatting or "Add attachment". With `edit`, they can, and the icon chooser offers only "Symbol" and "Remove icon". The category badge shows only the category's title and can't be activated, and a note without a category shows no "Add category" button. The menu offers "Pin note" / "Unpin note" and "Archive note" / "Unarchive note" for the user's own flags, and neither "Delete note" nor "Share note". Autosave, presence and taking over changes made elsewhere work as for the user's own notes.

#### Scenario: Open a shared note
- **WHEN** Ann shared "Groceries" with Bob at the level `read` and Bob opens `/notes/<id>`
- **THEN** the page shows "Shared by Ann" and "Can view", and Bob can't type into the content

#### Scenario: Edit a shared note
- **WHEN** Bob has the level `edit` and types "bread" into "Groceries"
- **THEN** the note is saved, and the page shows "Saved"

#### Scenario: Menu of a shared note
- **WHEN** Bob opens the menu of "Groceries", which Ann shared with him
- **THEN** it shows "Pin note" and "Archive note", and no "Delete note" or "Share note"

#### Scenario: Seen together
- **WHEN** Ann and Bob both have "Groceries" open
- **THEN** within 15 seconds both editors show "Also open elsewhere", with the other's name in the tooltip

### Requirement: Shared notes outside the notes page
Note widgets, the note list widget, the recent notes widget and the selected notes widget SHALL keep offering and showing only their owner's own notes. `GET /api/notes` without `include=shared` SHALL keep listing only the user's own notes.

#### Scenario: Widget settings
- **WHEN** Ann shared "Groceries" with Bob and Bob opens the settings of a note widget
- **THEN** "Groceries" isn't offered
