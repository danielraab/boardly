# widget-ownership Specification

## Purpose
Decides who owns a content widget on a dashboard, whose data it shows, who may change or use it, and what editors, viewers and public visitors get of widgets that belong to someone other than the dashboard's owner.

## Requirements

### Requirement: Widget owner
Every content widget SHALL have an owner: the user who added it. Widgets that existed before this capability belong to the dashboard's owner, and so do imported widgets. A widget's owner never changes. Sections belong to the dashboard's owner. In the widget kinds' capabilities, "the owner" of a widget means this owner.

#### Scenario: Added by an editor
- **WHEN** Bob, who can edit Ann's dashboard "Work", adds a note widget and saves
- **THEN** the widget belongs to Bob

#### Scenario: Existing widgets
- **WHEN** Ann's dashboard had widgets before the upgrade
- **THEN** they all belong to Ann

### Requirement: Widgets show their owner's data
A content widget SHALL read the data of its owner, whoever views the dashboard, and its settings refer to its owner's data. The exception is a favourite explorer, link list or recent favourites widget on a folder shared with its owner: it reads the data of the folder's owner, limited to that folder, and is shown to others only as the `folder-sharing` capability describes. Likewise, a note shared with the widget's owner shows the data of the note's owner and is shown to others only as "Shared notes in widgets" in the `note-sharing` capability describes. Likewise, a todo list widget on a todo project shared with its owner shows the todos of the project's owner, limited to what the share covers, and is shown to others only as "Todo list on public dashboards" in the `todo-widget` capability describes. Only the widget's owner sees the widget as its owner does, with its full settings and the data only an owner gets. Everyone else, including the dashboard's owner, sees it as a visitor does, by the rules of its kind.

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

#### Scenario: Widget on a shared project
- **WHEN** Bob's todo list shows Ann's project "Home", which Ann shared with him
- **THEN** it shows the open todos of Ann's "Home"

### Requirement: Only the owner changes or uses a widget
Only a widget's owner SHALL be able to change its settings, and only they get the actions on its data, such as ticking a task in a note, ticking off a todo, opening a note, showing a favourite's details or flagging a feed item. This applies to the dashboard's owner too. Anyone who can edit the layout can move a widget and change its width.

#### Scenario: Dashboard owner can't change an editor's widget
- **WHEN** Ann opens the settings of Bob's widget on her dashboard in edit mode
- **THEN** the dialog shows the width and says the widget belongs to Bob, without any of its other settings

#### Scenario: No actions on someone else's widget
- **WHEN** Ann views a note widget Bob added with "Show to other viewers" on
- **THEN** Ann can't tick the tasks in it or open the note

### Requirement: Others' widgets are never public
A widget whose owner isn't the dashboard's owner SHALL be shown only to viewers who can see the dashboard through a share, directly or through a group, and to the dashboard's owner. It SHALL be left out of the response for public visitors, signed in or not, whatever its "Show to other viewers" says.

#### Scenario: Public visitor
- **WHEN** Ann's dashboard "Work" is public and Bob's widget on it has "Show to other viewers" on
- **THEN** a signed-out visitor's response contains no trace of Bob's widget

#### Scenario: Viewer with a share
- **WHEN** Ann shared "Work" with Carol at the level `read`
- **THEN** Carol sees Bob's widget with its data

### Requirement: Hint on others' widgets
For a widget whose owner isn't the dashboard's owner, the settings dialog SHALL say next to "Show to other viewers": "Shown only to people this dashboard is shared with, never publicly." / "Nur für Personen, mit denen dieses Dashboard geteilt ist, nie öffentlich."

#### Scenario: Hint for an editor
- **WHEN** Bob opens the settings of his widget on Ann's dashboard
- **THEN** next to "Show to other viewers" the dialog says the widget is shown only to people the dashboard is shared with, never publicly

#### Scenario: No hint for the dashboard's owner
- **WHEN** Ann opens the settings of her own widget on her dashboard
- **THEN** the dialog shows the kind's usual hint without this one

### Requirement: Placeholders for people who can edit
For people who can edit the layout, a widget whose kind hides it from them SHALL be shown as a placeholder instead of being left out. It shows the widget's kind, "Only visible to <name>" / "Nur für <name> sichtbar" with the owner's name or slug, and has the widget's width. It can be moved and resized, and deleted by the dashboard's owner. The placeholder carries no settings and no data of the widget. Viewers who can't edit don't get the widget.

#### Scenario: Editor sees another editor's hidden widget
- **WHEN** Bob and Carol can edit "Work" and Carol's widget has "Show to other viewers" off
- **THEN** Bob sees a placeholder that names Carol, and the response contains no config or data of the widget

#### Scenario: Read-only viewer
- **WHEN** Dave can only view "Work"
- **THEN** Dave's response contains no trace of Carol's hidden widget

### Requirement: Widgets of people who lost access
When a widget's owner is neither the dashboard's owner nor has edit access to it, the widget SHALL show "This content isn't available" / "Dieser Inhalt ist nicht verfügbar" to everyone who sees it, with no settings or data. People who can edit additionally see "<name> no longer has access." / "<name> hat keinen Zugriff mehr." with the owner's name or slug. Public visitors don't get the widget.

#### Scenario: Share removed
- **WHEN** Ann removes Bob's edit share of "Work" and Bob had added a widget
- **THEN** Ann sees the widget as not available with the note that Bob no longer has access, and Carol, who can view, sees "This content isn't available"

#### Scenario: Lowered to read
- **WHEN** Ann changes Bob's share of "Work" from `edit` to `read`
- **THEN** Bob's widgets on "Work" show as not available

### Requirement: Access can come back
A widget whose owner lost access SHALL stay on the dashboard and show its data again as soon as its owner has edit access again. An account scheduled for deletion keeps its access to the dashboards it can edit, so its widgets keep working until the account is deleted.

#### Scenario: Access back
- **WHEN** Ann changes Bob's share back to `edit`
- **THEN** Bob's widgets show their data again

#### Scenario: Owner scheduled for deletion
- **WHEN** Bob's account is scheduled for deletion
- **THEN** Bob's widgets on "Work" keep showing their data

### Requirement: Widgets go with their owner's account
When a user's account is deleted, their widgets on other users' dashboards SHALL be deleted with it. The rest of those dashboards stays as it is.

#### Scenario: Editor's account deleted
- **WHEN** Bob's account is deleted and Bob had two widgets on Ann's dashboard "Work"
- **THEN** "Work" has no widgets of Bob, and Ann's widgets and sections are unchanged
