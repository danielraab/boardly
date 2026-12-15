# todo-widget Specification

## Purpose

A dashboard widget that lists the open todos of a project, lets the widget's owner tick them off in place, and shows a reduced view to visitors of public dashboards.

## Requirements

### Requirement: Todo list settings
The widget kind "Todo list" / "Todoliste" SHALL have a project, "Include subprojects" / "Unterprojekte einbeziehen" (default on), a sort ("Sort" / "Sortierung" with the choices "Manual" / "Manuell" (default), "Due date" / "Fälligkeit", "Priority" / "Priorität" and "Added" / "Hinzugefügt"), a maximum number of todos ("Number of todos" / "Anzahl Todos", an integer from 1 to 100, default 10, always required), an optional title (at most 200 characters after trimming; empty means none), a size (`S`, `M` or `L`, default `M`) and "Show to other viewers" / "Anderen Betrachtern zeigen" (default off), besides the common width. The settings dialog SHALL offer as the project every project of the widget's owner as a tree and, under "Shared with me" / "Mit mir geteilt", the projects shared with the owner as trees below their owners' names, and it can't be confirmed without a project or with a number of todos outside 1–100. Next to "Show to other viewers", the dialog SHALL say that visitors then see the titles and due dates of the listed todos. A layout with a todo list without a project, with a project ID longer than an ID can be, with a sort other than `manual`, `due`, `priority` or `created`, with a missing or out-of-range number of todos, with a title longer than 200 characters, or with a size other than `S`, `M` or `L`, is rejected with 400 and `invalid_layout`. The project doesn't have to exist when the layout is saved.

#### Scenario: Add a todo list
- **WHEN** Ann picks "Todo list" in the widget picker
- **THEN** its settings dialog opens with no project chosen, "Include subprojects" on, the sort "Manual", 10 todos, no title, size M and "Show to other viewers" off, and it can't be confirmed until she picks a project

#### Scenario: Invalid sort
- **WHEN** a layout is saved with a todo list whose sort is `alphabetical`
- **THEN** the server responds 400 with `invalid_layout`

#### Scenario: Shared project offered
- **WHEN** Ann shared "Home" with Bob and Bob opens the project setting of a new todo list
- **THEN** it offers his projects and, under "Shared with me", "Home" below "Ann"

### Requirement: Todo list todos shown
A todo list SHALL show the open todos of its project and, with "Include subprojects" on, of all its subprojects at every depth that the widget's owner has access to. Done todos are not shown. Subtasks SHALL be shown directly below their parent, indented by one step per level. The sort SHALL set the order of the todos with the same parent, at every level, and of the top-level todos:
- "Manual": the project's own order: the project before its subprojects, each project's todos without a section first, then by section order, then by position;
- "Due date": by due date and time, earliest first, todos without a due date last;
- "Priority": `urgent`, `high`, `normal`, `low`, and within a priority by due date as for "Due date";
- "Added": by creation time, newest first.

Todos that are equal by the sort are ordered by position, then by ID. The number of todos applies to the rows after sorting, subtasks included. With "Include subprojects" on, each row shows the title of its project after its title. The list always shows the current todos when the dashboard is loaded.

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

### Requirement: Todo list rows
Each row SHALL show a round checkbox in the colour of its priority, the title, the due date as in the list view of the `todo-page` capability (in red when it is overdue), and an icon when the todo has a description. The size SHALL set the checkbox size, the font size and the padding of the rows on the same scale as the note list: S is the smallest, L the largest, and M is in between. For the widget's owner, activating a row outside its checkbox SHALL open the todo's dialog, as on the todos page, on top of the dashboard, without leaving it. The dashboard's address gets `?todo=<id>` as a new history entry, so going back closes the dialog, and opening that address shows the dialog too. In the dialog the owner can change the todo as far as their level on its project allows; with `read` it only shows the todo. Closing the dialog loads the dashboard's data again, so the widget shows the changes. Opening a todo isn't possible in edit mode, and a `todo` parameter is ignored for anyone who can't edit the dashboard.

#### Scenario: Open a todo
- **WHEN** Ann activates the row "Call plumber" in her todo list
- **THEN** the dialog of "Call plumber" opens on top of the dashboard, and the address is the dashboard's with `?todo=<id of Call plumber>`

