# caldav-notes Specification

## Purpose

Serves Boardly's notes as VJOURNAL resources in the CalDAV server, so that journal and note apps such as jtx Board can read and edit them alongside the todos.

## Requirements

### Requirement: Note collections
For a `caldav` token with a note scope other than `none`, the calendar home SHALL contain a note collection for each category in the scope at `/dav/calendars/<userId>/<categoryId>/`, and, for the scope `all`, the collection "Notes" at `/dav/calendars/<userId>/notes/` for the user's own notes without a category. Note collections are calendar collections whose `CALDAV:supported-calendar-component-set` holds only `VJOURNAL`.

#### Scenario: Categories as collections
- **WHEN** Ann's token has the note scope `all` and she has the categories "Home" and "Work"
- **THEN** her calendar home lists the note collections "Home", "Work" and "Notes" besides her project collections

#### Scenario: Root category
- **WHEN** Ann's token has the root category "Home"
- **THEN** her calendar home lists "Home" and its subcategories, and neither "Work" nor "Notes"

#### Scenario: No note scope
- **WHEN** Ann's token has the note scope `none`
- **THEN** her calendar home lists no note collections

#### Scenario: Only journals
- **WHEN** a client asks a note collection for `supported-calendar-component-set`
- **THEN** the answer contains only `VJOURNAL`

### Requirement: Note collection names and properties
A category's collection SHALL be named by the titles of the category and its ancestors within the scope, joined with " / ", from the top. "Notes" is named "Notes". Note collections SHALL answer the same properties as project collections (see "Collections" in `caldav-api`), with `ICAL:calendar-color` from the category's colour and `ICAL:calendar-order` after the project collections, in a depth-first walk of the category tree.

#### Scenario: Nested category
- **WHEN** Ann has the category "Home" with the subcategory "Garden"
- **THEN** her calendar home lists the note collections "Home" and "Home / Garden"

#### Scenario: Category colour
- **WHEN** the category "Home" has the colour `green`
- **THEN** its collection's `calendar-color` is the hex value of `green`

### Requirement: Shared note collections
With `includeShared`, the calendar home SHALL also contain a collection for every category shared with the user and its subcategories, named by its path from the topmost category shared with the user, followed by " (<owner's name or slug>)". With `includeShared`, it SHALL also contain "Shared notes" at `/dav/calendars/<userId>/shared-notes/`. That collection holds the notes shared with the user one by one whose category the user has no access to.

#### Scenario: Shared category
- **WHEN** Ann shared the category "Errands" with Bob, and Bob's token has a note scope and includes shared items
- **THEN** Bob's calendar home lists a note collection "Errands (Ann)"

#### Scenario: Single shared note
- **WHEN** Ann shared only the note "Groceries" with Bob
- **THEN** "Groceries" is in Bob's "Shared notes", and not in any category collection of his

#### Scenario: Note in a shared category
- **WHEN** Ann shared the category "Errands" and also the note "Groceries" in it with Bob
- **THEN** "Groceries" is in "Errands (Ann)" and not in "Shared notes"

#### Scenario: Shared items off
- **WHEN** Bob's token doesn't include shared items
- **THEN** his calendar home has neither "Errands (Ann)" nor "Shared notes"

### Requirement: Resource names in Shared notes
Each note in "Shared notes" SHALL be served at `<note id>.ics`, whatever its resource name elsewhere, because notes of different owners may share a resource name.

#### Scenario: Same name from two owners
- **WHEN** Ann and Carl each shared a note with the resource name `standup.ics` with Bob
- **THEN** Bob's "Shared notes" holds both, each at its note ID with `.ics`

### Requirement: Notes in a collection
A note collection SHALL hold the notes of its category that the user can see, not those of its subcategories, and leave out every note that is archived for the user. "Notes" holds the user's own notes without a category that aren't archived. Each note is a resource at `<collection>/<resource name>` and is returned as one VJOURNAL in a VCALENDAR.

#### Scenario: Archived note
- **WHEN** Ann archives "Old ideas" in "Home"
- **THEN** "Home" no longer contains "Old ideas", and a GET of its resource answers 404

