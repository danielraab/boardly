# Spec Delta

## MODIFIED Requirements

### Requirement: Notes API
The server SHALL offer these endpoints to the signed-in owner, and to people a note is shared with as far as their level allows (see the `note-sharing` capability), and respond 401 without a session:
- `GET /api/notes` lists all of the user's notes, archived ones included, with all their fields, ordered by time of last change, newest first, then by ID. With `include=shared`, it also lists the notes shared with the user, on their own or through a category, in the same order.
- `GET /api/notes/{id}` returns one note.
- `POST /api/notes` creates a note from `title`, `icon`, `color`, `categoryId`, `pinned`, `archived` and either `content` or `text` (all optional; a missing content is an empty document, and a missing flag is `false`) and responds 201 with the note. With the `categoryId` of a category of someone else that the user has the level `edit` on, the note is created in it as that category's owner's note, created by the user (see "Notes created by others" in the `category-sharing` capability); otherwise the note is the user's own. `text` is plain text that the server turns into the content (see "Content from plain text" in the note-document spec). A request with both `content` and `text`, or a `text` that isn't a string, gets 400 `invalid_request`.
- `PATCH /api/notes/{id}` changes the given fields of a note. The body SHALL contain the `version` the change is based on. A change based on the current version is applied as sent; a change based on an earlier, kept version is merged into the current note; otherwise the server responds 409 with `version_conflict` and changes nothing (see "Saving from an earlier version" in the `note-merge` capability). It responds 200 with the changed note and `merge`.
- `DELETE /api/notes/{id}` deletes the note and responds 204. Its attachments are not deleted (see "Attachment references" in the `note-attachments` capability).

A note is returned with `pinned` and `archived` as booleans besides its other fields, and with `attachments`: the attachments its content contains, each once, in the order they first appear, as `{ "id", "name", "contentType", "size", "url" }`. Every note SHALL carry `owner` (`id`, `slug`, `name`), `level` (`owner`, `edit` or `read`, the user's level on it) and `shared`, which is `true` for the owner's own note that has at least one share of its own or through a category, and always `false` for others. A note created by someone other than its owner carries `createdBy` (`id`, `slug`, `name`); otherwise `createdBy` is left out. For people a note is shared with, `categoryId` and `categoryTitle` follow "Category of a shared note" in the `note-sharing` capability, and `pinned` and `archived` are their own flags (see "Own pinned and archived flags" in the `note-sharing` capability); for the owner, `categoryTitle` is `null`. A note of another user that isn't shared with the user, or one that doesn't exist, gets 404 `not_found`. An icon is `null`, `{"type": "symbol", "name": "<symbol>"}` or `{"type": "image", "imageId": "<id>"}`. An unknown symbol, an image that isn't an upload of the same user, an unknown colour, a category that isn't one of the user's or one they may use as the `category-sharing` capability describes, or a `pinned` or `archived` that isn't a boolean gets 400 `invalid_note`. An invalid content document, or a `text` whose document would be larger than allowed, gets 400 `invalid_document`.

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

#### Scenario: Create in a shared category
- **WHEN** Ann shared "Errands" with Bob at the level `edit`, and Bob sends `POST /api/notes` with its `categoryId` and the title "Hardware"
- **THEN** the server responds 201 with the note, `owner` Ann, `level` `edit` and `createdBy` Bob

#### Scenario: Notes of a shared category on request
- **WHEN** Ann shared "Errands", which holds "Groceries", with Bob, and Bob sends `GET /api/notes?include=shared`
- **THEN** the list contains "Groceries" with the `categoryId` of "Errands"

### Requirement: Create notes
"New note" SHALL open `/notes/new`, an empty editor page whose note doesn't exist yet. The note SHALL be created on the server only when its title, content, icon, colour, category, pinned flag or archived flag is first changed; the address then changes to `/notes/<id>` without adding a history entry. Leaving `/notes/new` without a change SHALL NOT create a note. When one of the user's own categories, or a shared category they have the level `edit` on, is chosen in the side panel, the new note SHALL start with that category; a shared category with the level `read`, "All notes", "Uncategorized", "Archived", "Shared with me" and the entries of its owners start without one, and a new note is never archived. A new note is the user's own unless it starts in a shared category, where it is the category owner's.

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

#### Scenario: New note from a read-only shared category
- **WHEN** Bob has the level `read` on Ann's "Errands", has chosen it in the side panel, activates "New note" and types "milk"
- **THEN** the new note is Bob's own and has no category