#### Scenario: Close the todo dialog
- **WHEN** Ann renames "Call plumber" to "Call the plumber" in the dialog and closes it
- **THEN** she is still on the dashboard, without `todo` in the address, and the row shows "Call the plumber"

### Requirement: Ticking off in the todo list
The widget's owner SHALL be able to tick a todo off with its checkbox, with a click, a tap or the keyboard, when their level on its project is `owner` or `edit`. The todo is saved as done right away, and its row, and the rows of the subtasks set done with it, stay where they are, checked, struck through and in `muted`. Activating the checkbox again sets the todo open, and the rows of the parents opened with it show as open. The rows stay in the list until the widget's data is loaded again, for example by reloading the page. Then done todos are no longer shown. When saving fails, the checkbox returns to its previous state and the widget shows that the change couldn't be saved. For `version_conflict`, the widget shows that the todo was changed elsewhere and loads its data again. With the level `read`, the checkboxes are disabled.

#### Scenario: Tick off and keep the row
- **WHEN** Ann ticks off "Mow lawn", which has the subtask "Buy fuel", in her todo list
- **THEN** both rows stay in place, checked and struck through, and both todos are done

#### Scenario: Untick before reloading
- **WHEN** Ann then activates the checkbox of "Mow lawn" again
- **THEN** "Mow lawn" is open again and its row is no longer struck through

#### Scenario: Gone after reload
- **WHEN** Ann ticked off "Call plumber" and reloads the dashboard
- **THEN** the todo list no longer shows "Call plumber"

#### Scenario: Read-only shared project
- **WHEN** Bob's todo list shows Ann's "Home", which Ann shared with him at the level `read`
- **THEN** the checkboxes are disabled

### Requirement: Todo list empty state
A todo list without todos to show SHALL display "No open todos" / "Keine offenen Todos".

#### Scenario: Everything done
- **WHEN** every todo of the project is done
- **THEN** the widget shows "No open todos"

### Requirement: Deleted todo list project
When a todo list's project no longer exists, or the widget's owner no longer has access to it, the todo list SHALL show "This project no longer exists" / "Dieses Projekt existiert nicht mehr" to the owner. Its settings can still be opened to choose another project, and the layout can still be saved.

#### Scenario: Project deleted
- **WHEN** Ann deletes the project of a todo list and opens the dashboard
- **THEN** the todo list shows "This project no longer exists"

#### Scenario: Share removed
- **WHEN** Bob's todo list shows Ann's "Home" and Ann removes the share
- **THEN** Bob's todo list shows "This project no longer exists"

### Requirement: Todo list title
A todo list with a title SHALL show it as a heading at its top, cut off with "…" when it doesn't fit. Its heading level is that of a section's title at the same place in the layout. A todo list without a title shows no heading.

#### Scenario: With title
- **WHEN** Ann gives the todo list the title "This week"
- **THEN** the widget shows the heading "This week" above its rows

### Requirement: Todo list on public dashboards
For anyone other than the widget's owner, a todo list with "Show to other viewers" off, or whose project no longer exists or isn't accessible to its owner, SHALL be left out of the dashboard lookup response entirely, together with its todos. With the flag on, visitors get the todo list with the rows it shows, in its order, each with its depth, title, priority, due date and, with "Include subprojects" on, its project's title, and nothing else from the owner's todos: no IDs, versions, descriptions, times, sections or other todos. Like every widget's settings, the widget's own settings, including the chosen project's ID, are part of the response. For visitors, the checkboxes are shown without being interactive and rows can't be activated.

#### Scenario: Flag off
- **WHEN** a visitor opens Ann's public dashboard with a todo list whose "Show to other viewers" is off
- **THEN** the response contains no trace of the todo list or its todos, and the page doesn't show it

#### Scenario: Flag on
- **WHEN** the flag is on and a visitor opens the dashboard
- **THEN** the visitor sees the titles, priorities, due dates and nesting of the listed todos, and can't tick them off or open them

#### Scenario: Dashboard editor isn't the widget's owner
- **WHEN** Bob added a todo list with the flag on to Ann's dashboard and Ann views it
- **THEN** Ann sees the rows as a visitor does, without being able to tick them off
