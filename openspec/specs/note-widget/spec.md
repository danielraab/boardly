# note-widget Specification

## Purpose
A dashboard widget that shows one of the owner's notes like a note card, lets the owner tick off its todos in place, and can be shown read-only on public dashboards.
## Requirements
### Requirement: Note widget settings
The widget kind `note` ("Note" / "Notiz") SHALL have, besides the common width, a note, a size (`S`, `M` or `L`, default `M`) and a "Show to other viewers" / "Anderen Betrachtern zeigen" flag (default off). The settings dialog SHALL offer the note as a search field with the placeholder "Choose a note" / "Notiz wählen" over all of the owner's notes and the notes shared with them, archived ones included, with the owner's own archived flag for shared notes. A shared note's result SHALL show a share icon and its owner's name. Each result SHALL show the note's icon, its display title (see "Display title" in the `notes` capability) and, if it has a category, the category's path (e.g. "Home › Garden"). An archived note's result SHALL show an archive icon with the tooltip "Archived" / "Archiviert" and be dimmed. Typing filters the results to notes whose display title or category path contains the typed text, ignoring case and accents. Results are ordered by display title, with untitled notes without text last. When no note matches, the results show "No matching notes" / "Keine passenden Notizen". Choosing a result, with the pointer or the keyboard, makes it the widget's note. While the search isn't being typed in, the field SHALL show the chosen note with its icon, display title, category path and archived mark. The dialog SHALL NOT be confirmable without a note. A layout with a note widget without a note ID, with an unknown size, or with a config the kind doesn't accept is rejected with 400 and `invalid_layout`. The note doesn't have to exist when the layout is saved.

#### Scenario: Add a note widget
- **WHEN** Ann picks "Note" in the widget picker, chooses "Groceries" in the search and confirms
- **THEN** a note widget for "Groceries" with size M and "Show to other viewers" off is added to the draft

#### Scenario: No note chosen
- **WHEN** Ann opens the settings of a new note widget and hasn't chosen a note
- **THEN** the dialog can't be confirmed

#### Scenario: Untitled note in the select
- **WHEN** Ann has a note without a title whose content starts with "call the plumber"
- **THEN** the search lists it as "call the plumber"

#### Scenario: Same title in different categories
- **WHEN** Ann has a note "Groceries" in "Home" and one in "Office" below "Work", and types "groc"
- **THEN** the results show "Groceries" with "Home" and "Groceries" with "Work › Office"

#### Scenario: Search by category
- **WHEN** Ann types "office" and "Groceries" is in "Work › Office"
- **THEN** the results show that "Groceries", and not the one in "Home"

#### Scenario: Archived note in the search
- **WHEN** Ann's note "Old plan" is archived
- **THEN** its result shows the archive icon with the tooltip "Archived" and is dimmed, and it can still be chosen

#### Scenario: Chosen note shown
- **WHEN** Ann opens the settings of a note widget for "Groceries" in "Work › Office"
- **THEN** the field shows "Groceries" with its icon and "Work › Office"

#### Scenario: No match
- **WHEN** Ann types text that no display title or category path contains
- **THEN** the results show "No matching notes"

#### Scenario: Invalid size
- **WHEN** a layout is saved with a note widget of size `XL`
- **THEN** the server responds 400 with `invalid_layout`

#### Scenario: Shared note in the search
- **WHEN** Ann shared "Groceries" with Bob and Bob types "groc" in the settings of his note widget
- **THEN** the results show "Groceries" with a share icon and "Ann"

### Requirement: Note widget rendering
A note widget SHALL show its note like a note card (see "Note cards" in the `notes` capability): the note's colour as background, or `surface` when it has none; at the top, its icon and its title, if any, followed on the same line by its category badge, if it has a category, and at the end of the line a pin icon with the tooltip "Pinned" / "Angeheftet" for a pinned note and the mark "Archived" / "Archiviert" for an archived note (a note with neither title, icon, category nor mark shows no title line); and its rendered content with task items as checkboxes in their state. A long title is shortened so the badge stays on the line. The badge SHALL NOT open a category picker. Content is not cut off or faded: the widget is as tall as the note, and when it is the only child of a fixed-height section it fills that section, and a note that doesn't fit scrolls with the section. Links in the content SHALL NOT open.

#### Scenario: Card look
- **WHEN** "Groceries" has the colour `green`, the symbol icon "cart" and the category "Home"
- **THEN** the widget has the green note background, shows the cart symbol and "Groceries" with the badge "Home" next to it at the top, and its content below

#### Scenario: Fixed height
- **WHEN** a note widget is the only child of a section with a height of 3 rows and the note is longer than that
- **THEN** the section is 3 rows tall and scrolls vertically, and the note isn't cut off

