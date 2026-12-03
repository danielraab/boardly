## MODIFIED Requirements

### Requirement: Update memos
`PATCH /api/v1/memos/{id}` SHALL change the note of a memo in scope and respond 200 with the memo. With `updateMask`, a comma-separated list of field names in snake case, only the listed fields of the body are applied; without it, every field present in the body is applied. The fields are:

- `content`: the title and the content before the trailing location and trailing attachments, as in "Title from a leading heading". The note's trailing location and trailing attachments stay unless `location` or `attachments` is applied too. Content equal to the memo's current content leaves the note's title and content unchanged.
- `attachments`: the note's trailing attachments, replacing the current ones (see "Trailing attachments are the memo's attachments"); an empty list removes them. Removing an attachment from a note doesn't delete the file.
- `location`: the note's trailing location, replacing the current one (see "Trailing location is the memo's location"). `null`, or `location` listed in `updateMask` but missing from the body, removes it. A location equal to the current one changes nothing.
- `pinned`: the note's pinned flag.
- `state`: `ARCHIVED` archives the note, `NORMAL` unarchives it; other values respond 400.
- `visibility`, `update_time`, `create_time` and `display_time` are ignored.

The change SHALL be applied to the note's current version, so a change from MoeMemos always wins, and it counts as a change of the note (version and time of last change) when anything changed. A memo that doesn't exist or is outside the scope responds 404. An unknown attachment (see "Memo attachments") or an invalid location responds 400. A request that fails changes nothing.

#### Scenario: Tick off a task
- **WHEN** MoeMemos changes `- [ ] milk` to `- [x] milk` in a memo
- **THEN** the task "milk" is checked in Boardly, keeps its ID, and the note's version goes up by one

#### Scenario: Pin
- **WHEN** MoeMemos sends `{"pinned": true}` for a memo
- **THEN** the note is pinned and shown first on `/notes`

#### Scenario: Archive
- **WHEN** MoeMemos sends `{"state": "ARCHIVED"}` for a memo
- **THEN** the note is archived, and the next list with `state=NORMAL` doesn't contain it

#### Scenario: Open in the web editor
- **WHEN** Ann has a note open in the web editor and changes it in MoeMemos, then types in the web editor
- **THEN** MoeMemos' change is saved, and the web editor's next save is merged with it, so both changes are kept

#### Scenario: Attachment on update
- **WHEN** a memo has the content "Roses" and no attachments, and MoeMemos sends the same content with the attachments `roses.jpg`
- **THEN** the note ends with the attachment block of `roses.jpg`, and its version goes up by one

#### Scenario: Remove a photo
- **WHEN** a memo has the attachments `roses.jpg` and `plan.pdf`, and MoeMemos sends its content with the attachments `plan.pdf`
- **THEN** the note ends with the attachment block of `plan.pdf` only, and `roses.jpg` still exists

#### Scenario: Edit text only
- **WHEN** a memo has the attachment `roses.jpg`, and MoeMemos sends `{"content": "Roses are out"}` without `attachments`
- **THEN** the note's text is "Roses are out", and it still ends with `roses.jpg`

#### Scenario: Unchanged memo
- **WHEN** MoeMemos sends a memo's current content, attachments and location unchanged
- **THEN** the note's version and time of last change stay the same

#### Scenario: Inline attachment kept
- **WHEN** a note has an image block followed by a paragraph, and MoeMemos sends its content unchanged with an empty attachment list
- **THEN** the image block stays where it is

#### Scenario: Set a location
- **WHEN** a memo "Coffee" has no location, and MoeMemos sends `{"location": {"placeholder": "Café Central", "latitude": 48.2104, "longitude": 16.3655}}` with `updateMask=location`
- **THEN** the note gets the location "Café Central" after its text and before its trailing attachments, and its version goes up by one

#### Scenario: Remove the location
- **WHEN** a memo has a location, and MoeMemos sends `{}` with `updateMask=location`
- **THEN** the note's trailing location block is removed, and its other blocks stay

#### Scenario: Edit text keeps the location
- **WHEN** a memo has the location "Café Central", and MoeMemos sends `{"content": "Coffee with Ann"}` without `location`
- **THEN** the note's text is "Coffee with Ann", and it still has the location "Café Central" before its trailing attachments
