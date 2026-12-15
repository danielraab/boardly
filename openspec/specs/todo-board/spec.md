# todo-board Specification

## Purpose

Shows a project as a kanban board with one column per section, where cards and columns can be dragged to move todos between sections and reorder the sections.

## Requirements

### Requirement: View switch
The header of a project on `/todos/<projectId>` SHALL show a switch with "List" / "Liste" and "Board" / "Board" that shows the user's current view of the project. Choosing one SHALL show that view right away and save it as the user's `view` preference of the project, so that the project opens in it next time, on every device. A failed save shows a message and keeps the chosen view for the page's lifetime.

#### Scenario: Switch to the board
- **WHEN** Ann chooses "Board" on "Home"
- **THEN** "Home" is shown as a board, and it opens as a board when she opens it again on her phone

#### Scenario: Other projects keep their view
- **WHEN** Ann chose "Board" on "Home" and opens "Work"
- **THEN** "Work" is shown in its own view, the list by default

### Requirement: Board columns
The board SHALL show one column per section of the project, in section order, and before them a column "No section" / "Ohne Abschnitt" for the todos without a section. The "No section" column is shown only when it has todos, done ones counting only while "Show completed" is on, or when the project has no sections. Each column has a header with its title and the number of open cards in it, and every section column has a menu with "Rename" / "Umbenennen" and "Delete" / "Löschen", with the same confirmation as in the list view. Each column ends with "Add todo" / "Todo hinzufügen", which opens the quick add form (see "Quick add" in the `todo-page` capability) in that column. After the last column, an "Add section" / "Abschnitt hinzufügen" column opens a title field and adds the section at the end. Columns are of equal width and the board scrolls horizontally. On screens narrower than the mobile breakpoint, each column is most of the screen wide and scrolling stops at each column.

#### Scenario: Columns in order
- **WHEN** "Home" has "Call plumber" without a section and the sections "Kitchen" and "Garden"
- **THEN** the board shows the columns "No section", "Kitchen" and "Garden", in this order

#### Scenario: No empty "No section" column
- **WHEN** every todo of "Home" is in a section
- **THEN** the board shows no "No section" column

#### Scenario: Project without sections
- **WHEN** "Errands" has no sections and no todos
- **THEN** the board shows an empty "No section" column with "Add todo" and the "Add section" column

#### Scenario: Add a section
- **WHEN** Ann activates "Add section" and types "Bathroom" and presses Enter
- **THEN** a column "Bathroom" appears after "Garden" and the section exists

### Requirement: Board cards
Each top-level todo SHALL be a card in the column of its section, in its order. Subtasks are not cards. A card shows the checkbox in the colour of its priority, the title, the due date as in the list view, an icon when the todo has a description, and, when it has subtasks, the number of done and all subtasks at every depth below it ("1/3"). Done cards are shown only while "Show completed" is on, struck through and in `muted`, at their place. Activating a card outside its checkbox opens the todo dialog (see "Todo dialog" in the `todo-page` capability).

#### Scenario: Subtasks as a badge
- **WHEN** "Mow lawn" in "Garden" has the subtasks "Buy fuel" (done), "Sharpen blade" and its subtask "Find file"
- **THEN** the "Garden" column shows one card "Mow lawn" with "1/3", and no card for the subtasks

#### Scenario: Open a card
- **WHEN** Ann activates the card "Mow lawn"
- **THEN** the todo dialog of "Mow lawn" opens and the URL has `?todo=<id>`

### Requirement: Completing on the board
A card's checkbox SHALL set the todo done, or open, as on the list view, including showing the change for 2 seconds before hiding a done card when "Show completed" is off, the "Undo" message, the subtask badge updating to the server's result, and the messages when saving fails (see "Completing on the page" in the `todo-page` capability).

#### Scenario: Complete a card
- **WHEN** Ann ticks the card "Mow lawn" with "Show completed" off
- **THEN** the card shows as done, disappears after 2 seconds, and a message offers "Undo"

### Requirement: Moving cards
Cards SHALL be draggable to another place in their column and into another column. Dropping a card in another column moves the todo with all its subtasks into that column's section, or into no section for "No section", at the place of the drop. On touch screens, a card is dragged after pressing and holding it, so that the board can still be scrolled. The board scrolls horizontally while a card is dragged near its edge. With a card's handle focused, Space picks it up, the up and down arrows move it within the column, the left and right arrows move it to the same place in the neighbouring column, Space drops it and Escape cancels. Every move is announced to screen readers with the column and position. After a drop, the project's todos are loaded again. When saving the move fails, the card returns to its place and a message says that the todo couldn't be moved, or that it was changed elsewhere for `version_conflict`.

#### Scenario: Drag to another column
- **WHEN** Ann drags "Mow lawn", which has the subtask "Buy fuel", from "Garden" to the top of "Kitchen"
- **THEN** "Mow lawn" is the first card in "Kitchen", and "Buy fuel" is in "Kitchen" too

#### Scenario: Keyboard move
- **WHEN** Ann focuses the handle of "Call plumber" in "No section", presses Space, the right arrow and Space
- **THEN** "Call plumber" is in the first section column, at the same position it had

#### Scenario: Move with hidden done cards
- **WHEN** "Kitchen" has the cards "Tiles", the hidden done "Paint" and "Sink", and Ann drops a card between "Tiles" and "Sink"
- **THEN** the card is placed right after "Tiles" in the section's order

### Requirement: Moving columns
Section columns SHALL be draggable by their header to another place among the section columns, which changes the order of the project's sections in the list view too. The "No section" and "Add section" columns can't be moved, and nothing can be dropped before "No section" or after "Add section". With a column header's handle focused, Space picks it up, the left and right arrows move it, Space drops it and Escape cancels.

#### Scenario: Reorder columns
- **WHEN** Ann drags "Garden" before "Kitchen"
- **THEN** the board shows "Garden" before "Kitchen", and so does the list view
