# note-sharing Specification

## Purpose

Lets the owner of a note share it with people and groups at the level read or edit, and shows notes shared with a user on the notes page, in the editor, in connected apps and in dashboard widgets.
## Requirements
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
For anyone other than the owner, a note in a category they have access to SHALL carry its `categoryId`, and its category is shown with title, icon, colour and the path from the topmost category shared with them (see the `category-sharing` capability). A note in a category they have no access to SHALL carry only the category's title, as `categoryTitle`, and `categoryId` `null`; its icon, colour, path, parent and the owner's other categories SHALL NOT be revealed. A note without a category has `categoryId` and `categoryTitle` `null`.

#### Scenario: Category title
- **WHEN** "Groceries" is in Ann's category "Errands", below "Home", and Ann shared only the note with Bob
- **THEN** Bob's response for "Groceries" has `categoryTitle` "Errands", `categoryId` `null`, and nothing about "Home"

#### Scenario: Category shared too
- **WHEN** Ann shared the category "Errands" with Bob, and "Groceries" is in "Errands"
- **THEN** Bob's response for "Groceries" has the `categoryId` of "Errands"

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
Note widgets, note lists, recent notes widgets and selected notes widgets SHALL also offer and show notes shared with the widget's owner, on their own or through a category, as "Shared notes in widgets" describes. `GET /api/notes` without `include=shared` SHALL keep listing only the user's own notes.

#### Scenario: Widget settings
- **WHEN** Ann shared "Groceries" with Bob and Bob opens the settings of a note widget
- **THEN** "Groceries" is offered, with a share icon and Ann's name

### Requirement: Shared notes in widgets
A widget SHALL show a note shared with its owner with the data of the note's owner, the widget owner's level on it and the widget owner's own pinned and archived flags. Its row, or the note widget's header, SHALL show a share icon with the tooltip "Shared by <name>" / "Geteilt von <name>", naming the note's owner, or their slug when they have no name. For a note in a category the widget owner has access to, the category line shows the category with the path from the topmost category shared with them; otherwise only the category's title.

For the widget's owner, actions follow their level: ticking a task in a note widget needs `edit`, and opening a note opens the editor modal in the shared mode of `/notes/<id>` (see "Shared note in the editor"). When the widget owner no longer has access to a note a widget refers to, the widget treats the note as it treats a deleted note, with "This note is no longer available" / "Diese Notiz ist nicht mehr verfügbar" instead of "This note no longer exists"; a note list on a category they no longer have access to shows "This category is no longer available" / "Diese Kategorie ist nicht mehr verfügbar".

Anyone other than the widget's owner SHALL get a shared note in a widget only when "Show to other viewers" is on and they have their own access to the note: they own it or have at least the level `read` on it. A note widget or note list on a shared note or category is left out entirely for viewers without that access. In a note list on "All notes", a recent notes widget and selected notes, each shared note without that access is left out of the viewer's rows, after the number of notes was applied, while the widget owner's own notes stay as before. Signed-out visitors and public visitors never get shared notes. People who can edit the layout and get no rows of a widget see the placeholder of the `widget-ownership` capability.

Saving a layout with a note ID or category ID of someone else requires that the widget's owner has at least the level `read` on it at that time; otherwise the layout is rejected with 400 and `invalid_layout`. IDs that the stored widget already had aren't checked again. Next to "Show to other viewers", the settings dialog of a widget that shows or may show shared notes SHALL say "Shared notes are shown only to people who also have access to them." / "Geteilte Notizen sehen nur Personen, die auch Zugriff darauf haben."

#### Scenario: Shared note in a note widget
- **WHEN** Ann shared "Groceries" with Bob at the level `edit`, and Bob adds a note widget for it
- **THEN** the widget shows "Groceries" with the share icon "Shared by Ann", and Bob can tick its tasks

#### Scenario: Read level in a note widget
- **WHEN** Bob has the level `read` on "Groceries" and clicks a task in his widget
- **THEN** the task doesn't change, and "Open note" opens the editor in its read-only shared mode

#### Scenario: Recent notes with shared notes
- **WHEN** Ann created "Hardware" yesterday in "Errands", which she shared with Bob, and Bob's recent notes widget sorts by "Added"
- **THEN** "Hardware" is among Bob's rows with the share icon

#### Scenario: Viewer without access
- **WHEN** Bob's dashboard "Home" is shared with Carol and Dave, Bob's recent notes widget with "Show to other viewers" on shows Bob's "Plan" and Ann's "Groceries", and Ann shared "Groceries" with Carol but not with Dave
- **THEN** Carol sees "Plan" and "Groceries", and Dave sees "Plan" only, with no trace of "Groceries"

#### Scenario: Public dashboard
- **WHEN** Bob's dashboard "Home" with that widget is public and a signed-out visitor opens it
- **THEN** the visitor sees "Plan" only

#### Scenario: Note list on a shared category
- **WHEN** Bob's note list shows Ann's shared "Errands" with "Include subcategories" on
- **THEN** it shows the notes of "Errands" and its subcategories, with Bob's own flags

#### Scenario: Access removed
- **WHEN** Ann removes the share of "Groceries" with Bob, and Bob has a note widget for it
- **THEN** the widget shows "This note is no longer available" to Bob, and others don't get it

#### Scenario: Save a note that isn't shared
- **WHEN** a layout is saved with a note widget for a note of Ann that isn't shared with the widget's owner
- **THEN** the server responds 400 with `invalid_layout`
