# Spec Delta

## MODIFIED Requirements

### Requirement: Note list settings
The widget kind "Note list" / "Notizliste" SHALL have a category, "Include subcategories" / "Unterkategorien einbeziehen" (default on), a sort ("Sort" / "Sortierung" with the choices "Last changed" / "Zuletzt geändert" (default), "Added" / "Hinzugefügt" and "Alphabetical" / "Alphabetisch"), a maximum number of notes ("Number of notes" / "Anzahl Notizen", an integer from 1 to 100, default 10, always required), an optional title (at most 200 characters after trimming; empty means none), a size (`S`, `M` or `L`, default `M`) and "Show to other viewers" / "Anderen Betrachtern zeigen" (default off), besides the common width. The settings dialog SHALL offer as the category "All notes" / "Alle Notizen", "Uncategorized" / "Ohne Kategorie" every category of the owner as a tree, and, under "Shared with me" / "Mit mir geteilt", the categories shared with the owner as trees below their owners' names, and it can't be confirmed without a category or with a number of notes outside 1–100. "Include subcategories" SHALL only be changeable when a category of the tree is chosen. Next to "Show to other viewers", the dialog SHALL say that visitors then see the titles of the listed notes. A layout with a note list without a category, with a category ID longer than an ID can be, with a sort other than `updated`, `created` or `title`, with a missing or out-of-range number of notes, with a title longer than 200 characters, or with a size other than `S`, `M` or `L`, is rejected with 400 and `invalid_layout`. The category doesn't have to exist when the layout is saved.

#### Scenario: Add a note list
- **WHEN** Ann picks "Note list" in the widget picker
- **THEN** its settings dialog opens with no category chosen, "Include subcategories" on, the sort "Last changed", 10 notes, no title, size M and "Show to other viewers" off, and it can't be confirmed until she picks a category

#### Scenario: Subcategories for All notes
- **WHEN** Ann chooses "All notes" or "Uncategorized" as the category
- **THEN** "Include subcategories" can't be changed

#### Scenario: Invalid sort
- **WHEN** a layout is saved with a note list whose sort is `oldest`
- **THEN** the server responds 400 with `invalid_layout`

#### Scenario: Invalid count
- **WHEN** a layout is saved with a note list whose number of notes is 0 or 101
- **THEN** the server responds 400 with `invalid_layout`

#### Scenario: Shared category offered
- **WHEN** Ann shared "Errands" with Bob and Bob opens the category setting of a new note list
- **THEN** it offers his categories and, under "Shared with me", "Errands" below "Ann"

### Requirement: Note list notes shown
A note list SHALL show, at most as many as its number of notes:
- with "All notes", every note of the owner and every note shared with them;
- with "Uncategorized", the owner's own notes without a category;
- with a category and "Include subcategories" on, the notes in the category and in all its subcategories at every depth;
- with a category and "Include subcategories" off, only the notes directly in the category.

Archived notes are included; for shared notes, pinned and archived are the owner's own flags. Pinned notes SHALL come first, and the sort SHALL set the order of pinned and of unpinned notes: "Last changed" by time of last change, newest first; "Added" by creation time, newest first; "Alphabetical" by display title (see "Display title" in the `notes` capability), ignoring case and accents, with untitled notes without text ("Untitled note") last. Notes with the same time or text are ordered by their ID. The number of notes applies after sorting. The list always shows the current notes.

#### Scenario: With subcategories
- **WHEN** "Home" has the note "Plumber" and its subcategory "Garden" has "Roses", "Include subcategories" is on and the category is "Home"
- **THEN** the note list shows "Plumber" and "Roses"

#### Scenario: Without subcategories
- **WHEN** the same note list has "Include subcategories" off
- **THEN** it shows only "Plumber"

#### Scenario: Uncategorized
- **WHEN** the category is "Uncategorized"
- **THEN** the note list shows only notes without a category

#### Scenario: Alphabetical
- **WHEN** the category contains "zoo", "Ärzte" and an untitled note whose content starts with "beta", and the sort is "Alphabetical"
- **THEN** the note list shows "Ärzte", "beta", "zoo"

#### Scenario: Count limit
- **WHEN** the category has 15 notes, the sort is "Last changed" and the number of notes is 5
- **THEN** the note list shows the 5 most recently changed of them

#### Scenario: Pinned first
- **WHEN** the sort is "Alphabetical", the category contains "Ärzte" and "zoo", and "zoo" is pinned
- **THEN** the note list shows "zoo" and then "Ärzte"

#### Scenario: Pinned note of another category
- **WHEN** the category is "Home" and "Groceries" in "Work" is pinned
- **THEN** the note list doesn't show "Groceries"

#### Scenario: Pinned within the count
- **WHEN** the sort is "Last changed", the number of notes is 5, and the category has 15 notes, one of them pinned and changed a year ago
- **THEN** the note list shows the pinned note first and then the 4 most recently changed of the others

#### Scenario: All notes with shared notes
- **WHEN** Ann shared "Groceries" with Bob and Bob's note list shows "All notes"
- **THEN** it shows Bob's notes and "Groceries", with the share icon
