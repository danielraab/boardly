# todo-projects Specification

## Purpose

Lets users organise their todos in nested projects with sections, moved and deleted with their contents, with per-user preferences such as the view of a project.

## Requirements

### Requirement: Project entity
A todo project SHALL belong to one user and have a title (1 to 200 characters after trimming), an optional colour, an optional parent project of the same user, a position among the projects with the same parent, a creation time and a time of last change. The colour is one of the note colours `red`, `orange`, `yellow`, `green`, `teal`, `blue`, `purple`, `pink` and `grey` (see "Note colour palette" in the `theming` capability). Projects SHALL nest at most 3 levels deep: a top-level project, its subprojects and their subprojects. Every change to the title, colour, parent or position SHALL set the time of last change.

#### Scenario: Minimal project
- **WHEN** Ann creates a project with only the title "Home"
- **THEN** the project is a top-level project without a colour, at the last position among her top-level projects

#### Scenario: Empty title
- **WHEN** a project is saved with a title of only spaces
- **THEN** the server responds 400 with `invalid_project`

#### Scenario: Too deep
- **WHEN** Ann has "Home/Garden/Beds" and creates a project below "Beds"
- **THEN** the server responds 400 with `invalid_project`, and no project is created

### Requirement: Moving projects
A project SHALL be movable to another parent of the same user, or to the top level, and to another position among its new siblings, together with its subprojects, sections and todos. A move that would put the project below itself or one of its subprojects, or that would make the moved subtree reach deeper than 3 levels, SHALL be rejected with 400 `invalid_project` and change nothing. The other projects with the old and the new parent SHALL keep their order and close the gap or make room.

#### Scenario: Move into another project
- **WHEN** Ann moves "Garden" with its subproject "Beds" from the top level into "Home"
- **THEN** "Home/Garden/Beds" exists, and the todos of "Garden" and "Beds" stay in their projects

#### Scenario: Move below itself
- **WHEN** Ann moves "Home" into its own subproject "Garden"
- **THEN** the server responds 400 with `invalid_project`, and nothing changes

#### Scenario: Subtree too deep
- **WHEN** Ann moves "Garden", which has the subproject "Beds", into "Work/Q1"
- **THEN** the server responds 400 with `invalid_project`, because "Beds" would be on the fourth level

### Requirement: Deleting projects
Deleting a project SHALL delete its subprojects at every depth, and all their sections and todos. The other projects with the same parent keep their order and close the gap.

#### Scenario: Delete with subprojects
- **WHEN** Ann deletes "Home", which has the subproject "Garden" with 3 todos and has 4 todos itself
- **THEN** "Home", "Garden" and all 7 todos no longer exist

### Requirement: Section entity
A section SHALL belong to one project and have a title (1 to 200 characters after trimming), a position among the project's sections, a creation time and a time of last change. A section only groups todos. It says nothing about whether they are done. A project can have any number of sections, also none. Deleting a section SHALL delete its todos with their subtasks. Deleting a project deletes its sections.

#### Scenario: New section
- **WHEN** Ann adds the section "Garden" to "Home", which has the section "Kitchen"
- **THEN** "Home" has the sections "Kitchen" and "Garden", in this order

#### Scenario: Delete a section with todos
- **WHEN** Ann deletes the section "Garden" holding "Mow lawn" with the subtask "Buy fuel"
- **THEN** the section, "Mow lawn" and "Buy fuel" no longer exist, and the project's other todos stay

### Requirement: Projects API
The server SHALL offer these endpoints to the signed-in user for their own projects, and respond 401 without a session:
- `GET /api/todo-projects` lists all of the user's projects as a flat list, ordered by parent and position, each with `id`, `parentId`, `title`, `color`, `position`, `openCount` (the number of open todos in the project itself, subtasks included, not counting subprojects), `todoCount` (the number of all its todos, counted the same way), `prefs`, `createdAt` and `updatedAt`.
- `POST /api/todo-projects` creates a project from `title`, `color` and `parentId` (`color` and `parentId` optional) at the last position among its siblings, and responds 201 with the project.
- `PATCH /api/todo-projects/{id}` changes the given fields of `title`, `color`, `parentId` and `position` and responds 200 with the project. `position` is the index among the siblings after the move, and a larger index means the last position.
- `DELETE /api/todo-projects/{id}` deletes the project as described in "Deleting projects" and responds 204.
- `GET /api/todo-projects/{id}/todos` returns the project's `sections` (each with `id`, `projectId`, `title`, `position`, `todoCount` (the number of its todos, done ones and subtasks included), `createdAt` and `updatedAt`) in their order and its `todos` as a flat list (see the `todos` capability), ordered by section, parent and position. Without the query parameter `done`, or with `done=open`, only open todos are listed. With `done=all`, done todos are listed too. Any other value responds 400 with `invalid_request`.

