## MODIFIED Requirements

### Requirement: Note widget for the owner
For the owner, outside edit mode, a note widget SHALL show an "Open note" / "Notiz öffnen" button that opens the note's editor in a modal over the dashboard, without leaving it. The modal edits the note as on `/notes/<id>` (title, icon, colour, category, content, pin, archive, delete) and saves it the same way; it has a close button instead of the way back to the notes, and closing it, also with Escape or a click outside, saves what is left. While and after editing, the widget shows the saved note; when the note is deleted in the modal, the modal closes and the widget shows that the note no longer exists. A checkbox SHALL toggle its task item with a click, a tap or the keyboard. The change is saved right away and shown at once, without leaving the dashboard. The save SHALL be based on the version the widget shows and be merged with changes made elsewhere (see "Saving from an earlier version" in the `note-merge` capability); afterwards the widget SHALL show the saved note. When saving fails, the widget SHALL show the note as it is on the server again and a message SHALL say that the change couldn't be saved, or that the note was changed elsewhere when the save got `version_conflict`. The widget offers no other editing. In edit mode, the checkboxes SHALL NOT toggle and there is no "Open note" button.

#### Scenario: Tick off a todo
- **WHEN** Ann clicks the unchecked task "milk" in the "Groceries" widget on her dashboard
- **THEN** "milk" is shown checked, the browser stays on the dashboard, and the note's task item has `checked: true`

#### Scenario: Open the note
- **WHEN** Ann activates "Open note" on the widget
- **THEN** a modal with the editor of "Groceries" opens and the browser stays on the dashboard

#### Scenario: Edit in the modal
- **WHEN** Ann changes the title of "Groceries" to "Shopping" in the modal and closes it
- **THEN** the change is saved and the widget shows "Shopping"

#### Scenario: Pin in the modal
- **WHEN** Ann chooses "Pin note" in the modal and closes it
- **THEN** the widget shows the pin icon

#### Scenario: Delete in the modal
- **WHEN** Ann deletes "Groceries" in the modal
- **THEN** the modal closes and the widget shows "This note no longer exists"

#### Scenario: Changed elsewhere
- **WHEN** Ann adds "bread" to "Groceries" in another tab and then ticks "milk" in the widget, which doesn't show "bread" yet
- **THEN** "milk" is checked, "bread" is kept, and the widget shows both

#### Scenario: Edit mode
- **WHEN** Ann clicks a checkbox of the widget while editing the dashboard
- **THEN** the task doesn't change
