# Spec Delta

## MODIFIED Requirements

### Requirement: Recent notes shown
A recent notes widget SHALL show the owner's notes of every category and uncategorized, and the notes shared with the owner, archived ones included, with the owner's own pinned and archived flags for shared notes, at most as many as its number of notes. Pinned notes SHALL come first; pinned and unpinned notes are each ordered newest first by the chosen time: with "Added" by creation time, which for a shared note is when it was created, not when it was shared, with "Last changed" by time of last change. Notes with the same time are ordered by their ID. The number of notes applies after this order. With a number of days N, only notes whose chosen time is within the last N × 24 hours are shown. The list always shows the current notes.

#### Scenario: Newest added first
- **WHEN** Ann created "Groceries" three days ago and "Plumber" yesterday, the sort is "Added" and the number of notes is 10
- **THEN** the widget shows "Plumber" and then "Groceries"

#### Scenario: Last changed
- **WHEN** Ann created "Groceries" three days ago, created "Plumber" yesterday, changed "Groceries" an hour ago, and the sort is "Last changed"
- **THEN** the widget shows "Groceries" and then "Plumber"

#### Scenario: Count limit
- **WHEN** Ann has 15 notes and the number of notes is 5
- **THEN** the widget shows the 5 newest notes by the chosen time

#### Scenario: Day limit
- **WHEN** the sort is "Added", the number of days is 7, and Ann created 3 notes in the last 7 days and 20 before
- **THEN** the widget shows only those 3 notes

#### Scenario: Old note changed recently
- **WHEN** the number of days is 7, and a note was created a month ago and changed yesterday
- **THEN** a widget sorted by "Last changed" shows it, and one sorted by "Added" doesn't

#### Scenario: Pinned first
- **WHEN** the sort is "Added", Ann created "Groceries" three days ago and pinned it, and created "Plumber" yesterday
- **THEN** the widget shows "Groceries" and then "Plumber"

#### Scenario: Pinned note outside the day limit
- **WHEN** the sort is "Added", the number of days is 7, and a pinned note was created a month ago
- **THEN** the widget doesn't show it

#### Scenario: Archived note shown
- **WHEN** "Old plan" is archived and among the newest notes
- **THEN** the widget shows it with the archived mark

#### Scenario: Shared note by creation time
- **WHEN** Ann created "Groceries" a month ago and shared it with Bob today, and Bob's recent notes widget sorts by "Added" with 7 days
- **THEN** "Groceries" isn't shown
