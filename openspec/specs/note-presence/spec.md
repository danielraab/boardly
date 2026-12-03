# note-presence Specification

## Purpose
How note editors report that a note is open, show that it is open elsewhere, and take over changes made elsewhere while nothing is pending.

## Requirements
### Requirement: Presence API
The server SHALL offer these endpoints to the signed-in owner of a note, and respond 401 without a session:
- `POST /api/notes/{id}/presence` with `{"clientId": "<id>"}` records that the editor with this client ID has the note open, and responds 200 with `{"version": <current version of the note>, "others": [{"name": "<display name>"}, ...]}`. `others` lists every other client ID recorded for the note within the last 30 seconds, once each, in the order they were first recorded.
- `DELETE /api/notes/{id}/presence/{clientId}` removes the record of this client ID and responds 204.

A client ID SHALL be 1 to 64 letters, digits, `-` or `_`; another value gets 400 `invalid_request`. A note of another user, or one that doesn't exist, gets 404 `not_found`. A record not renewed within 30 seconds SHALL no longer be listed. Records are kept only in the server's memory and are lost on restart. Recording presence SHALL NOT change the note.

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
- **WHEN** Bob sends presence for one of Ann's notes
- **THEN** the server responds 404 with `not_found`

### Requirement: Presence in the editor
The editor page and the note editor modal of dashboards SHALL send presence when they open the note and every 15 seconds while the browser tab is visible, with a client ID chosen at random when the editor opens, and SHALL remove it when they close or the note is left. While the tab is hidden, they SHALL send no presence. When the last response lists others, the toolbar row SHALL show "Also open elsewhere" / "Auch anderswo geöffnet" before the save status, with an icon, and with a tooltip listing the names. Inline editing on cards SHALL NOT send presence.

#### Scenario: Hint shown
- **WHEN** Ann opens "Groceries" in two tabs
- **THEN** within 15 seconds both editors show "Also open elsewhere"

#### Scenario: Hint gone
- **WHEN** Ann closes one of the two tabs
- **THEN** within 15 seconds the other editor no longer shows the hint

#### Scenario: Hidden tab
- **WHEN** Ann's second tab with the note has been in the background for 45 seconds
- **THEN** the first tab's editor doesn't show the hint

### Requirement: Taking over changes made elsewhere
When a presence response, or a save, shows that the note has a newer version than the editor's content is based on, and the editor has no unsaved changes and no save running, the editor SHALL load the note and show its current state. The cursor and selection SHALL stay where they were when the block that contains them is unchanged, and otherwise move to the end of the block at the same position, or to the end of the content.

#### Scenario: Change from the other tab
- **WHEN** Ann types "bread" into "Groceries" in her first tab and waits, while her second tab shows the note without changes
- **THEN** within about 15 seconds the second tab shows "bread"

#### Scenario: Cursor kept
- **WHEN** the second tab's cursor is in the paragraph "eggs" and the first tab added "bread" at the end
- **THEN** after taking over, the cursor is still in "eggs" at the same place

#### Scenario: Unsaved changes
- **WHEN** the second tab has unsaved changes when a newer version shows up
- **THEN** it doesn't load the note, and its next save is merged (see "Saving from an earlier version" in the `note-merge` capability)

