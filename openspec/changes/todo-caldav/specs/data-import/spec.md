## MODIFIED Requirements

### Requirement: Imported todos
With `todos`, the todo projects of the file SHALL be added with their tree below the user's top-level projects, after the existing ones, with their sections and todos. Projects are always added as new projects, also when the user already has one with the same title, and todos are never skipped as duplicates. Each project keeps its title, colour and order, each section its title and order, and each todo its title, description, priority, due date, done flag, completion time, section, parent, order, and creation and change time. Every imported todo starts with version 1. A todo with `calendar` keeps its stored calendar data, its UID unless the user already has a todo with that UID, and its resource name unless its project already has a resource with that name. Otherwise it gets its new ID as UID or `<new id>.ics` as resource name. A todo without `calendar` gets its new ID as UID and `<new id>.ics` as resource name. A todo whose parent or section isn't in the file is imported at the top level of its project or in no section. A project that would be deeper than 3 levels, or a todo that would be deeper than 5 levels, is imported at the deepest allowed level instead. A description the server would reject is imported as no description, and a due date it would reject as no due date. Widgets of imported dashboards that refer to an imported project refer to the new project, as described in "References between imported items".

#### Scenario: Project tree kept
- **WHEN** an export has the project "Home" with the subproject "Garden", whose section "Spring" holds "Mow lawn" with the subtask "Buy fuel", and is imported with `parts` `todos`
- **THEN** "Home/Garden" exists after Ann's other top-level projects, with the section "Spring", "Mow lawn" in it, and "Buy fuel" as its subtask

#### Scenario: Imported twice
- **WHEN** Ann imports the same export with `parts` `todos` twice
- **THEN** she has two projects "Home", each with its own todos

#### Scenario: Done todo kept
- **WHEN** an export has a done todo completed on 2026-12-01
- **THEN** the imported todo is done with that completion time

#### Scenario: Export of version 4
- **WHEN** the user imports a version 4 document, which has no `todoProjects`, with `parts` `todos,notes`
- **THEN** the response is `200`, the notes are imported and no project is added

#### Scenario: Calendar data kept
- **WHEN** an export has "Water plants" with `calendar` holding the UID `a1b2` and an `RRULE`, and Ann has no todo with that UID
- **THEN** the imported "Water plants" has the UID `a1b2`, is recurring, and returns the `RRULE` over CalDAV

#### Scenario: UID already used
- **WHEN** Ann imports her own export into the same account
- **THEN** the imported todos get new UIDs, and her existing todos keep theirs
