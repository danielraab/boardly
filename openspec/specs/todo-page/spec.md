# todo-page Specification

## Purpose

The /todos page: the project side panel, the list view of a project's todos with quick add, ticking off and drag-and-drop, and the todo dialog with its description editor and due date and priority pickers.

## Requirements

### Requirement: Todos page
`/todos` SHALL be available only to signed-in users. Signed-out visitors are sent to `/login`. The page shows a project side panel and a main area. `/todos` shows the all-todos view (see "All todos view") in the main area, or, when the user has no projects and nothing is shared with them, an empty state that explains projects and offers a "New project" / "Neues Projekt" action. `/todos/<projectId>` shows the project in the main area. A project that doesn't exist or isn't the user's shows the not-found page in the main area. The document title is "Todos" / "Todos" on `/todos` and the project's title on a project.

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/todos`
- **THEN** the browser shows `/login`

#### Scenario: No projects
- **WHEN** a user without projects, and with nothing shared with them, opens `/todos`
- **THEN** the main area explains projects and offers "New project"

#### Scenario: All todos at the start
- **WHEN** Ann, who has projects, opens `/todos`
- **THEN** the main area shows the all-todos view

#### Scenario: Unknown project
- **WHEN** Ann opens `/todos/<id of one of Bob's projects>`
- **THEN** the main area shows the not-found page

### Requirement: Project side panel
The side panel SHALL show the heading "Projects" / "Projekte", a "New project" / "Neues Projekt" button, and the user's projects as a tree in their order. Each project shows a dot in its colour (or none), its title and its number of open todos when it is above 0, and links to `/todos/<projectId>`. The current project is highlighted. A project with subprojects can be collapsed and expanded, and its state is kept in the browser. Each project has a menu with "Rename" / "Umbenennen", "Colour" / "Farbe", "Add subproject" / "Unterprojekt hinzufügen" (only below the third level) and "Delete" / "Löschen". Projects can be dragged by a handle to another position or into another project, with the keyboard as in the favourites tree. Drops that would break the nesting limit are shown as blocked and not sent. Deleting asks for confirmation and says how many subprojects and todos are deleted with it. On screens narrower than the mobile breakpoint, the side panel is a drawer opened by a "Projects" button above the main area and closed after a project is chosen.

#### Scenario: Open a project
- **WHEN** Ann activates "Garden" in the side panel
- **THEN** the browser shows `/todos/<id of Garden>` and "Garden" is highlighted

#### Scenario: Delete confirmation
- **WHEN** Ann chooses "Delete" on "Home", which has 1 subproject and 7 todos in total
- **THEN** a confirmation says that 1 subproject and 7 todos will be deleted too, and nothing is deleted until she confirms

#### Scenario: Blocked drop
- **WHEN** Ann drags "Garden", which has a subproject, into a project on the third level
- **THEN** the drop is shown as blocked and the tree doesn't change

#### Scenario: Mobile
- **WHEN** Ann opens `/todos/<id of Home>` on a phone and taps "Projects"
- **THEN** the side panel opens as a drawer, and choosing "Work" closes it and shows "Work"

### Requirement: List view
The main area of a project SHALL show the project's title with a menu (the actions of the side panel's menu) and a "Show completed" / "Erledigte anzeigen" switch that saves the user's project preference. Below, it shows the todos without a section first, then each section in order with its title as a heading and a menu with "Rename" / "Umbenennen" and "Delete" / "Löschen". The todos of each group are shown as a tree in their order, subtasks indented below their parent. A todo with subtasks can be collapsed and expanded, and its state is kept in the browser. Done todos are shown only when "Show completed" is on, struck through and in `muted`. Each group ends with an "Add todo" / "Todo hinzufügen" action, and the list ends with "Add section" / "Abschnitt hinzufügen". Deleting a section asks for confirmation and says how many todos are deleted with it. A project without todos and sections shows "No todos yet" / "Noch keine Todos" above "Add todo".

