# note-merge Specification

## Purpose
How a note saved from an earlier version is merged into the current one: the versions the server keeps as bases, the three-way merge of fields and content, and how conflicting changes are kept.

## Requirements
### Requirement: Kept note versions
The server SHALL keep earlier versions of every note as the base for merging. Whenever a note is changed, whatever made the change (web app, connected app, import), the version it replaces SHALL be kept with its title, icon, colour, category, content, pinned and archived flags, in the same transaction as the change. Of each note, only the 50 most recent earlier versions SHALL be kept; older ones are removed when a newer one is kept. When a save is merged (see "Saving from an earlier version"), the content the save sent SHALL be kept as well, for the version the save produced, and removed together with that version. Earlier versions SHALL be removed with their note. They are not shown in the app and not offered by the API.

#### Scenario: Version kept
- **WHEN** Ann changes the note "Groceries" at version 4
- **THEN** the note is at version 5, and version 4 is kept

#### Scenario: Only the last 50
- **WHEN** a note at version 60 is changed
- **THEN** versions 11 to 60 are kept, and version 10 and older are not

#### Scenario: Note deleted
- **WHEN** Ann deletes a note
- **THEN** none of its earlier versions are kept

#### Scenario: Change from a connected app
- **WHEN** MoeMemos ticks a task of a note at version 7
- **THEN** version 7 is kept

### Requirement: Saving from an earlier version
`PATCH /api/notes/{id}` SHALL treat its `version` as the version the change is based on (the base). When the base is the note's current version, the change SHALL be applied as before. When the base is an earlier version that is still kept, the server SHALL merge the change into the current note (see "Merging fields" and "Merging content"), save the result as one change of the note, and respond 200 with it. When the base is neither the current version nor kept, the server SHALL respond 409 with `version_conflict` and change nothing.

The body MAY contain `baseSent: true`. The base is then the content that this client sent in the save that produced `version`, as kept when that save was merged; when that save wasn't merged, or its sent content is no longer kept, the base is version `version` itself. This lets a client that kept typing while a save was merged send its next save without its own earlier changes showing up as conflicts.

The response SHALL contain `merge`: `null` when the base was the current version, `"clean"` when changes made since the base were merged without conflicts, and `"conflicts"` when at least one conflict was kept as described in "Keeping conflicting changes". `GET` responses and other note responses SHALL NOT contain `merge`.

#### Scenario: Current base
- **WHEN** a note has version 3 and a PATCH with `version: 3` changes its title
- **THEN** the server responds 200 with the changed note at version 4 and `merge` `null`

#### Scenario: Earlier base
- **WHEN** a note at version 5 was at version 3 with the paragraphs "eggs" and "milk", version 5 changed "milk" to "oat milk", and a PATCH with `version: 3` changes "eggs" to "6 eggs"
- **THEN** the server responds 200 with version 6, `merge` `"clean"`, and the paragraphs "6 eggs" and "oat milk"

#### Scenario: Typing on after a merged save
- **WHEN** a save based on version 3 changed "eggs" to "6 eggs" and was merged into version 6, and the next save, with `version: 6` and `baseSent: true`, changes "6 eggs" to "6 eggs, large"
- **THEN** the note has "6 eggs, large" once, keeps the changes of version 6 made elsewhere, and `merge` is `"clean"`

#### Scenario: Base no longer kept
- **WHEN** a note is at version 80 and a PATCH with `version: 12` arrives
- **THEN** the server responds 409 with `version_conflict`, and the note is unchanged

#### Scenario: Base from the future
- **WHEN** a note is at version 4 and a PATCH with `version: 9` arrives
- **THEN** the server responds 409 with `version_conflict`, and the note is unchanged

### Requirement: Merging fields
When merging, the fields title, icon, colour, category, pinned and archived that the PATCH contains SHALL be set to the sent values, and the fields it doesn't contain SHALL keep their current values. Validation of the sent values is the same as without a merge.

#### Scenario: Different fields
- **WHEN** Ann's first tab, based on version 3, sends a new title, and since version 3 her second tab changed the colour to `green`
- **THEN** the note has the new title and the colour `green`

#### Scenario: Same field
- **WHEN** a PATCH based on version 3 sends the title "Shopping", and since version 3 the title was changed to "Groceries 2"
- **THEN** the note has the title "Shopping"

