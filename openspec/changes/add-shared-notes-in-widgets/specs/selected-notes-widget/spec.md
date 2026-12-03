# Spec Delta

## MODIFIED Requirements

### Requirement: Adding notes
The settings dialog SHALL offer an "Add a note…" / "Notiz hinzufügen …" search field over the owner's notes and the notes shared with them that aren't in the list yet, archived ones included, with the owner's own archived flag for shared notes. A shared note's result SHALL show a share icon and its owner's name. Each result SHALL show the note's icon, its display title (see "Display title" in the `notes` capability) and, if it has a category, the category's path (e.g. "Home › Garden"). An archived note's result SHALL show an archive icon with the tooltip "Archived" / "Archiviert" and be dimmed. Typing filters the results to notes whose display title or category path contains the typed text, ignoring case and accents. Results are ordered by display title, with untitled notes without text last. Choosing a result, with the pointer or the keyboard, adds the note at the end of the list and removes it from the results. When no note matches, the results show "No matching notes" / "Keine passenden Notizen".

#### Scenario: Search
- **WHEN** Ann types "plum" and she has the notes "Plumber" in "Home" and "Groceries"
- **THEN** the results show "Plumber" with "Home", and not "Groceries"

#### Scenario: Search by category
- **WHEN** Ann types "garden" and "Roses" is in "Home › Garden"
- **THEN** the results show "Roses"

#### Scenario: Archived note in the search
- **WHEN** Ann's note "Old plan" is archived and not in the list
- **THEN** its result shows the archive icon with the tooltip "Archived" and is dimmed

#### Scenario: Add a note
- **WHEN** Ann chooses "Plumber" from the results while the list holds "Groceries"
- **THEN** the list holds "Groceries", "Plumber" in this order, and "Plumber" is no longer offered

#### Scenario: Limit reached
- **WHEN** the list holds 100 notes
- **THEN** the search field is disabled and says that at most 100 notes can be selected

#### Scenario: Add a shared note
- **WHEN** Ann shared "Groceries" with Bob and Bob chooses it in the search of his selected notes
- **THEN** the list holds "Groceries" with a share icon