#### Scenario: Grouped list
- **WHEN** "Home" has "Call plumber" without a section and "Mow lawn" with the subtask "Buy fuel" in the section "Garden"
- **THEN** the list shows "Call plumber", then the heading "Garden" with "Mow lawn" and, indented below it, "Buy fuel"

#### Scenario: Show completed
- **WHEN** "Home" has the done todo "Buy paint" and Ann turns on "Show completed"
- **THEN** "Buy paint" appears struck through, and the switch is still on when she opens "Home" again on another device

### Requirement: Todo rows
Each todo row SHALL show a round checkbox, the title, and below the title, where they apply: the due date, an icon when the todo has a description, and the number of done and all subtasks ("1/3") when it has subtasks. The checkbox has the priority's colour: `urgent` red, `high` orange, `normal` the default line colour and `low` blue. Its accessible name says the title and the priority. The due date is shown in the browser's time zone as "Today" / "Heute", "Tomorrow" / "Morgen", "Yesterday" / "Gestern", the weekday within the next 6 days, or the date otherwise, followed by the time when it has one. A due date before today, or a due time that has passed, is shown in red. A due time in a zone other than the browser's is converted to the browser's zone and its tooltip shows the original time and zone. A floating time is shown as stored. Activating the row outside its checkbox opens the todo dialog.

#### Scenario: Due today with time
- **WHEN** "Call plumber" is due today at 18:00 in the browser's zone and has priority `urgent`
- **THEN** its row shows a red checkbox and "Today 18:00"

#### Scenario: Overdue
- **WHEN** "Pay invoice" was due yesterday and isn't done
- **THEN** its due date "Yesterday" is shown in red

#### Scenario: Other time zone
- **WHEN** a todo is due at 18:00 `America/New_York` and the browser is in `Europe/Vienna`
- **THEN** the row shows 00:00 on the next day, with a tooltip that says 18:00 America/New_York

### Requirement: Completing on the page
Activating a todo's checkbox with a click, a tap or the keyboard SHALL set the todo done, or open when it is done, right away. When "Show completed" is off, a todo that was set done stays visible, checked and struck through, for 2 seconds and is then hidden together with its subtasks. A message says "Completed" / "Erledigt" with an "Undo" / "Rückgängig" action for 5 seconds, which sets the todo and the subtasks done with it open again. The subtasks the server set done or open with it are shown in their new state. When saving fails, the checkbox returns to its previous state and a message says that the change couldn't be saved, or that the todo was changed elsewhere for `version_conflict`, after which the project's todos are loaded again.

#### Scenario: Tick off
- **WHEN** Ann ticks "Mow lawn" with "Show completed" off
- **THEN** "Mow lawn" and its subtasks show as done, disappear after 2 seconds, and a message offers "Undo"

#### Scenario: Undo
- **WHEN** Ann activates "Undo" in that message
- **THEN** "Mow lawn" and the subtasks that were set done with it are open and shown again

#### Scenario: Offline
- **WHEN** Ann ticks a todo while the server can't be reached
- **THEN** the checkbox returns to its previous state and a message says that the change couldn't be saved

### Requirement: Quick add
"Add todo" SHALL turn into an inline form with a title field (placeholder "Todo name" / "Name des Todos"), a due date button, a priority button and "Add" / "Hinzufügen" and "Cancel" / "Abbrechen". Enter adds the todo at the end of the group and keeps the form open and empty for the next one. Escape or "Cancel" closes the form. "Add" is disabled while the title is empty after trimming. The row menu of a todo offers "Add subtask" / "Unteraufgabe hinzufügen", which opens the same form indented below the todo, unless the todo is on the fifth level.

#### Scenario: Add two todos
- **WHEN** Ann activates "Add todo" in "Garden", types "Mow lawn", presses Enter, types "Rake leaves" and presses Enter
- **THEN** "Garden" ends with "Mow lawn" and "Rake leaves", and the form is open and empty