Sections are changed with:
- `POST /api/todo-sections` from `projectId`, `title` and an optional `position`, responding 201 with the section,
- `PATCH /api/todo-sections/{id}` with `title` and/or `position`, responding 200 with the section,
- `DELETE /api/todo-sections/{id}`, responding 204.

An unknown colour, a parent that isn't a project of the user, or a title, parent or depth that breaks the rules above responds 400 with `invalid_project`. An empty or too long section title, or a `projectId` that isn't a project of the user, responds 400 with `invalid_section`. A `position` that isn't a non-negative integer responds 400 with `invalid_request`. A project or section of another user, or one that doesn't exist, responds 404 with `not_found`.

#### Scenario: List with counts
- **WHEN** Ann's project "Home" has 3 open and 2 done todos, and its subproject "Garden" has 1 open todo
- **THEN** `GET /api/todo-projects` lists "Home" with `openCount` 3 and "Garden" with `parentId` of "Home" and `openCount` 1

#### Scenario: Reorder
- **WHEN** Ann has the top-level projects "Home", "Work" and "Club" and sends `PATCH` for "Club" with `position` 0
- **THEN** the order is "Club", "Home", "Work"

#### Scenario: Other user's project
- **WHEN** Bob requests `GET /api/todo-projects/{id}/todos` for Ann's project
- **THEN** the server responds 404 with `not_found`

#### Scenario: Done todos on request
- **WHEN** "Home" has the open "Call plumber" and the done "Buy paint", and Ann requests its todos with and without `done=all`
- **THEN** the first response lists only "Call plumber", and the second lists both

### Requirement: Project preferences
Every user SHALL have their own preferences for each project they can open, independent of other users: "Show completed" (default off). `PUT /api/todo-projects/{id}/prefs` with `{"showCompleted": <boolean>}` saves them and responds 200 with the preferences. A missing or non-boolean `showCompleted` responds 400 with `invalid_request`. Preferences are returned as `prefs` on each project of `GET /api/todo-projects`. Changing preferences doesn't change the project's time of last change.

#### Scenario: Default
- **WHEN** Ann creates "Home"
- **THEN** its `prefs` has `showCompleted` `false`

#### Scenario: Save
- **WHEN** Ann sends `PUT /api/todo-projects/{id}/prefs` with `{"showCompleted": true}` for "Home"
- **THEN** the next `GET /api/todo-projects` returns "Home" with `showCompleted` `true`, and its `updatedAt` is unchanged

### Requirement: Project view preference
The per-user preferences of a project (see "Project preferences") SHALL also hold `view`, either `list` (default) or `board`. `PUT /api/todo-projects/{id}/prefs` SHALL accept `{"showCompleted", "view"}` with at least one of them and change only the given ones. A `view` other than `list` or `board`, or a body with neither field, responds 400 with `invalid_request`. `prefs` on each project of `GET /api/todo-projects` contains `view`.

#### Scenario: Default view
- **WHEN** Ann creates "Home"
- **THEN** its `prefs` has `view` `list`

#### Scenario: Save the board view
- **WHEN** Ann sends `PUT /api/todo-projects/{id}/prefs` with `{"view": "board"}` for "Home", whose "Show completed" is on
- **THEN** "Home" has `view` `board` and `showCompleted` still `true`

#### Scenario: Unknown view
- **WHEN** a client sends `{"view": "calendar"}`
- **THEN** the server responds 400 with `invalid_request`, and the preferences are unchanged

### Requirement: All todos preferences
Every user SHALL have preferences for the all-todos view, stored on their account: `includeShared` (default `true`), `showSubtasks` (default `true`) and `showCompleted` (default `false`, the view's "Recently completed" switch). `GET /api/me` SHALL return them as `todoPrefs`. `PATCH /api/me` with `{"todoPrefs": {...}}` SHALL change only the given fields and respond 200 with the updated user.

#### Scenario: Defaults
- **WHEN** Ann signs up
- **THEN** `todoPrefs` is `{"includeShared": true, "showSubtasks": true, "showCompleted": false}`

#### Scenario: Change one
- **WHEN** Ann sends `PATCH /api/me` with `{"todoPrefs": {"showSubtasks": false}}`
- **THEN** `todoPrefs` has `showSubtasks` `false`, and `includeShared` and `showCompleted` are unchanged

### Requirement: All todos preferences validation
A `todoPrefs` in `PATCH /api/me` that isn't an object, has none of the fields `includeShared`, `showSubtasks` and `showCompleted`, or has one of them with a value that isn't a boolean SHALL be rejected with 400 and `invalid_request`, and nothing is changed.

#### Scenario: Not a boolean
- **WHEN** a client sends `{"todoPrefs": {"includeShared": "yes"}}`
- **THEN** the server responds 400 with `invalid_request`, and the preferences are unchanged

#### Scenario: No known field
- **WHEN** a client sends `{"todoPrefs": {}}`
- **THEN** the server responds 400 with `invalid_request`