#### Scenario: Archived only for the viewer
- **WHEN** Bob archives "Groceries" in Ann's shared category "Errands"
- **THEN** Bob's "Errands (Ann)" no longer contains "Groceries", and Ann's "Errands" still does

#### Scenario: Unarchived
- **WHEN** Ann unarchives "Old ideas"
- **THEN** "Home" contains "Old ideas" again, under its old resource name

### Requirement: Mapped note properties
The VJOURNAL SHALL be mapped to the note as follows, on `PUT` and on `GET`:
- `SUMMARY` is the title. A missing or empty `SUMMARY` means no title, and line breaks become spaces.
- `DESCRIPTION` is the content (see "Note content over CalDAV").
- `COLOR` is the note colour.
- `X-BOARDLY-PINNED` (`TRUE` or `FALSE`) is the viewer's pinned flag. A missing `X-BOARDLY-PINNED` leaves the flag unchanged.
- `CREATED`, `DTSTAMP`, `LAST-MODIFIED` and `SEQUENCE` are generated.

#### Scenario: Untitled note
- **WHEN** a client sends a VJOURNAL without `SUMMARY` and with the description "call the plumber"
- **THEN** the note has no title and the content "call the plumber"

#### Scenario: Title too long
- **WHEN** a client sends a VJOURNAL whose `SUMMARY` has 201 characters
- **THEN** the server responds 403 with `CALDAV:valid-calendar-object-resource`, and nothing is stored

#### Scenario: Pinned in a client
- **WHEN** a client sends "Groceries" with `X-BOARDLY-PINNED:TRUE`
- **THEN** "Groceries" is pinned for the user, and its version is unchanged if nothing else changed

### Requirement: Note colour over CalDAV
Boardly SHALL write `COLOR` as the CSS colour name of the note colour, and read any CSS colour name or hex value as the closest note colour, as `MKCALENDAR` does for `calendar-color`. A missing `COLOR` means no colour. A value that is no colour SHALL be ignored, and the note keeps its colour.

#### Scenario: Colour from Boardly
- **WHEN** the note "Groceries" has the colour `teal`
- **THEN** its VJOURNAL has `COLOR:teal`

#### Scenario: Colour from a client
- **WHEN** a client sends `COLOR:#ff0000`
- **THEN** the note's colour is `red`

### Requirement: Note content over CalDAV
`DESCRIPTION` SHALL be the content as Markdown (see "Content as Markdown" in `note-document`), without the trailing location. A `DESCRIPTION` from a client is read as in "Content replaced from Markdown", so task items keep their IDs. A missing `DESCRIPTION` is an empty content. A content larger than a note may have is rejected with `CALDAV:max-resource-size`.

#### Scenario: Task list from jtx Board
- **WHEN** a client sends the description `- [ ] milk\n- [x] bread` for "Groceries", whose task "milk" exists
- **THEN** "milk" keeps its ID, and "bread" is checked

#### Scenario: Attachment link
- **WHEN** the note "Trip" contains the image `map.png`
- **THEN** its `DESCRIPTION` contains `![map.png](<BOARDLY_BASE_URL>/api/attachments/<id>/map.png)`, and sending it back keeps the attachment block

### Requirement: Location over CalDAV
A note's trailing location (as in "Trailing location is the memo's location" in `memos-api`) SHALL be written as `GEO:<lat>;<lng>`, and its label as `LOCATION`. On `PUT`, `GEO` SHALL become the trailing location, with `LOCATION` as its label. A `GEO` outside -90 to 90 and -180 to 180 is rejected with `CALDAV:valid-calendar-object-resource`. Without `GEO`, the note has no trailing location, and a `LOCATION` alone is kept as received.

#### Scenario: Location in jtx Board
- **WHEN** the note "Trip" ends with the location "Stephansplatz" at 48.208176, 16.373819
- **THEN** its VJOURNAL has `GEO:48.208176;16.373819` and `LOCATION:Stephansplatz`, and the location isn't in its `DESCRIPTION`

#### Scenario: Location set in a client
- **WHEN** a client sends "Trip" with `GEO:48.2;16.37` and no `LOCATION`
- **THEN** the note ends with a location without a label at 48.2, 16.37