#### Scenario: Add subtask
- **WHEN** Ann chooses "Add subtask" on "Mow lawn" and adds "Buy fuel"
- **THEN** "Buy fuel" is shown indented as the last subtask of "Mow lawn"

### Requirement: Reordering and nesting by dragging
Todo rows SHALL be draggable by a handle, shown on hover and focus and always on touch screens, to another position within a group, into another section of the project, and to another depth. Dragging sideways while over a place sets the depth: one step to the right makes the todo a subtask of the todo above it, and one step to the left moves it a level up. Its subtasks move with it. A drop that would break the nesting limit is shown as blocked and isn't sent. With the handle focused, Space picks the todo up, the arrow keys move it up, down, in and out, Space drops it and Escape cancels. With a row focused, Tab makes it a subtask of the todo above it and Shift+Tab moves it a level up. The row menu offers "Move to project…" / "In Projekt verschieben…", which opens a picker with the user's projects and their sections. After a drop, the project's todos are loaded again.

#### Scenario: Drag into a section
- **WHEN** Ann drags "Call plumber" from the todos without a section to below "Mow lawn" in "Garden"
- **THEN** "Call plumber" is in "Garden" after "Mow lawn"

#### Scenario: Indent with Tab
- **WHEN** "Buy fuel" is the top-level todo right below "Mow lawn", Ann focuses its row and presses Tab
- **THEN** "Buy fuel" becomes the last subtask of "Mow lawn"

#### Scenario: Move to another project
- **WHEN** Ann chooses "Move to project…" on "Mow lawn" and picks "Garden" › "Spring"
- **THEN** "Mow lawn" and its subtasks disappear from the list and are in the section "Spring" of "Garden"

### Requirement: Todo dialog
Opening a todo SHALL show a dialog and add `?todo=<id>` to the URL, so that the browser's back button closes it and the URL can be opened directly. The dialog shows the project and, when it is a subtask, the parent's title as a link to it, the checkbox, the title as an editable field, the description editor, and on the side (below on narrow screens) the project and section (a picker that moves the todo), the due date and the priority. Below the description, it lists the subtasks as rows with checkboxes and "Add subtask" / "Unteraufgabe hinzufügen". Changes to the title and the description are saved 1 second after the last change and when the dialog closes. The other fields are saved right away. The dialog's menu offers "Delete" / "Löschen", which asks for confirmation when the todo has subtasks and says how many. When a save gets `version_conflict`, a message says that the todo was changed elsewhere and the dialog shows the current todo. A `todo` that doesn't exist or isn't in the project closes the dialog.

#### Scenario: Open by URL
- **WHEN** Ann opens `/todos/<id of Home>?todo=<id of Call plumber>`
- **THEN** the list of "Home" is shown with the dialog of "Call plumber" on top

#### Scenario: Back closes the dialog
- **WHEN** Ann opened the dialog from the list and presses the browser's back button
- **THEN** the dialog closes and the URL is `/todos/<id of Home>`

#### Scenario: Edit the description
- **WHEN** Ann types a bullet list into the description and waits 1 second
- **THEN** the todo's description is saved and its row shows the description icon

### Requirement: Description editor
The description editor SHALL be the note content editor (see "Content editor" in the `note-document` capability) limited to the blocks a description allows: its toolbar offers heading, bullet list, ordered list, bold, italic, strikethrough, code and link, and the task list, attachment and location actions and their Markdown shortcuts are not available. When the description is empty, the editor shows the placeholder "Description" / "Beschreibung".

#### Scenario: No task list shortcut
- **WHEN** Ann types `- [ ] milk` in the description
- **THEN** the line becomes a bullet list item "[ ] milk", not a task item

#### Scenario: Toolbar
- **WHEN** Ann focuses the description editor
- **THEN** the toolbar offers no task list, attachment or location

