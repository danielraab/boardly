# Spec Delta

## MODIFIED Requirements

### Requirement: Uploading attachments
`POST /api/attachments?name=<file name>` SHALL accept one file from a signed-in user, sent as the
raw request body, and respond 201 with the attachment (see "Attachments API"). The attachment belongs to the user. With `noteId=<id>` of a note shared with the user at the level `edit`, it SHALL belong to the note's owner instead, so it can be added to that note (see "Attachments added to shared notes" in the `note-sharing` capability); a `noteId` of the user's own note changes nothing, and any other `noteId` gets 404 `not_found`. The name SHALL be
1 to 255 characters after trimming and SHALL NOT contain `/`, `\` or control characters; otherwise
the server responds 400 `invalid_attachment_name`. An empty file, or one whose type is unknown or
not allowed, gets 400 `unsupported_attachment_type`. A file larger than the configured maximum gets
413 `attachment_too_large`, and the server stops reading it at that size. A request without a
session gets 401.

#### Scenario: Upload a PDF
- **WHEN** Ann uploads the 300 KB file `report.pdf`
- **THEN** the server responds 201 with an attachment named `report.pdf` of type `application/pdf` and size 300 KB, not marked and not kept

#### Scenario: Too large
- **WHEN** the maximum is 5 MB and Ann uploads a 6 MB JPEG
- **THEN** the server responds 413 with `attachment_too_large` and stores nothing

#### Scenario: Not allowed
- **WHEN** the allowed types are the default and Ann uploads `notes.zip`
- **THEN** the server responds 400 with `unsupported_attachment_type`

#### Scenario: Path in the name
- **WHEN** Ann uploads a file with the name `../etc/passwd`
- **THEN** the server responds 400 with `invalid_attachment_name`

#### Scenario: Upload for a shared note
- **WHEN** Ann shared "Groceries" with Bob at the level `edit`, and Bob uploads `receipt.jpg` with the `noteId` of "Groceries"
- **THEN** the server responds 201, and the attachment belongs to Ann

#### Scenario: Upload for a note only readable
- **WHEN** Bob has the level `read` on "Groceries" and uploads a file with its `noteId`
- **THEN** the server responds 404 with `not_found` and stores nothing
