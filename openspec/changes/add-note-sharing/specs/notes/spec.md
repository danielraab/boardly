# Spec Delta

## MODIFIED Requirements

### Requirement: Notes API
The server SHALL offer these endpoints to the signed-in owner, and to people a note is shared with as far as their level allows (see the `note-sharing` capability), and respond 401 without a session:
- `GET /api/notes` lists all of the user's notes, archived ones included, with all their fields, ordered by time of last change, newest first, then by ID. With `include=shared`, it also lists the notes shared with the user, in the same order.
- `GET /api/notes/{id}` returns one note.
- `POST /api/notes` creates a note from `title`, `icon`, `color`, `categoryId`, `pinned`, `archived` and either `content` or `text` (all optional; a missing content is an empty document, and a missing flag is `false`) and responds 201 with the note. `text` is plain text that the server turns into the content (see "Content from plain text" in the note-document spec). A request with both `content` and `text`, or a `text` that isn't a string, gets 400 `invalid_request`.
- `PATCH /api/notes/{id}` changes the given fields of a note. The body SHALL contain the `version` the change is based on. A change based on the current version is applied as sent; a change based on an earlier, kept version is merged into the current note; otherwise the server responds 409 with `version_conflict` and changes nothing (see "Saving from an earlier version" in the `note-merge` capability). It responds 200 with the changed note and `merge`.
- `DELETE /api/notes/{id}` deletes the note and responds 204. Its attachments are not deleted (see "Attachment references" in the `note-attachments` capability).

