## MODIFIED Requirements

### Requirement: Todo list settings
The widget kind "Todo list" / "Todoliste" SHALL have a scope ("Show" / "Anzeigen" with the choices "One project" / "Ein Projekt" (default) and "All projects" / "Alle Projekte"), with "One project" a project and "Include subprojects" / "Unterprojekte einbeziehen" (default on), with "All projects" "Include shared projects" / "Geteilte Projekte einbeziehen" (default on), "Show subtasks" / "Unteraufgaben anzeigen" (default on), a sort ("Sort" / "Sortierung" with the choices "Manual" / "Manuell" (default), "Due date" / "Fälligkeit", "Priority" / "Priorität" and "Added" / "Hinzugefügt"), "Group by due date" / "Nach Fälligkeit gruppieren" (default off, offered only with the sort "Due date"), a maximum number of todos ("Number of todos" / "Anzahl Todos", an integer from 1 to 100, default 10, always required), an optional title (at most 200 characters after trimming; empty means none), a size (`S`, `M` or `L`, default `M`) and "Show to other viewers" / "Anderen Betrachtern zeigen" (default off), besides the common width. The settings dialog SHALL show only the settings of the chosen scope. With "One project" it SHALL offer as the project every project of the widget's owner as a tree and, under "Shared with me" / "Mit mir geteilt", the projects shared with the owner as trees below their owners' names, and it can't be confirmed without a project. It can't be confirmed with a number of todos outside 1–100. Next to "Show to other viewers", the dialog SHALL say that visitors then see the titles and due dates of the listed todos. A layout with a todo list with a scope other than `project` or `all`, with the scope `project` and without a project, with a project ID longer than an ID can be, with a sort other than `manual`, `due`, `priority` or `created`, with "Group by due date" on and a sort other than `due`, with a missing or out-of-range number of todos, with a title longer than 200 characters, or with a size other than `S`, `M` or `L`, is rejected with 400 and `invalid_layout`. The project doesn't have to exist when the layout is saved. A todo list saved before the scope existed has the scope `project`, "Show subtasks" on, "Include shared projects" on and "Group by due date" off.

#### Scenario: Add a todo list
- **WHEN** Ann picks "Todo list" in the widget picker
- **THEN** its settings dialog opens with the scope "One project", no project chosen, "Include subprojects" on, "Show subtasks" on, the sort "Manual", 10 todos, no title, size M and "Show to other viewers" off, and it can't be confirmed until she picks a project

#### Scenario: All projects
- **WHEN** Ann chooses the scope "All projects"
- **THEN** the dialog hides the project and "Include subprojects", shows "Include shared projects" on, and can be confirmed without a project

#### Scenario: Grouping only with due date
- **WHEN** a layout is saved with a todo list whose sort is `priority` and "Group by due date" is on
- **THEN** the server responds 400 with `invalid_layout`

#### Scenario: Invalid sort
- **WHEN** a layout is saved with a todo list whose sort is `alphabetical`
- **THEN** the server responds 400 with `invalid_layout`

#### Scenario: Shared project offered
- **WHEN** Ann shared "Home" with Bob and Bob opens the project setting of a new todo list
- **THEN** it offers his projects and, under "Shared with me", "Home" below "Ann"

#### Scenario: Existing todo list
- **WHEN** a todo list was saved before this change with the project "Home"
- **THEN** it shows the todos of "Home" as before, with subtasks

### Requirement: Todo list todos shown
A todo list SHALL show the open todos of its project and, with "Include subprojects" on, of all its subprojects at every depth that the widget's owner has access to. With the scope "All projects", it SHALL show the open todos of every project the owner owns and, with "Include shared projects" on, of every project shared with the owner. Done todos are not shown. Without grouping, subtasks SHALL be shown directly below their parent, indented by one step per level, and the sort SHALL set the order of the todos with the same parent, at every level, and of the top-level todos:
- "Manual": the project's own order: the project before its subprojects, each project's todos without a section first, then by section order, then by position; with "All projects", the owner's projects in their order before the shared ones;
- "Due date": by due date and time, earliest first, todos without a due date last;
- "Priority": `urgent`, `high`, `normal`, `low`, and within a priority by due date as for "Due date";
- "Added": by creation time, newest first.

