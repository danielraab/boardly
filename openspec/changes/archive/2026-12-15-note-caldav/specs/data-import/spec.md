## MODIFIED Requirements

### Requirement: Imported notes
With `notes`, the categories of the file SHALL be imported below the import category, keeping their tree, following the bookmark import's rules for categories, and the notes into their imported categories, or into the import category when they have none. Duplicate notes are skipped by the bookmark import's rules for duplicate notes. Each note keeps its title, icon, colour, content, pinned and archived flags, creation and change time, and journal start. A note with `calendar` keeps its stored calendar data, its UID unless the user already has a note with that UID, and its resource name. Otherwise it gets its new ID as UID or `<new id>.ics` as resource name. A note without `calendar` gets its new ID as UID and `<new id>.ics` as resource name. A journal start the server would reject is imported as none. Each category keeps its title, icon and colour.

#### Scenario: Category tree kept
- **WHEN** an export has the category "Work" with the subcategory "Projects" holding the note "Plan", imported into the top level
- **THEN** "Work/Projects" exists and holds "Plan"

#### Scenario: Pinned and archived kept
- **WHEN** an export has a pinned note and an archived note
- **THEN** the imported notes are pinned and archived

#### Scenario: Calendar data kept
- **WHEN** an export has the note "Standup" with the journal start 2026-12-15 and `calendar` with the UID `abc`, and Bob imports it with `parts` `notes`
- **THEN** Bob's "Standup" has the journal start 2026-12-15, the UID `abc` and the stored calendar data

#### Scenario: UID already used
- **WHEN** Ann imports her own export, which has "Standup" with the UID `abc`, into her account
- **THEN** the imported "Standup" gets its new ID as UID and keeps the stored calendar data