#### Scenario: Location removed in a client
- **WHEN** a client sends "Trip" without `GEO`
- **THEN** the note has no trailing location

### Requirement: Journal start over CalDAV
A VJOURNAL's `DTSTART` SHALL be the note's journal start, read and written with the rules of "Due date over CalDAV" in `caldav-api`: a date, a time with an IANA zone, a UTC time or a floating time. A missing `DTSTART` means no journal start. A note created in Boardly has none, and changes in Boardly keep it.

#### Scenario: Journal from jtx Board
- **WHEN** jtx Board sends a journal with `DTSTART;VALUE=DATE:20261215`
- **THEN** the note has the journal start 2026-12-15, and the client gets the same `DTSTART` back

#### Scenario: Edited on the web
- **WHEN** Ann edits that note's content on the web
- **THEN** its VJOURNAL still has `DTSTART;VALUE=DATE:20261215`

### Requirement: Note properties kept as received
Every property of the VJOURNAL that isn't mapped, and every other component of its VCALENDAR, SHALL be stored as received and written back unchanged, as "Properties kept as received" in `caldav-api` describes for todos. This includes `CATEGORIES`, `RELATED-TO`, `ATTACH`, `STATUS`, `CLASS` and X- properties. `ATTACH` doesn't add attachments to the note.

#### Scenario: Categories from jtx Board
- **WHEN** a client sends a note with `CATEGORIES:meeting,work`
- **THEN** the note's category is unchanged, and the client gets `CATEGORIES:meeting,work` back

#### Scenario: Attachment from a client
- **WHEN** a client sends a note with an inline `ATTACH`
- **THEN** the note gets no attachment, and the client gets the `ATTACH` back

### Requirement: Writing notes
`PUT` of a VCALENDAR with one VJOURNAL SHALL create or replace a note, with the conditional headers, ETags, UID and size rules of "Writing todos" in `caldav-api`. A body with a VTODO or VEVENT, or with several VJOURNAL UIDs, SHALL be rejected with `CALDAV:supported-calendar-component` or `CALDAV:valid-calendar-object-resource`. A write is a change of the note like a change on the web.

#### Scenario: New note from jtx Board
- **WHEN** jtx Board sends `PUT` of a new resource with a VJOURNAL "Standup" into "Work"
- **THEN** the server responds 201, and "Work" holds the note "Standup"

#### Scenario: Stale edit
- **WHEN** Ann edited "Groceries" on the web after the client fetched it, and the client sends `PUT` with its old `ETag` in `If-Match`
- **THEN** the server responds 412, and "Groceries" keeps Ann's edit

#### Scenario: Todo in a note collection
- **WHEN** a client sends a VTODO to a note collection
- **THEN** the server responds 403 with `CALDAV:supported-calendar-component`

### Requirement: Note UIDs and resource names
Every note SHALL have a UID (1 to 255 characters), unique among the notes of its owner, and a resource name (1 to 255 characters). A note created in Boardly gets its ID as UID and `<id>.ics` as resource name. A note created through CalDAV keeps the client's UID and resource name. A new resource whose UID belongs to a note of the owner that the user can't see in that collection SHALL be rejected with `CALDAV:no-uid-conflict`.

#### Scenario: Note made on the web
- **WHEN** Ann creates "Groceries" on the web
- **THEN** its UID is its ID, and its resource name is `<id>.ics`

#### Scenario: UID of an archived note
- **WHEN** a client sends `PUT` of a new resource with the UID of Ann's archived note "Old ideas"
- **THEN** the server responds 403 with `CALDAV:no-uid-conflict`, and "Old ideas" is unchanged

### Requirement: Notes created in shared categories
A note created through CalDAV in a category shared with the user at the level `edit` SHALL belong to the category's owner and be recorded as created by the user, as on the web (see "Notes created by others" in `category-sharing`).

#### Scenario: Bob adds a note
- **WHEN** Bob sends a new VJOURNAL "Hardware" to "Errands (Ann)", which Ann shared with him at the level `edit`
- **THEN** "Hardware" belongs to Ann, is in "Errands", and is recorded as created by Bob