### Requirement: Due date and priority pickers
The due date picker SHALL offer "Today" / "Heute", "Tomorrow" / "Morgen", "Next week" / "Nächste Woche" (Monday of next week), a calendar, an optional time field and "No date" / "Kein Datum". A time picked in the picker is saved with the browser's time zone. The priority picker SHALL offer "Urgent" / "Dringend", "High" / "Hoch", "Normal" / "Normal" and "Low" / "Niedrig", each with its colour.

#### Scenario: Pick a time
- **WHEN** Ann, in `Europe/Vienna`, picks tomorrow at 09:30 for "Call plumber"
- **THEN** the todo's due date is tomorrow, `09:30`, `Europe/Vienna`

#### Scenario: Remove the date
- **WHEN** Ann chooses "No date"
- **THEN** the todo has no due date and its row shows none

### Requirement: All todos in the side panel
The project side panel SHALL show an entry "All todos" / "Alle Todos" above the heading "Projects", linking to `/todos`, highlighted while `/todos` is shown, with the number of open todos it currently lists when it is above 0. On screens narrower than the mobile breakpoint, choosing it closes the drawer.

#### Scenario: Open all todos
- **WHEN** Ann is on `/todos/<id of Home>` and activates "All todos"
- **THEN** the browser shows `/todos`, and "All todos" is highlighted

### Requirement: All todos view
The all-todos view SHALL show the heading "All todos" / "Alle Todos", the switches "Include shared" / "Geteilte einbeziehen", "Show subtasks" / "Unteraufgaben anzeigen" and "Recently completed" / "Kürzlich erledigte", and the open todos of every project the user owns and, with "Include shared" on, of every project shared with them. With "Recently completed" on, the view also shows the todos completed in the last 7 days, struck through, each in the group of its due date like an open todo. Older done todos aren't shown in this view; they stay available in their project with its own "Show completed". Changing a switch shows the list for it right away and saves it as the user's preference (see "All todos preferences" in the `todo-projects` capability).

#### Scenario: Shared todos left out
- **WHEN** Bob has his project "Club" and Ann's shared "Home", and turns "Include shared" off
- **THEN** the view shows only the todos of "Club", and the switch is still off when he opens `/todos` on another device

### Requirement: All todos groups
The all-todos view SHALL list the todos as a flat list in groups, in this order, each with its title as a heading, shown only when it has rows:
- "Overdue" / "Überfällig": the open todos whose due date is before today, or which are due today at a time that has passed.
- "Earlier" / "Früher": the done todos whose due date is before today. Done todos are never overdue.
- "Today" / "Heute": the other todos due today.
- "Tomorrow" / "Morgen": the todos due tomorrow.
- "Upcoming" / "Demnächst": the todos due after tomorrow.
- "No date" / "Ohne Datum": the todos without a due date.

Today and tomorrow are the days in the browser's time zone, and a due time with a time zone counts on its day in the browser's zone. A view without rows shows "No open todos" / "Keine offenen Todos".

#### Scenario: Grouped by due date
- **WHEN** Ann has "Pay invoice" due yesterday, "Call plumber" due today at 18:00 (and it is 9:00), "Water roses" due tomorrow, "Mow lawn" due in five days and "Fix bike" without a due date, all open
- **THEN** the view shows "Overdue" with "Pay invoice", "Today" with "Call plumber", "Tomorrow" with "Water roses", "Upcoming" with "Mow lawn", and "No date" with "Fix bike"

#### Scenario: Due time passed today
- **WHEN** it is 19:00 and the open "Call plumber" was due today at 18:00
- **THEN** "Call plumber" is shown under "Overdue", not under "Today"

#### Scenario: Empty
- **WHEN** every todo of Ann's projects is done and "Recently completed" is off
- **THEN** the view shows "No open todos"

#### Scenario: Done todo with a past date
- **WHEN** "Recently completed" is on and "Buy paint", due yesterday, was completed today
- **THEN** "Buy paint" is shown under "Earlier", struck through

#### Scenario: Old done todo
- **WHEN** "Recently completed" is on and "Fix fence" was completed 10 days ago
- **THEN** the view doesn't show "Fix fence"