#### Scenario: Note changed
- **WHEN** Ann adds a task to "Groceries" on `/notes` and opens the dashboard
- **THEN** the widget shows the new task

#### Scenario: Archived note
- **WHEN** the widget's note is archived
- **THEN** the widget still shows the note, with the mark "Archived"

#### Scenario: Short note in a fixed-height section
- **WHEN** a note widget is the only child of a section with a height of 6 rows and the note is shorter than that
- **THEN** the note's card fills the section

### Requirement: Note widget size
The size SHALL set the text size of the widget's title and content, including the size of the checkboxes and the icon, on the same S/M/L scale as the other widgets. The padding SHALL stay the same for every size.

#### Scenario: Large
- **WHEN** a note widget has the size L
- **THEN** its text and checkboxes are larger than with M, and its padding is the same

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

### Requirement: Deleted note
When the note of a note widget no longer exists, the widget SHALL show "This note no longer exists" / "Diese Notiz existiert nicht mehr" to the owner. Its settings can still be opened to choose another note, and the layout can still be saved. For visitors, the widget is left out.

#### Scenario: Note deleted
- **WHEN** Ann deletes "Groceries" and opens a dashboard with a widget for it
- **THEN** the widget shows "This note no longer exists"

#### Scenario: Save with a missing note
- **WHEN** Ann edits another widget on that dashboard and saves
- **THEN** the layout is saved

### Requirement: Note widget on public dashboards
For anyone other than the owner, a note widget with "Show to other viewers" off SHALL be left out of the dashboard lookup response entirely, together with its note. With the flag on, visitors get the widget read-only: checkboxes show their state but can't be toggled, and there is no "Open note" button. A visitor's response contains only what the widget shows: the note's title, icon, colour, content, the name, content type, size and URL of the attachments its content contains, whether it is pinned and archived, and its category's title, icon and colour, and nothing else from the owner's notes, such as other notes, the note's version or times, other category names, or other attachments. For visitors, the badge's tooltip is the category's title. Visitors can view the note's images in the image viewer and download its files (see "Attachments in shown notes" in the `note-attachments` capability).

#### Scenario: Flag off
- **WHEN** a visitor opens Ann's public dashboard with a note widget whose "Show to other viewers" is off
- **THEN** the response contains no trace of the widget or its note, and the page doesn't show it

#### Scenario: Flag on
- **WHEN** the flag is on and a visitor opens the dashboard
- **THEN** the visitor sees the note with its checkboxes, can't toggle them, and sees no "Open note" button

#### Scenario: Only what is shown
- **WHEN** a visitor's response contains a note widget for a note in "Garden" below "Home"
- **THEN** it contains the category "Garden" and not "Home"

#### Scenario: Attachments for visitors
- **WHEN** the flag is on and the note contains `roses.jpg`
- **THEN** the visitor's response contains the name, type, size and URL of `roses.jpg` and nothing else about Ann's attachments, and the visitor sees the photo

### Requirement: Note editor modal in the address
Opening a note's editor in a modal from a dashboard widget SHALL add `note=<note ID>` to the dashboard's address as a new browser history entry, keeping the dashboard's path. The browser's back button, including Android's, SHALL close the modal and go back to the dashboard's address without `note`. Closing the modal with its close button, Escape or a click outside SHALL do the same, so no extra history entry stays behind; when the modal was opened from an address that already contained `note` (a reload or a link), closing it replaces the address with the one without `note` instead. Unsaved changes are saved when the modal closes in any of these ways. An address with `note` SHALL open the dashboard with the modal of that note for the owner outside edit mode. For anyone other than the owner, in edit mode, or when the note doesn't exist, the parameter is removed from the address and no modal opens. Starting edit mode removes `note`.

#### Scenario: Back closes the modal
- **WHEN** Ann activates a row "Groceries" on `/ann/home` and then presses the back button
- **THEN** the modal closes, the address is `/ann/home`, and a second back leaves the dashboard

#### Scenario: Address while open
- **WHEN** Ann opens "Groceries" from a widget on `/ann/home`
- **THEN** the address is `/ann/home?note=<ID of Groceries>`

#### Scenario: Close button
- **WHEN** Ann closes the modal with its close button
- **THEN** the address is `/ann/home` again and back leaves the dashboard

#### Scenario: Reload
- **WHEN** Ann reloads `/ann/home?note=<ID of Groceries>`
- **THEN** the dashboard shows the modal of "Groceries", and closing it leaves the address `/ann/home`

#### Scenario: Unknown note
- **WHEN** Ann opens `/ann/home?note=gone` and no such note exists
- **THEN** the dashboard is shown without a modal and the address is `/ann/home`

#### Scenario: Visitor
- **WHEN** a visitor opens `/ann/home?note=<ID of Groceries>` of a public dashboard
- **THEN** no modal opens and the address is `/ann/home`