### Requirement: Moving notes over CalDAV
`PUT` of a known UID into another note collection, and WebDAV `MOVE` between note collections, SHALL move the note: it keeps its ID and gets the category of the target collection, or no category for "Notes". A move SHALL need the right to change the note's category on the web, and the target must be a category of the note's owner. Otherwise it is rejected with 403 and `DAV:need-privileges`.

#### Scenario: Move in jtx Board
- **WHEN** jtx Board moves "Groceries" from "Home" to "Errands", both Ann's categories
- **THEN** "Groceries" keeps its ID and is in "Errands"

#### Scenario: Out of a category
- **WHEN** a client moves "Groceries" from "Home" to "Notes"
- **THEN** "Groceries" has no category

#### Scenario: Shared note
- **WHEN** Bob's client moves "Groceries" out of "Shared notes"
- **THEN** the server responds 403 with `DAV:need-privileges`, and the note is unchanged

### Requirement: Deleting notes over CalDAV
`DELETE` of a note resource SHALL delete the note, with the rights it needs on the web: the owner, or someone with the level `edit` on its category. Otherwise it SHALL be rejected with 403 and `DAV:need-privileges`.

#### Scenario: Delete in jtx Board
- **WHEN** Ann deletes "Old ideas" in jtx Board
- **THEN** the note is deleted in Boardly

#### Scenario: Single shared note
- **WHEN** Bob's client deletes "Groceries" in "Shared notes"
- **THEN** the server responds 403 with `DAV:need-privileges`, and the note still exists

### Requirement: Read-only notes
A category collection shared at the level `read` SHALL answer `DAV:current-user-privilege-set` with `DAV:read` only, and every write into it with 403 and `DAV:need-privileges`. "Shared notes" SHALL allow no new resources. Each of its notes SHALL answer its own privilege set, and a `PUT` to a note shared at the level `read` is rejected with `DAV:need-privileges`.

#### Scenario: Read share
- **WHEN** Ann shared "Errands" with Bob at the level `read`
- **THEN** DAVx⁵ shows "Errands (Ann)" as read-only, and a `PUT` into it answers 403

#### Scenario: Edit share of a single note
- **WHEN** Ann shared "Groceries" with Bob at the level `edit`, and Bob changes its title in jtx Board
- **THEN** the title changes in Boardly

### Requirement: Sync of note collections
Every change that affects what a note collection returns for the user SHALL change its `CS:getctag` and `DAV:sync-token`, by any means. This includes a note added, changed, moved, deleted, archived or unarchived for the user, the user's own pinned flag, and a change of the category's title, colour or place. `sync-collection` SHALL report it as for todo collections.

#### Scenario: Archived on the web
- **WHEN** Ann archives "Old ideas" on the web and a client syncs "Home" with its last token
- **THEN** the report lists the resource of "Old ideas" with status 404

#### Scenario: Pinned by a viewer
- **WHEN** Bob pins "Groceries" in "Errands (Ann)" on the web
- **THEN** a sync of Bob's "Errands (Ann)" lists "Groceries" as changed, and a sync of Ann's "Errands" doesn't

#### Scenario: Category deleted
- **WHEN** Ann deletes the category "Home", whose notes then have no category
- **THEN** her "Home" collection is gone, and a sync of "Notes" lists those notes as added

### Requirement: Creating categories from a client
`MKCALENDAR` in the calendar home whose `supported-calendar-component-set` has `VJOURNAL` and not `VTODO` SHALL create a category of the user: at the top level for the note scope `all`, or as a subcategory of the token's root category. Its title is the `displayname`, or the last path segment, and its colour the closest note colour. A token with the note scope `none` SHALL get 403 and `DAV:need-privileges`.

#### Scenario: New collection in DAVx⁵
- **WHEN** Ann creates a journal collection "Diary" in DAVx⁵ with a token of the note scope `all`
- **THEN** the top-level category "Diary" exists, and the client finds it in the calendar home

#### Scenario: No note scope
- **WHEN** a client creates a journal collection with a token of the note scope `none`
- **THEN** the server responds 403 with `DAV:need-privileges`, and no category is created