### Requirement: Merging content
When merging a PATCH that contains `content`, the server SHALL merge three documents: the base content (from the kept version), the current content (theirs) and the sent content (mine). It SHALL compare the top-level blocks of mine and of theirs each with those of the base, treating two blocks as equal only when they are equal in every part, and then:
- take a block changed, added or removed on one side only as that side has it;
- take a change made the same way on both sides once;
- keep a block that was removed on one side and changed on the other, with the change;
- keep blocks that both sides added at the same place, theirs first;
- merge a block that both sides changed differently by list items, when it is a list on both sides and in the base, with the same style (see "Merging list items");
- otherwise keep both versions of the changed blocks (see "Keeping conflicting changes").

A PATCH without `content` SHALL leave the current content as it is. The merged content SHALL be validated and stored like any other content (see "Document validation" and "Stable task IDs" in the `note-document` capability, and "Attachment references" in the `note-attachments` capability); merged content that is larger than allowed gets 400 `invalid_document` and changes nothing.

#### Scenario: Paragraph added on each side
- **WHEN** since the base, theirs appended the paragraph "bread", and mine inserted the heading "Monday" at the top
- **THEN** the merged note starts with "Monday" and ends with "bread"

#### Scenario: Same change on both sides
- **WHEN** both theirs and mine changed "milk" to "oat milk"
- **THEN** the merged note contains "oat milk" once, and `merge` is `"clean"`

#### Scenario: Removed on one side, changed on the other
- **WHEN** theirs removed the paragraph "call plumber" and mine changed it to "call plumber at 9"
- **THEN** the merged note contains "call plumber at 9"

#### Scenario: Added at the same place
- **WHEN** theirs and mine each added a different paragraph after "eggs"
- **THEN** the merged note has, after "eggs", the paragraph of theirs and then the paragraph of mine, and `merge` is `"clean"`

#### Scenario: Merge with attachments
- **WHEN** theirs added the attachment block of `roses.jpg` and mine changed a paragraph
- **THEN** the merged note contains both, and refers to `roses.jpg`

### Requirement: Merging list items
When both sides changed the same list block differently, the server SHALL merge its items the way blocks are merged, matching task items by their ID and other items by being equal in every part. An item both sides changed SHALL be merged by its parts: the checked state, the inline content and the nested list each take the side that changed it; a nested list changed on both sides is merged by its items in the same way. When both sides changed the inline content of the same item differently, both versions of the item SHALL be kept, theirs first, without a marker; mine then gets a new task ID.

#### Scenario: Ticked and edited
- **WHEN** theirs checked the task "milk" and mine changed its text to "oat milk"
- **THEN** the merged note has the checked task "oat milk" with the ID of "milk"

#### Scenario: Different items of one list
- **WHEN** theirs checked "eggs" and mine added the task "bread" at the end of the same list
- **THEN** the merged list has "eggs" checked and ends with "bread", and `merge` is `"clean"`

#### Scenario: Same item changed differently
- **WHEN** theirs changed the task "milk" to "1 l milk" and mine changed it to "oat milk"
- **THEN** the list has "1 l milk" and then "oat milk", with different IDs, and `merge` is `"conflicts"`

#### Scenario: Ticked on both sides
- **WHEN** theirs and mine both checked "milk"
- **THEN** "milk" is checked once, and `merge` is `"clean"`

### Requirement: Keeping conflicting changes
When both sides changed the same blocks differently and they can't be merged by list items, the server SHALL keep theirs, followed by a paragraph in italics that marks the conflict, followed by mine. The marker's text SHALL be "Conflicting edit – both versions kept:" in English and "Widersprüchliche Änderung – beide Fassungen behalten:" in German, chosen by the request's `Accept-Language` header, English when it names neither. Task items in mine whose IDs are also in theirs SHALL get new IDs. The response's `merge` is then `"conflicts"`.

#### Scenario: Paragraph changed on both sides
- **WHEN** theirs changed "Meet at 8" to "Meet at 9" and mine changed it to "Meet at 8:30"
- **THEN** the merged note has "Meet at 9", then the marker paragraph, then "Meet at 8:30", and `merge` is `"conflicts"`

#### Scenario: German marker
- **WHEN** such a conflict is merged for a request with `Accept-Language: de-AT,de;q=0.9`
- **THEN** the marker reads "Widersprüchliche Änderung – beide Fassungen behalten:"

