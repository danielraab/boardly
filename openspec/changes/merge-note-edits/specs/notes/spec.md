## MODIFIED Requirements

### Requirement: Notes API
The server SHALL offer these endpoints to the signed-in owner, and respond 401 without a session:
- `GET /api/notes` lists all of the user's notes, archived ones included, with all their fields, ordered by time of last change, newest first, then by ID.
- `GET /api/notes/{id}` returns one note.
- `POST /api/notes` creates a note from `title`, `icon`, `color`, `categoryId`, `pinned`, `archived` and either `content` or `text` (all optional; a missing content is an empty document, and a missing flag is `false`) and responds 201 with the note. `text` is plain text that the server turns into the content (see "Content from plain text" in the note-document spec). A request with both `content` and `text`, or a `text` that isn't a string, gets 400 `invalid_request`.
- `PATCH /api/notes/{id}` changes the given fields of a note. The body SHALL contain the `version` the change is based on. A change based on the current version is applied as sent; a change based on an earlier, kept version is merged into the current note; otherwise the server responds 409 with `version_conflict` and changes nothing (see "Saving from an earlier version" in the `note-merge` capability). It responds 200 with the changed note and `merge`.
- `DELETE /api/notes/{id}` deletes the note and responds 204. Its attachments are not deleted (see "Attachment references" in the `note-attachments` capability).

A note is returned with `pinned` and `archived` as booleans besides its other fields, and with `attachments`: the attachments its content contains, each once, in the order they first appear, as `{ "id", "name", "contentType", "size", "url" }`. A note of another user, or one that doesn't exist, gets 404 `not_found`. An icon is `null`, `{"type": "symbol", "name": "<symbol>"}` or `{"type": "image", "imageId": "<id>"}`. An unknown symbol, an image that isn't an upload of the same user, an unknown colour, a category that isn't one of the user's, or a `pinned` or `archived` that isn't a boolean gets 400 `invalid_note`. An invalid content document, or a `text` whose document would be larger than allowed, gets 400 `invalid_document`.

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

### Requirement: Autosave
The editor page SHALL save changes automatically 1 second after the last change, and immediately when the user leaves the page. It SHALL show "Saving…" / "Wird gespeichert…" while a save is running, "Saved" / "Gespeichert" after it succeeded, and "Not saved" / "Nicht gespeichert" with a "Retry" / "Erneut versuchen" button after it failed. While changes are unsaved or a save is running, closing or reloading the browser tab SHALL ask for confirmation. Every save SHALL send the version the editor's content is based on (its base). After a successful save, when changes were made meanwhile, the saved version becomes the base, with `baseSent: true` when the save was merged, and the editor keeps its content. When nothing is pending, the editor SHALL take over the saved note, and its version becomes the base (see "Taking over changes made elsewhere" in the `note-presence` capability). This lets the server merge changes made elsewhere into every save. When a save's `merge` is `"conflicts"`, the editor SHALL say at its top, until dismissed, "This note was also changed elsewhere. Where both changed the same part, both versions are kept." / "Diese Notiz wurde auch anderswo geändert. Wo beide denselben Teil geändert haben, sind beide Fassungen erhalten." When a save gets `version_conflict`, the editor SHALL stop saving, become read-only and say that the note was changed elsewhere, with a "Reload" / "Neu laden" button that loads the current note.

#### Scenario: Pause saves
- **WHEN** Ann types "eggs" and stops typing
- **THEN** about a second later the note is saved and the page shows "Saved"

#### Scenario: Server unavailable
- **WHEN** a save fails because the server can't be reached
- **THEN** the page shows "Not saved" and "Retry", and Ann's text stays in the editor

#### Scenario: Changed in another tab
- **WHEN** Ann has "Groceries" open in two tabs, adds "bread" at the end in the first and, before the second tab took it over, changes "eggs" to "6 eggs" in the second
- **THEN** the second tab keeps saving, the note contains "6 eggs" and "bread", and once nothing is pending the second tab shows both

#### Scenario: Same paragraph in two tabs
- **WHEN** Ann changes "Meet at 8" to "Meet at 9" in the first tab and, before the second tab took it over, to "Meet at 8:30" in the second
- **THEN** the second tab's save keeps both versions, and the editor says that both versions are kept

#### Scenario: Typing during a merged save
- **WHEN** a save of the second tab is merged with a change from the first tab while Ann keeps typing in the second
- **THEN** her new text stays in the editor, the next save is based on the merged version with `baseSent: true`, and nothing of either tab is lost

#### Scenario: Version no longer kept
- **WHEN** a save gets `version_conflict`
- **THEN** the editor stops saving, becomes read-only, says the note was changed elsewhere, and "Reload" shows the current note

### Requirement: Inline editing on cards
Activating the title or content of a card on `/notes` with a click, a tap, or Enter when the card has focus SHALL turn the card into an inline editor without leaving `/notes`. The inline editor SHALL show a title field with the placeholder "Title" / "Titel" and the content editor with its Markdown shortcuts, keyboard shortcuts and task checkboxes (see "Content editor" and "Task items in the editor" in the `note-document` capability) but without the toolbar, and SHALL focus the title field when the title was activated, and the end of the content otherwise. While editing, the card SHALL grow to show all of its content instead of fading out. Only one card SHALL be in inline editing at a time. Escape, activating another card, or moving the focus out of the card SHALL end inline editing and show the card again. Changes SHALL be saved as described in "Autosave": 1 second after the last change and immediately when inline editing ends or the page is left, with the save status shown on the card. Saves SHALL be based on the version the card showed when inline editing started, and SHALL be merged like saves of the editor page. When inline editing ends, the card SHALL show the saved note, including changes made elsewhere. When a save's `merge` is `"conflicts"`, a message SHALL say that both versions are kept. When a save gets `version_conflict`, inline editing SHALL end, the card SHALL show the current note, and a message SHALL say that the note was changed elsewhere.

Notes changed on `/notes`, whether by inline editing, a checkbox or the category badge, SHALL keep their place in the grid while the page stays open; the order by time of last change applies again the next time `/notes` is opened.

#### Scenario: Edit text in place
- **WHEN** Ann clicks the content of the card "Groceries", types "eggs" at the end and presses Escape
- **THEN** the browser still shows `/notes`, the card shows "eggs", and the saved note contains "eggs"

#### Scenario: Edit the title in place
- **WHEN** Ann clicks the content of an untitled card and types "Shopping" into the title field
- **THEN** after the autosave the note has the title "Shopping", and the card shows it once editing ends

#### Scenario: Markdown shortcut inline
- **WHEN** Ann edits a card inline and types `- [ ] bread` on an empty line
- **THEN** the line becomes an unchecked task item "bread"

#### Scenario: No toolbar
- **WHEN** Ann edits a card inline
- **THEN** the card shows no formatting toolbar, and Ctrl/Cmd+B still makes the selected text bold

#### Scenario: Card keeps its place
- **WHEN** "Groceries" is the third card and Ann edits it inline and ends editing
- **THEN** "Groceries" is still the third card, and after reopening `/notes` it is the first

#### Scenario: Changed elsewhere
- **WHEN** Ann edits the first paragraph of "Groceries" inline while another tab added "bread" at the end
- **THEN** the save is merged, and when inline editing ends the card shows her change and "bread"

#### Scenario: Version no longer kept
- **WHEN** a save of inline editing gets `version_conflict`
- **THEN** inline editing ends, the card shows the current note, and a message says the note was changed elsewhere
