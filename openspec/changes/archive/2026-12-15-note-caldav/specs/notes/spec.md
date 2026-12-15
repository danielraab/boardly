## ADDED Requirements

### Requirement: Calendar data of notes
Every note SHALL have a UID and a resource name for CalDAV (see "Note UIDs and resource names" in the `caldav-notes` capability), and can hold calendar data stored as received from a client (see "Note properties kept as received" there). Changes in Boardly SHALL keep the UID, the resource name and the stored calendar data. The notes API doesn't return or accept them.

#### Scenario: Edited on the web
- **WHEN** jtx Board created "Standup" with the UID `abc` and `CATEGORIES:meeting`, and Ann edits its content on the web
- **THEN** "Standup" keeps the UID `abc`, and its VJOURNAL still has `CATEGORIES:meeting`

### Requirement: Journal start of notes
A note SHALL have an optional journal start: a date with an optional time and time zone, in the shape of a todo's due date. It is set only through CalDAV (see "Journal start over CalDAV" in the `caldav-notes` capability). The web app doesn't show it, and the notes API doesn't return or accept it. Changes in Boardly SHALL keep it.

#### Scenario: Journal kept
- **WHEN** a note has the journal start 2026-12-15 and Ann pins it and edits its title on the web
- **THEN** its journal start is still 2026-12-15

#### Scenario: Note from the web
- **WHEN** Ann creates a note on the web
- **THEN** it has no journal start
