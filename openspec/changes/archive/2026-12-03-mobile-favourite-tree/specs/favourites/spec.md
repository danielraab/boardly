## MODIFIED Requirements

### Requirement: Favourites page
`/favourites` SHALL require a signed-in user. It SHALL show the user's tree with folders that can be collapsed and expanded, and actions to add a folder or link to a folder and to edit and delete each node. The icon of a folder SHALL be the button that collapses and expands it: it SHALL be labelled "Collapse <name>" or "Expand <name>", report whether the folder is expanded, and show an open folder while the folder is expanded and a closed folder while it is collapsed. There SHALL be no separate expand button, and folder and link icons SHALL line up in one column. While the tree is narrower than 32rem, the actions of a row (add folder, add link, share, edit, delete) SHALL be offered in one "More actions" menu at the end of the row instead of as separate buttons; the menu SHALL only list the actions the row offers, and a row without actions SHALL show no menu button. From 32rem the actions SHALL be shown as separate buttons. The icon of a link is refreshed from its edit dialog (see "Link edit dialog"). All of its text SHALL be translated (English and German).

#### Scenario: Signed-out visitor
- **WHEN** a signed-out visitor opens `/favourites`
- **THEN** the browser shows `/login`

#### Scenario: Collapse a folder
- **WHEN** the user collapses the folder "Work"
- **THEN** the children of "Work" are hidden, and expanding it shows them again

#### Scenario: Folder icon toggles the folder
- **WHEN** the user taps the open folder icon of the expanded folder "Work"
- **THEN** the children of "Work" are hidden, the icon shows a closed folder, and the button is labelled "Expand Work"

#### Scenario: Actions in a menu on a phone
- **WHEN** the tree is shown 375px wide and the user opens "More actions for Work" on the folder "Work"
- **THEN** a menu lists "Add folder", "Add link", "Share", "Edit" and "Delete", and choosing "Edit" opens the edit dialog of "Work"

#### Scenario: Inline actions on a wide screen
- **WHEN** the tree is 800px wide
- **THEN** each row shows its actions as separate buttons and no "More actions" button

#### Scenario: Read-only row on a phone
- **WHEN** the tree of a folder shared read-only is shown 375px wide
- **THEN** its link rows show no "More actions" button

#### Scenario: No refresh action in the tree
- **WHEN** the user looks at a link row in the tree
- **THEN** the row offers move, edit and delete, but no "Refresh icon" action

#### Scenario: Refresh an icon
- **WHEN** the user chooses "Refresh icon" in the edit dialog of the link "GitHub" and the site's favicon is found
- **THEN** the dialog and the tree show the refreshed favicon, and the dialog stays open

#### Scenario: Refresh finds no icon
- **WHEN** the user chooses "Refresh icon" in the edit dialog of a link whose site has no favicon
- **THEN** the dialog shows that no icon was found, and the link keeps its icon

### Requirement: Deeply nested trees stay readable
On `/favourites`, every name in the tree SHALL stay on one line and keep a minimum width (about 6rem below the `sm` breakpoint, 8rem from it; shorter names keep their own width) and a maximum width of 24rem; a name that doesn't fit SHALL be cut off with "…", and its full text SHALL be shown as a tooltip. The action buttons of a row SHALL come after its name, link count and tags and never overlap them. When a link has more tags than fit, the tags SHALL give way before the name: the name keeps its width (up to its maximum), only the tags that fit completely are shown, and all tags are listed in a tooltip. While the tree is narrower than 32rem, a link's tags SHALL be shown on a second, smaller line under its name, starting where the name starts; from 32rem they SHALL follow the name on the same line. Each row SHALL be at least as wide as the tree; a row that needs more room SHALL be wider, and then the tree SHALL scroll horizontally on its own, while the page SHALL NOT scroll horizontally. Rows that fit SHALL keep their action buttons at the right edge of the tree. Below the `sm` breakpoint the indentation per level SHALL be half of the indentation on wider screens, and the drop indicator of drag and drop SHALL use the same indentation as the rows. Every row below the top level SHALL show a thin vertical guide line for each of its ancestor folders, running under the icon of that folder, so that the lines of a folder's descendants join into one line from the folder down to its last descendant. The guide lines SHALL not be announced to screen readers and SHALL not take part in drag and drop. Drag and drop SHALL also work while the tree is scrolled sideways.

#### Scenario: Deep nesting on a phone
- **WHEN** the tree has ten nested folders and is shown 375px wide
- **THEN** every folder name is at least partly visible, the tree can be scrolled sideways, and the page has no horizontal scrollbar

#### Scenario: Shallow tree on a phone
- **WHEN** the tree has folders three levels deep with names of 30 characters and is shown 375px wide
- **THEN** every name is shown in full on one line, every row's "More actions" button is visible, and the tree has no horizontal scrollbar

#### Scenario: Buttons don't overlap
- **WHEN** a deep folder row is wider than the tree
- **THEN** its action buttons come after its name and link count, and scrolling the tree sideways shows them

#### Scenario: Drag while scrolled
- **WHEN** the tree is scrolled sideways and the user drags a deep link onto a folder
- **THEN** the link is moved into that folder

#### Scenario: Shallow tree
- **WHEN** all rows fit into the tree's width
- **THEN** the tree has no horizontal scrollbar

#### Scenario: Very long name
- **WHEN** a link's title is 300 characters long and the page is wide
- **THEN** the title is shown at most 24rem wide on one line and ends with "…", its tags follow right after it, and hovering it shows the full title

#### Scenario: Many tags
- **WHEN** a link titled "Tagged" has twelve tags and the row is too narrow for all of them
- **THEN** "Tagged" is shown in full, as many whole tags as fit follow it, the rest are hidden, and hovering the tags lists all twelve

#### Scenario: Tags on a second line on a phone
- **WHEN** a link titled "Tagged" has the tags "news" and "daily" and the tree is shown 375px wide
- **THEN** "Tagged" is shown on the first line of the row and "news" and "daily" on a smaller second line under it

#### Scenario: Smaller indentation on phones
- **WHEN** the page is narrower than the `sm` breakpoint
- **THEN** each level is indented half as much as on a wide screen

#### Scenario: Guide lines
- **WHEN** the folder "Work" contains the folder "Tools", and "Tools" contains the link "Docs"
- **THEN** a guide line runs under the icon of "Work" past "Tools" and "Docs", and a second guide line runs under the icon of "Tools" past "Docs"