### Requirement: Order within the groups
In the groups with a due date, todos SHALL be ordered by due date and time, earliest first, a todo without a time before those with one on the same day, then by priority from `urgent` to `low`. In "No date" they are ordered by priority. Todos equal by these are ordered as in their projects: by project order (own projects before shared ones), section, parent and position.

#### Scenario: Same day by priority
- **WHEN** "Call plumber" (`normal`) and "Pay rent" (`urgent`) are both due tomorrow without a time
- **THEN** "Pay rent" comes before "Call plumber"

#### Scenario: Time after all-day
- **WHEN** "Call plumber" is due today at 08:00 and "Water plants" today without a time
- **THEN** "Water plants" comes before "Call plumber"

### Requirement: Subtasks in all todos
With "Show subtasks" on, the all-todos view SHALL show subtasks as rows of their own, placed by their own due date and priority like any todo, with the titles of their parents in front of the title, separated by "›". With "Show subtasks" off, only top-level todos are shown, and a todo with subtasks shows the number of done and all of its direct subtasks ("1/3").

#### Scenario: Subtask placed by its own date
- **WHEN** "Mow lawn" has no due date and its subtask "Buy fuel" is due tomorrow, and "Show subtasks" is on
- **THEN** "Tomorrow" shows "Mow lawn › Buy fuel", and "No date" shows "Mow lawn"

#### Scenario: Subtasks hidden
- **WHEN** "Show subtasks" is off and "Mow lawn" has the done "Buy fuel" and the open "Rake leaves"
- **THEN** only "Mow lawn" is shown, with "1/2"

### Requirement: Rows in all todos
Each row of the all-todos view SHALL be a todo row as in the list view (see "Todo rows"), followed by its project's colour dot and title, which link to the project. Rows have no drag handle. The row menu offers "Move to project…" / "In Projekt verschieben…" as far as the user's level on the project allows. Activating a row outside its checkbox and project link opens the todo dialog (see "Todo dialog") on top of the view, with `?todo=<id>` on `/todos`.

#### Scenario: Project shown
- **WHEN** "Call plumber" is in Ann's project "Home"
- **THEN** its row shows "Home" after the title, linking to `/todos/<id of Home>`

#### Scenario: Open by URL
- **WHEN** Ann opens `/todos?todo=<id of Call plumber>`
- **THEN** the all-todos view is shown with the dialog of "Call plumber" on top

### Requirement: Completing in all todos
Ticking a todo off in the all-todos view SHALL behave as "Completing on the page", with the view's "Recently completed" switch in place of the project's "Show completed". Todos of projects the user can only read have disabled checkboxes with the tooltip "You can only view this project" / "Du kannst dieses Projekt nur ansehen".

#### Scenario: Tick off and undo
- **WHEN** Ann ticks "Call plumber" with "Recently completed" off
- **THEN** it shows as done, disappears after 2 seconds, and a message offers "Undo"

#### Scenario: Read-only project
- **WHEN** Bob sees a todo of Ann's "Home", which she shares with him at the level `read`
- **THEN** its checkbox is disabled

### Requirement: Quick add in all todos
The all-todos view SHALL offer "Add todo" / "Todo hinzufügen" above the groups, which opens the quick add form (see "Quick add") with a project picker preset to the inbox (see the `todo-inbox` capability), offering the user's projects and the shared projects they can edit. The todo is added at the end of the chosen project's todos without a section and then appears in its group. The project picked in the form is kept until the page is left.

#### Scenario: Add to the inbox
- **WHEN** "Errands" is Ann's inbox and she adds "Buy stamps" due tomorrow
- **THEN** "Buy stamps" is the last todo without a section in "Errands", and it appears under "Tomorrow"

#### Scenario: Pick another project
- **WHEN** Ann changes the form's project to "Work" and adds "Draft report"
- **THEN** "Draft report" is added to "Work", and the form keeps "Work" for the next todo
