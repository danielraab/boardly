# Spec Delta

## MODIFIED Requirements

### Requirement: Shared notes outside the notes page
Note widgets, note lists, recent notes widgets and selected notes widgets SHALL also offer and show notes shared with the widget's owner, on their own or through a category, as "Shared notes in widgets" describes. `GET /api/notes` without `include=shared` SHALL keep listing only the user's own notes.

#### Scenario: Widget settings
- **WHEN** Ann shared "Groceries" with Bob and Bob opens the settings of a note widget
- **THEN** "Groceries" is offered, with a share icon and Ann's name

## ADDED Requirements

### Requirement: Shared notes in widgets
A widget SHALL show a note shared with its owner with the data of the note's owner, the widget owner's level on it and the widget owner's own pinned and archived flags. Its row, or the note widget's header, SHALL show a share icon with the tooltip "Shared by <name>" / "Geteilt von <name>", naming the note's owner, or their slug when they have no name. For a note in a category the widget owner has access to, the category line shows the category with the path from the topmost category shared with them; otherwise only the category's title.

For the widget's owner, actions follow their level: ticking a task in a note widget needs `edit`, and opening a note opens the editor modal in the shared mode of `/notes/<id>` (see "Shared note in the editor"). When the widget owner no longer has access to a note a widget refers to, the widget treats the note as it treats a deleted note, with "This note is no longer available" / "Diese Notiz ist nicht mehr verfügbar" instead of "This note no longer exists"; a note list on a category they no longer have access to shows "This category is no longer available" / "Diese Kategorie ist nicht mehr verfügbar".

Anyone other than the widget's owner SHALL get a shared note in a widget only when "Show to other viewers" is on and they have their own access to the note: they own it or have at least the level `read` on it. A note widget or note list on a shared note or category is left out entirely for viewers without that access. In a note list on "All notes", a recent notes widget and selected notes, each shared note without that access is left out of the viewer's rows, after the number of notes was applied, while the widget owner's own notes stay as before. Signed-out visitors and public visitors never get shared notes. People who can edit the layout and get no rows of a widget see the placeholder of the `widget-ownership` capability.

Saving a layout with a note ID or category ID of someone else requires that the widget's owner has at least the level `read` on it at that time; otherwise the layout is rejected with 400 and `invalid_layout`. IDs that the stored widget already had aren't checked again. Next to "Show to other viewers", the settings dialog of a widget that shows or may show shared notes SHALL say "Shared notes are shown only to people who also have access to them." / "Geteilte Notizen sehen nur Personen, die auch Zugriff darauf haben."

#### Scenario: Shared note in a note widget
- **WHEN** Ann shared "Groceries" with Bob at the level `edit`, and Bob adds a note widget for it
- **THEN** the widget shows "Groceries" with the share icon "Shared by Ann", and Bob can tick its tasks

#### Scenario: Read level in a note widget
- **WHEN** Bob has the level `read` on "Groceries" and clicks a task in his widget
- **THEN** the task doesn't change, and "Open note" opens the editor in its read-only shared mode

#### Scenario: Recent notes with shared notes
- **WHEN** Ann created "Hardware" yesterday in "Errands", which she shared with Bob, and Bob's recent notes widget sorts by "Added"
- **THEN** "Hardware" is among Bob's rows with the share icon

#### Scenario: Viewer without access
- **WHEN** Bob's dashboard "Home" is shared with Carol and Dave, Bob's recent notes widget with "Show to other viewers" on shows Bob's "Plan" and Ann's "Groceries", and Ann shared "Groceries" with Carol but not with Dave
- **THEN** Carol sees "Plan" and "Groceries", and Dave sees "Plan" only, with no trace of "Groceries"

#### Scenario: Public dashboard
- **WHEN** Bob's dashboard "Home" with that widget is public and a signed-out visitor opens it
- **THEN** the visitor sees "Plan" only

#### Scenario: Note list on a shared category
- **WHEN** Bob's note list shows Ann's shared "Errands" with "Include subcategories" on
- **THEN** it shows the notes of "Errands" and its subcategories, with Bob's own flags

#### Scenario: Access removed
- **WHEN** Ann removes the share of "Groceries" with Bob, and Bob has a note widget for it
- **THEN** the widget shows "This note is no longer available" to Bob, and others don't get it

#### Scenario: Save a note that isn't shared
- **WHEN** a layout is saved with a note widget for a note of Ann that isn't shared with the widget's owner
- **THEN** the server responds 400 with `invalid_layout`
