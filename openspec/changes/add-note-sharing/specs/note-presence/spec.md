# Spec Delta

## MODIFIED Requirements

### Requirement: Presence API
The server SHALL offer these endpoints to the signed-in owner of a note and to everyone the note is shared with, at either level, and respond 401 without a session:
- `POST /api/notes/{id}/presence` with `{"clientId": "<id>"}` records that the editor with this client ID has the note open, and responds 200 with `{"version": <current version of the note>, "others": [{"name": "<display name>"}, ...]}`. `others` lists every other client ID recorded for the note within the last 30 seconds, by any of these people, once each, in the order they were first recorded, each with the display name of the person whose editor it is.
- `DELETE /api/notes/{id}/presence/{clientId}` removes the record of this client ID and responds 204.

A client ID SHALL be 1 to 64 letters, digits, `-` or `_`; another value gets 400 `invalid_request`. A note of another user that isn't shared with the user, or one that doesn't exist, gets 404 `not_found`. A record not renewed within 30 seconds SHALL no longer be listed. Records are kept only in the server's memory and are lost on restart. Recording presence SHALL NOT change the note.

#### Scenario: Open in two tabs
- **WHEN** Ann's first tab sends presence with client ID `a` and her second tab with `b` for "Groceries"
- **THEN** the second tab's response lists one entry with Ann's display name, and the first tab's next response lists one as well

#### Scenario: Alone
- **WHEN** only one tab sends presence for a note
- **THEN** `others` is empty

#### Scenario: Tab closed
- **WHEN** the second tab sent its last presence 31 seconds ago
- **THEN** the first tab's response has an empty `others`

#### Scenario: Left the editor
- **WHEN** the second tab sends `DELETE /api/notes/{id}/presence/b`
- **THEN** the first tab's next response has an empty `others`

#### Scenario: Version in the answer
- **WHEN** a note is at version 7 and presence is sent for it
- **THEN** the response has `version` 7, and the note is still at version 7

#### Scenario: Other user's note
- **WHEN** Bob sends presence for one of Ann's notes that isn't shared with him
- **THEN** the server responds 404 with `not_found`

#### Scenario: Shared note open twice
- **WHEN** Ann shared "Groceries" with Bob at the level `read`, Ann's editor sends presence with client ID `a` and Bob's with `b`
- **THEN** Ann's next response lists one entry with Bob's display name, and Bob's lists one with Ann's
