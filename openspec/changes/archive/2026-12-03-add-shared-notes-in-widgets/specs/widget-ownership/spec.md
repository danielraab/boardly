# Spec Delta

## MODIFIED Requirements

### Requirement: Widgets show their owner's data
A content widget SHALL read the data of its owner, whoever views the dashboard, and its settings refer to its owner's data. The exception is a favourite explorer, link list or recent favourites widget on a folder shared with its owner: it reads the data of the folder's owner, limited to that folder, and is shown to others only as the `folder-sharing` capability describes. Likewise, a note shared with the widget's owner shows the data of the note's owner and is shown to others only as "Shared notes in widgets" in the `note-sharing` capability describes. Only the widget's owner sees the widget as its owner does, with its full settings and the data only an owner gets. Everyone else, including the dashboard's owner, sees it as a visitor does, by the rules of its kind.

#### Scenario: Editor's note widget
- **WHEN** Bob added a note widget for one of Bob's notes with "Show to other viewers" on to Ann's dashboard
- **THEN** Ann sees Bob's note in it, without its ID or version

#### Scenario: Dashboard owner sees an editor's hidden widget
- **WHEN** Bob's widget on Ann's dashboard has "Show to other viewers" off
- **THEN** Ann doesn't get its data or settings

#### Scenario: Widget on a shared folder
- **WHEN** Bob's link list shows Ann's folder "Recipes", which Ann shared with Bob
- **THEN** it shows the links in Ann's "Recipes"

#### Scenario: Widget on a shared note
- **WHEN** Bob's note widget shows Ann's "Groceries", which Ann shared with Bob
- **THEN** it shows Ann's current "Groceries"
