# Spec Delta

## MODIFIED Requirements

### Requirement: Category side panel
`/notes` SHALL show a side panel with "All notes" / "Alle Notizen", "Uncategorized" / "Ohne Kategorie", the user's categories as a tree with their icon, title and number of notes, "Archived" / "Archiviert" with an archive icon and its number of notes below the tree, and a "New category" / "Neue Kategorie" button. When notes are shared with the user, the panel SHALL also show, between the tree and "Archived", the root entry "Shared with me" / "Mit mir geteilt" with a share icon, and below it one entry per owner with the owner's name, or their slug when they have no name, sorted by that name, ignoring case. These entries can't be managed, and the root entry can be collapsed and expanded. Categories with subcategories can be collapsed and expanded. Choosing an entry SHALL show only its notes in the grid: "All notes" every own and shared note that isn't archived, "Uncategorized" the own notes without a category that aren't archived, a category the own notes in it and in all its subcategories at every depth that aren't archived, "Shared with me" every shared note that isn't archived, an owner's entry the notes of that owner shared with the user that aren't archived, and "Archived" every archived own and shared note; for shared notes, archived means archived for the user. Each entry's number of notes counts the same notes. The choice SHALL be part of the address (`/notes?category=<id>`, `/notes?category=none`, `/notes?category=archived`, `/notes?category=shared`, `/notes?category=shared&owner=<owner slug>`), and "All notes" is the default. An owner who shares no note with the user in the address shows the notes of "Shared with me". At phone width the side panel SHALL be a drawer that opens from a button next to the heading and closes after a choice.

#### Scenario: Filter by a parent category
- **WHEN** "Home" has 1 note and its subcategory "Garden" has 2, and Ann chooses "Home"
- **THEN** the grid shows all 3 notes, and "Home" shows the count 3

#### Scenario: Uncategorized
- **WHEN** Ann chooses "Uncategorized"
- **THEN** the grid shows only notes without a category, and the address is `/notes?category=none`

#### Scenario: Unknown category in the address
- **WHEN** Ann opens `/notes?category=doesnotexist`
- **THEN** the page shows all notes and "All notes" is chosen

#### Scenario: Drawer on a phone
- **WHEN** Ann opens `/notes` 375 px wide, opens the drawer and chooses "Work"
- **THEN** the drawer closes and the grid shows the notes of "Work"

#### Scenario: Archived notes not counted
- **WHEN** "Home" has 3 notes and one of them is archived
- **THEN** "Home" shows the count 2, and "Archived" shows the count 1

#### Scenario: Choose the archive
- **WHEN** Ann chooses "Archived" while archived notes are in "Home" and uncategorized
- **THEN** the grid shows both archived notes, and the address is `/notes?category=archived`

#### Scenario: Shared with me
- **WHEN** Ann shared "Groceries" and Carl shared "Trip" with Bob, and Bob chooses "Shared with me"
- **THEN** the grid shows "Groceries" and "Trip", the panel shows the entries "Ann" and "Carl" below "Shared with me", and the address is `/notes?category=shared`

#### Scenario: One owner
- **WHEN** Bob chooses "Ann" below "Shared with me"
- **THEN** the grid shows only "Groceries", and the address is `/notes?category=shared&owner=ann`

#### Scenario: Nothing shared
- **WHEN** no note is shared with Ann
- **THEN** her side panel has no "Shared with me" entry

### Requirement: Category badge
A note with a category SHALL show a badge with the category's icon, if any, and its title, with the category's colour as background, or `surface` with a `line` border when it has none. Its tooltip SHALL be the category's path, e.g. "Home › Garden". For a note shared with the user, the badge SHALL show only the category's title, with `surface` and a `line` border, its tooltip is the title, and it can't be activated; such a note without a category shows no badge and no "Add category" button. For the user's own notes, in the editor and on the card, activating the badge SHALL open a picker with "No category" / "Keine Kategorie" and the user's categories as a tree; choosing one SHALL change the note's category right away. In the editor, a note without a category SHALL show an "Add category" / "Kategorie hinzufügen" button in the badge's place that opens the same picker. Activating the badge on a card SHALL NOT open the note.

#### Scenario: Badge path
- **WHEN** a note is in "Garden" below "Home"
- **THEN** its badge shows "Garden" with the tooltip "Home › Garden"

#### Scenario: Change from the card
- **WHEN** Ann activates the badge "Work" on a card and chooses "Home"
- **THEN** the card shows the badge "Home", and the note stays closed

#### Scenario: Remove the category
- **WHEN** Ann activates the badge in the editor and chooses "No category"
- **THEN** the badge is replaced by "Add category"

#### Scenario: Badge of a shared note
- **WHEN** "Groceries" is in Ann's "Errands" below "Home", and Bob looks at it
- **THEN** its badge shows "Errands" without an icon or colour, with the tooltip "Errands", and activating it does nothing