Todos that are equal by the sort are ordered by position, then by ID. With "Show subtasks" off, only top-level todos are shown. The number of todos applies to the rows after sorting, subtasks included. With "Include subprojects" on or the scope "All projects", each row shows the title of its project after its title. The list always shows the current todos when the dashboard is loaded.

#### Scenario: Subtasks indented
- **WHEN** the project "Home" has the open "Mow lawn" with the open subtask "Buy fuel", and the open "Call plumber"
- **THEN** the todo list shows "Mow lawn", "Buy fuel" indented below it, and "Call plumber"

#### Scenario: Sort by due date keeps subtasks below their parent
- **WHEN** the sort is "Due date", "Mow lawn" is due on Saturday, its subtask "Buy fuel" on Friday, and "Call plumber" on Sunday
- **THEN** the list shows "Mow lawn", "Buy fuel" below it, then "Call plumber"

#### Scenario: Without subprojects
- **WHEN** "Home" has the subproject "Garden" with open todos, and "Include subprojects" is off
- **THEN** the list shows only the todos of "Home"

#### Scenario: Count limit
- **WHEN** the project has 15 open top-level todos, one of them with 2 open subtasks, and the number of todos is 5
- **THEN** the list shows 5 rows, counting subtasks

#### Scenario: Done todos left out
- **WHEN** "Home" has the done "Buy paint"
- **THEN** the todo list doesn't show "Buy paint"

#### Scenario: All projects
- **WHEN** Bob's todo list has the scope "All projects", Bob has "Club" with "Book room", and Ann shares "Home" with "Call plumber" with him
- **THEN** the list shows "Book room" with "Club" and "Call plumber" with "Home"

#### Scenario: All projects without shared ones
- **WHEN** Bob turns "Include shared projects" off
- **THEN** the list shows "Book room" and not "Call plumber"

#### Scenario: Subtasks hidden
- **WHEN** "Show subtasks" is off and "Mow lawn" has the open subtask "Buy fuel"
- **THEN** the list shows "Mow lawn" and not "Buy fuel"

### Requirement: Todo list on public dashboards
For anyone other than the widget's owner, a todo list with "Show to other viewers" off, or whose project no longer exists or isn't accessible to its owner, SHALL be left out of the dashboard lookup response entirely, together with its todos. With the flag on, visitors get the todo list with the rows it shows, in its order, each with its depth, title, priority, due date, its group when grouped by due date, with "Include subprojects" on its project's title, and with "Group by due date" and "Show subtasks" on its parents' titles, and nothing else from the owner's todos: no IDs, versions, descriptions, times, sections or other todos. With the scope "All projects", visitors get no project titles. Like every widget's settings, the widget's own settings, including the chosen project's ID, are part of the response. For visitors, the checkboxes are shown without being interactive, rows can't be activated, and "Add todo" isn't shown.

#### Scenario: Flag off
- **WHEN** a visitor opens Ann's public dashboard with a todo list whose "Show to other viewers" is off
- **THEN** the response contains no trace of the todo list or its todos, and the page doesn't show it

#### Scenario: Flag on
- **WHEN** the flag is on and a visitor opens the dashboard
- **THEN** the visitor sees the titles, priorities, due dates and nesting of the listed todos, and can't tick them off, open them or add todos

#### Scenario: No project titles for all projects
- **WHEN** Ann's todo list has the scope "All projects" and the flag on, and a visitor opens the dashboard
- **THEN** the response has the rows without project titles, and the page shows none

#### Scenario: Dashboard editor isn't the widget's owner
- **WHEN** Bob added a todo list with the flag on to Ann's dashboard and Ann views it
- **THEN** Ann sees the rows as a visitor does, without being able to tick them off

## ADDED Requirements