A note is returned with `pinned` and `archived` as booleans besides its other fields, and with `attachments`: the attachments its content contains, each once, in the order they first appear, as `{ "id", "name", "contentType", "size", "url" }`. Every note SHALL carry `owner` (`id`, `slug`, `name`), `level` (`owner`, `edit` or `read`, the user's level on it) and `shared`, which is `true` for the owner's own note that has at least one share and always `false` for others. For people a note is shared with, `categoryId` is `null`, `categoryTitle` is the category's title or `null`, and `pinned` and `archived` are their own flags (see "Own pinned and archived flags" in the `note-sharing` capability); for the owner, `categoryTitle` is `null`. A note of another user that isn't shared with the user, or one that doesn't exist, gets 404 `not_found`. An icon is `null`, `{"type": "symbol", "name": "<symbol>"}` or `{"type": "image", "imageId": "<id>"}`. An unknown symbol, an image that isn't an upload of the same user, an unknown colour, a category that isn't one of the user's, or a `pinned` or `archived` that isn't a boolean gets 400 `invalid_note`. An invalid content document, or a `text` whose document would be larger than allowed, gets 400 `invalid_document`.

#### Scenario: Create and list
- **WHEN** Ann creates the notes "Groceries" and then "Sprint plan", and lists her notes
- **THEN** the list shows "Sprint plan" first and "Groceries" second

#### Scenario: Edited note moves up
- **WHEN** Ann then edits "Groceries" and lists her notes again
- **THEN** "Groceries" comes first

#### Scenario: Stale version
- **WHEN** a note has version 3 and a PATCH with `version: 2` changes its colour, and version 3 changed only its title
- **THEN** the server responds 200 with version 4, the new colour and the title of version 3

#### Scenario: Version not kept
- **WHEN** a note has version 3 and a PATCH with `version: 7` arrives
- **THEN** the server responds 409 with `version_conflict`, and the note is unchanged

#### Scenario: Other user's note
- **WHEN** Bob requests `GET /api/notes/{id}` for one of Ann's notes
- **THEN** the server responds 404 with `not_found`

#### Scenario: Other user's category
- **WHEN** Ann saves a note with the ID of one of Bob's categories
- **THEN** the server responds 400 with `invalid_note`

#### Scenario: Other user's image
- **WHEN** Ann saves a note whose icon is an image Bob uploaded
- **THEN** the server responds 400 with `invalid_note`

#### Scenario: Create from text
- **WHEN** Ann sends `POST /api/notes` with `{"text": "milk\neggs"}`
- **THEN** the server responds 201, and the note's content is one paragraph "milk", a line break, "eggs"

#### Scenario: Content and text
- **WHEN** a client sends `POST /api/notes` with both `content` and `text`
- **THEN** the server responds 400 with `invalid_request` and creates nothing

#### Scenario: Archive through the API
- **WHEN** Ann sends `PATCH /api/notes/{id}` with `{"version": 2, "archived": true}` for a note with version 2
- **THEN** the server responds 200 with the note, `archived` `true` and version 3, and `GET /api/notes` still lists it

#### Scenario: Flag that isn't a boolean
- **WHEN** a client sends `PATCH /api/notes/{id}` with `"pinned": "yes"`
- **THEN** the server responds 400 with `invalid_note`, and the note is unchanged

#### Scenario: Note with attachments
- **WHEN** "Garden" contains `roses.jpg`, then `plan.pdf`, then `roses.jpg` again
- **THEN** `GET /api/notes/{id}` returns `attachments` with `roses.jpg` and `plan.pdf`, in this order

#### Scenario: Shared notes on request
- **WHEN** Ann shared "Groceries" with Bob, and Bob sends `GET /api/notes` and then `GET /api/notes?include=shared`
- **THEN** the first list contains only Bob's own notes, and the second also "Groceries" with `owner` Ann and Bob's `level`

#### Scenario: Shared note of Bob
- **WHEN** Ann shared "Groceries" with Bob and Bob requests `GET /api/notes/{id}` for it
- **THEN** the server responds 200 with the note, `level` `read` or `edit`, and `shared` `false`

### Requirement: Notes page
`/notes` SHALL require a signed-in user and show the heading "Notes" / "Notizen", a "New note" / "Neue Notiz" button, the category side panel (see the `note-categories` capability) and the user's notes and the notes shared with them as a grid of cards (see "Shared notes on the notes page" in the `note-sharing` capability). The grid SHALL show only the notes of the entry chosen in the side panel: archived notes only with "Archived", and every other entry only notes that aren't archived. Within the grid, pinned notes SHALL come first; pinned and unpinned notes are each ordered by time of last change, newest first. For a note shared with the user, pinned and archived are the user's own flags. The number of columns SHALL follow the available width, with one column at phone width. Each card's "Open note" / "Notiz öffnen" button SHALL open `/notes/<id>`. Signed-out visitors SHALL be sent to `/login`. The document title is "Notes - <app title>".

#### Scenario: Open a note
- **WHEN** Ann activates "Open note" on the card "Groceries" on `/notes`
- **THEN** the browser shows `/notes/<id of Groceries>`

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/notes`
- **THEN** the browser shows `/login`

#### Scenario: Phone width
- **WHEN** `/notes` is viewed 375 px wide
- **THEN** the cards are shown in one column

#### Scenario: Pinned first
- **WHEN** Ann changed "Plumber" an hour ago and "Groceries" a week ago, and "Groceries" is pinned
- **THEN** "Groceries" is the first card and "Plumber" the second

#### Scenario: Pinned note of another category
- **WHEN** "Groceries" is pinned and in "Home", and Ann chooses "Work"
- **THEN** the grid doesn't show "Groceries"

#### Scenario: Archived note left out
- **WHEN** "Old plan" is archived and Ann chooses "All notes"
- **THEN** the grid doesn't show "Old plan"

### Requirement: Note editor page
`/notes/<id>` SHALL require a signed-in user and show a "Notes" / "Notizen" back link to `/notes`, the note's icon button, a title field with the placeholder "Title" / "Titel", the category badge, a colour button, the attachments button (see "Attachments button" in the `note-attachments` capability), a menu, and the content editor (see the `note-document` capability), with the note's colour as background. The menu SHALL hold, in this order, "Pin note" / "Notiz anheften" (or "Unpin note" / "Notiz lösen" for a pinned note), "Archive note" / "Notiz archivieren" (or "Unarchive note" / "Notiz wiederherstellen" for an archived note), "Share note" / "Notiz teilen" (see "Note share dialog" in the `sharing` capability) and "Delete note" / "Notiz löschen". For a note shared with the user, the page works as "Shared note in the editor" in the `note-sharing` capability describes. A pinned note SHALL show the pin icon and an archived note the mark "Archived" / "Archiviert" next to the category badge. The icon button SHALL open the icon chooser with the tabs "Own image" and "Symbol" and a "Remove icon" button, as for the link widget. The colour button SHALL offer the note colours and "No colour" / "Keine Farbe", each shown in the active theme. The document title is the note's display title followed by " - <app title>". An unknown note, or one of another user that isn't shared with the user, SHALL show the not-found page.

#### Scenario: Change the colour
- **WHEN** Ann opens "Groceries", activates the colour button and chooses `yellow`
- **THEN** the editor background turns to the yellow note colour, and the card on `/notes` is yellow too

#### Scenario: Choose an icon
- **WHEN** Ann opens the icon chooser, switches to "Symbol" and picks "cart"
- **THEN** the icon button and the card show the cart symbol

#### Scenario: Document title
- **WHEN** Ann opens the note "Groceries" in English
- **THEN** the document title is "Groceries - Boardly"

#### Scenario: Unknown note
- **WHEN** Ann opens `/notes/doesnotexist`
- **THEN** the page shows the not-found message

#### Scenario: Menu order
- **WHEN** Ann opens the menu of a note that is neither pinned nor archived
- **THEN** it shows "Pin note", "Archive note", "Share note" and "Delete note", in this order

#### Scenario: Attachments button
- **WHEN** Ann opens "Garden", which contains two attachments
- **THEN** the header shows the paperclip button with the number 2 next to the colour button

### Requirement: Create notes
"New note" SHALL open `/notes/new`, an empty editor page whose note doesn't exist yet. The note SHALL be created on the server only when its title, content, icon, colour, category, pinned flag or archived flag is first changed; the address then changes to `/notes/<id>` without adding a history entry. Leaving `/notes/new` without a change SHALL NOT create a note. When a category is chosen in the side panel, the new note SHALL start with that category; "All notes", "Uncategorized", "Archived", "Shared with me" and the entries of its owners start without one, and a new note is never archived. A new note is always the user's own, also when "Shared with me" is chosen.

#### Scenario: Typing creates the note
- **WHEN** Ann activates "New note" and types "milk"
- **THEN** a note with the content "milk" is created, and the address becomes `/notes/<its id>`

#### Scenario: Abandoned new note
- **WHEN** Ann activates "New note" and goes back without typing
- **THEN** no note is created

#### Scenario: Category from the side panel
- **WHEN** Ann has chosen "Work" in the side panel and activates "New note"
- **THEN** the new note shows the badge "Work"

#### Scenario: New note from the archive
- **WHEN** Ann has chosen "Archived" in the side panel, activates "New note" and types "milk"
- **THEN** the new note has no category and isn't archived

#### Scenario: New note from Shared with me
- **WHEN** Bob has chosen "Shared with me" in the side panel, activates "New note" and types "milk"
- **THEN** the new note is Bob's own, has no category and isn't shared

### Requirement: Pin and archive notes
Choosing "Pin note" or "Unpin note" in the note menu SHALL pin or unpin the note, and "Archive note" or "Unarchive note" SHALL archive or unarchive it, without asking for confirmation. For a note shared with the user, these change only the user's own flags (see "Own pinned and archived flags" in the `note-sharing` capability) and never cause `version_conflict`. The change SHALL be saved right away together with any unsaved changes of the editor, with the same save status, retry and `version_conflict` handling as in "Autosave", and the editor stays open. The menu, the pin icon and the archived mark SHALL show the new state at once. In the note editor modal of dashboards (see the `note-widget` capability) the menu offers the same actions, and the widgets show the new state after the modal saved.

#### Scenario: Pin from the editor
- **WHEN** Ann opens "Groceries", chooses "Pin note" and goes back to `/notes`
- **THEN** the editor showed the pin icon at once, the menu then offered "Unpin note", and "Groceries" is the first card on `/notes`

#### Scenario: Archive from the editor
- **WHEN** Ann opens "Old plan", chooses "Archive note" and goes back to `/notes`
- **THEN** "Old plan" isn't shown with "All notes" and is shown with "Archived"

#### Scenario: Unarchive
- **WHEN** Ann chooses "Archived", opens "Old plan" and chooses "Unarchive note"
- **THEN** "Old plan" is no longer archived and is shown again with "All notes"

#### Scenario: Changed elsewhere
- **WHEN** Ann chooses "Pin note" while the note was changed in another tab
- **THEN** the editor says that the note was changed elsewhere and becomes read-only, and the note isn't pinned

#### Scenario: Pin a shared note
- **WHEN** Bob chooses "Pin note" on "Groceries", which Ann shared with him at the level `read`
- **THEN** "Groceries" is pinned for Bob, and Ann's `/notes` shows it as before
