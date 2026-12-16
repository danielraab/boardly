## MODIFIED Requirements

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

## ADDED Requirements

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