### Requirement: Todo list grouped by due date
With "Group by due date" on, a todo list SHALL show its rows as a flat list in the groups of the all-todos view ("Overdue", "Earlier", "Today", "Tomorrow", "Upcoming" and "No date"), grouped and ordered as in "All todos groups" and "Order within the groups" of the `todo-page` capability, each group's title a small heading shown only when the group has rows. The number of todos applies to the rows of all groups together, in this order.

#### Scenario: Groups
- **WHEN** a grouped todo list's project has "Pay invoice" due yesterday, "Call plumber" due today, "Water roses" due tomorrow, "Mow lawn" due next week and "Fix bike" without a due date
- **THEN** the widget shows "Overdue" with "Pay invoice", "Today" with "Call plumber", "Tomorrow" with "Water roses", "Upcoming" with "Mow lawn" and "No date" with "Fix bike"

#### Scenario: Count across groups
- **WHEN** the number of todos is 2 and the list would show 1 overdue, 3 upcoming and 2 undated todos
- **THEN** the widget shows "Overdue" with its todo and "Upcoming" with its first todo, and no "No date"

### Requirement: Subtasks in a grouped todo list
In a todo list grouped by due date with "Show subtasks" on, subtasks SHALL be rows of their own, placed by their own due date and priority, with their parents' titles in front of the title, separated by "›", and not indented.

#### Scenario: Subtask by its own date
- **WHEN** "Mow lawn" has no due date and its subtask "Buy fuel" is due tomorrow, and "Show subtasks" is on
- **THEN** "Tomorrow" shows "Mow lawn › Buy fuel", and "No date" shows "Mow lawn"

### Requirement: Adding todos in the todo list
For the widget's owner, outside edit mode, a todo list SHALL end with "Add todo" / "Todo hinzufügen", which opens an inline form with a title field, a due date button, a priority button and a project choice, like the quick add of the `todo-page` capability. Enter adds the todo and keeps the form open and empty, Escape closes it, and after adding the widget loads its data again. The action isn't shown to anyone other than the owner.

#### Scenario: Visitor
- **WHEN** a visitor opens Ann's public dashboard with her todo list and the flag on
- **THEN** the widget shows no "Add todo"

### Requirement: Target of todos added in the todo list
A todo added in a todo list SHALL be added at the end of the todos without a section of the project chosen in the form. The project choice offers the owner's projects and the shared projects they can edit, as trees, and is always shown. It starts on the widget's project with the scope "One project", and on the owner's inbox with "All projects"; without an inbox (or when the widget's project can't take todos) nothing is chosen and "Add" is disabled until a project is picked. A project picked in the form stays chosen for further todos while the form is open, and changes neither the widget's settings nor the inbox. A todo added to a project the widget doesn't show is saved but doesn't appear in the widget. "Add todo" isn't shown when the owner's level on the widget's project is `read` or the project no longer exists.

#### Scenario: Add to the project
- **WHEN** Ann's todo list shows "Home" and she adds "Call plumber" in it
- **THEN** "Call plumber" is the last todo without a section in "Home", and the widget shows it where its sort puts it

#### Scenario: Add to another project
- **WHEN** Ann's todo list shows "Home", she opens "Add todo", picks "Work" and adds "Prepare slides"
- **THEN** "Prepare slides" is added to "Work", "Work" is still chosen for the next todo, and the widget still shows "Home"

#### Scenario: No inbox
- **WHEN** Ann has no inbox and opens "Add todo" in a todo list with the scope "All projects"
- **THEN** no project is chosen and "Add" is disabled until she picks one

#### Scenario: Add to the inbox
- **WHEN** Ann's todo list has the scope "All projects", "Errands" is her inbox, and she adds "Buy stamps"
- **THEN** "Buy stamps" is added to "Errands"

#### Scenario: Read-only project
- **WHEN** Bob's todo list shows Ann's "Home", which she shares with him at the level `read`
- **THEN** the widget shows no "Add todo"

#### Scenario: Failed save
- **WHEN** Ann adds a todo while the server can't be reached
- **THEN** the form keeps the title and the widget says that the todo couldn't be saved
