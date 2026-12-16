# todos Specification

## Purpose

Defines a todo: its title, Markdown-like description, due date, priority, subtasks and done state, and how todos are completed, moved, deleted and served through the API.

## Requirements

### Requirement: Todo entity
A todo SHALL belong to one project and have a title (1 to 500 characters after trimming, without line breaks), an optional description, a priority, an optional due date, a done flag, the time it was completed (only while it is done), an optional section of its project, an optional parent todo, a position among its siblings, a version, a creation time and a time of last change. The priority is `urgent`, `high`, `normal` or `low`, and `normal` when none is given. The version starts at 1 and goes up by one with every change of the todo's own fields, its done flag, its project, section or parent. Every such change SHALL set the time of last change. A change of its position among unchanged siblings, made by the server to close a gap or make room, SHALL NOT change the version.

#### Scenario: Minimal todo
- **WHEN** Ann creates the todo "Call plumber" in "Home"
- **THEN** it has no description, the priority `normal`, no due date, isn't done, has no section and no parent, and has version 1

#### Scenario: Title with a line break
- **WHEN** a todo is saved with the title "Call\nplumber"
- **THEN** the server responds 400 with `invalid_todo`

#### Scenario: Unknown priority
- **WHEN** a todo is saved with the priority `p1`
- **THEN** the server responds 400 with `invalid_todo`

### Requirement: Due date
A todo's due date SHALL be either missing or `{"date", "time", "timeZone"}`: `date` a calendar date `YYYY-MM-DD`, `time` either `null` or a wall-clock time `HH:MM` (24 hours), and `timeZone` either `null` or an IANA time zone name such as `Europe/Vienna`. A `timeZone` SHALL only be given together with a `time`. A time without a time zone is a floating time: the same wall-clock time in whatever zone the user is. A due date SHALL be stored as given, without converting it to another zone. A missing `time` or `timeZone` field means `null`.

#### Scenario: Date only
- **WHEN** Ann sets the due date of "Call plumber" to `{"date": "2026-12-24"}`
- **THEN** the todo's due date is `{"date": "2026-12-24", "time": null, "timeZone": null}`

#### Scenario: Time with zone
- **WHEN** Ann sets the due date to 24 December 2026, 18:00 in `Europe/Vienna`
- **THEN** the todo returns `{"date": "2026-12-24", "time": "18:00", "timeZone": "Europe/Vienna"}`

#### Scenario: Zone without time
- **WHEN** a todo is saved with `{"date": "2026-12-24", "timeZone": "Europe/Vienna"}`
- **THEN** the server responds 400 with `invalid_todo`

#### Scenario: Unknown zone
- **WHEN** a todo is saved with the time zone `Mars/Olympus`
- **THEN** the server responds 400 with `invalid_todo`

### Requirement: Description document
A todo's description SHALL be a document in the note document format (see "Document format" in the `note-document` capability) that uses only paragraphs, headings, quotes, code, dividers, and bullet and ordered lists, with all inline content. The server SHALL reject a description with 400 `invalid_document` when the note document validation would reject it, when it contains a task list, an attachment or a location, or when it is larger than 64 KB in its JSON form. A description without any text is stored as no description.

#### Scenario: Formatted description
- **WHEN** Ann saves "Call plumber" with a description of a heading "Notes" and a bullet list "kitchen sink", "bathroom"
- **THEN** `GET /api/todos/{id}` returns that description with `v: 1`

#### Scenario: Task list in a description
- **WHEN** a todo is saved with a description that contains a task list
- **THEN** the server responds 400 with `invalid_document`

#### Scenario: Empty description
- **WHEN** a todo is saved with a description of one empty paragraph
- **THEN** the todo has no description

### Requirement: Subtasks
A todo with a parent is a subtask. The parent SHALL be a todo of the same project, and a subtask SHALL always be in the same section as its parent, or in no section when its parent is in none. Todos SHALL nest at most 5 levels deep: a top-level todo and 4 levels of subtasks. A todo can't be its own parent or the parent of one of its ancestors. A create or a change that breaks one of these rules SHALL be rejected with 400 `invalid_todo` and change nothing.

#### Scenario: Subtask takes its parent's section
- **WHEN** Ann adds the subtask "Buy fuel" to "Mow lawn" in the section "Garden" without a `sectionId`
- **THEN** "Buy fuel" is in "Garden"

#### Scenario: Subtask in another section
- **WHEN** a subtask of "Mow lawn" in "Garden" is saved with the `sectionId` of "Kitchen"
- **THEN** the server responds 400 with `invalid_todo`

#### Scenario: Too deep
- **WHEN** a todo is already on the fifth level and Ann adds a subtask to it
- **THEN** the server responds 400 with `invalid_todo`

#### Scenario: Parent in another project
- **WHEN** a todo of "Home" is saved with a parent in "Work"
- **THEN** the server responds 400 with `invalid_todo`

### Requirement: Completing todos
Setting a todo done SHALL also set every open todo below it done, and setting a todo open SHALL also set every done todo above it open, so that a done todo never has an open subtask, apart from recurring todos (see "Recurring todos"), which a cascade leaves as they are. A todo that becomes done gets the current time as the time it was completed, and a todo that becomes open loses it. Setting an open todo open or a done todo done changes nothing. Setting a todo open leaves its done subtasks done.

#### Scenario: Complete a parent
- **WHEN** Ann sets "Mow lawn" done, which has the open subtasks "Buy fuel" and "Sharpen blade"
- **THEN** all three are done with the same completion time, and each one's version went up

#### Scenario: Reopen a subtask
- **WHEN** "Mow lawn" and its subtask "Buy fuel" are done and Ann sets "Buy fuel" open
- **THEN** "Buy fuel" and "Mow lawn" are open

#### Scenario: Reopen a parent
- **WHEN** "Mow lawn" and its subtasks are done and Ann sets "Mow lawn" open
- **THEN** "Mow lawn" is open, and its subtasks stay done

#### Scenario: Recurring subtask left open
- **WHEN** Ann sets "Garden chores" done, which has the open subtasks "Weed beds" and the recurring "Water plants"
- **THEN** "Garden chores" and "Weed beds" are done, and "Water plants" stays open

### Requirement: Moving todos
A todo SHALL be movable to another project of the same user, another section, another parent or another position among its siblings, together with all its subtasks. The subtasks keep their parents and order, and they get the todo's new project and section. Siblings are the todos with the same project, the same parent and, for top-level todos, the same section. The other siblings at the old and the new place keep their order and close the gap or make room. Moving a todo into another project without a `sectionId` puts it in no section there. Giving a subtask a `sectionId` without moving it to the top level is rejected as in "Subtasks". A move that breaks a rule of "Subtasks" for the moved todo or any of its subtasks SHALL be rejected with 400 `invalid_todo` and change nothing.

#### Scenario: Move to another project
- **WHEN** Ann moves "Mow lawn" with the subtask "Buy fuel" from "Home" to "Garden"
- **THEN** both are in "Garden", in no section, and "Buy fuel" is still a subtask of "Mow lawn"

#### Scenario: Indent
- **WHEN** "Buy fuel" is the top-level todo right below "Mow lawn" and Ann makes it a subtask of "Mow lawn"
- **THEN** "Buy fuel" is the last subtask of "Mow lawn" and in its section

#### Scenario: Move into its own subtask
- **WHEN** Ann makes "Mow lawn" a subtask of its own subtask "Buy fuel"
- **THEN** the server responds 400 with `invalid_todo`, and nothing changes

### Requirement: Deleting todos
Deleting a todo SHALL delete all its subtasks at every depth. The other siblings keep their order and close the gap.

#### Scenario: Delete with subtasks
- **WHEN** Ann deletes "Mow lawn" with the subtasks "Buy fuel" and "Sharpen blade"
- **THEN** all three no longer exist

### Requirement: Todos API
The server SHALL offer these endpoints to the signed-in user for the todos of their own projects, and respond 401 without a session:
- `POST /api/todos` creates a todo from `projectId`, `title` and the optional `sectionId`, `parentId`, `position`, `description`, `priority`, `due` and `done`, and responds 201 with the todo. Without a `position`, the todo is added at the end of its siblings.
- `GET /api/todos/{id}` returns one todo.
- `PATCH /api/todos/{id}` changes the given fields of `title`, `description`, `priority`, `due`, `done`, `projectId`, `sectionId`, `parentId` and `position`. The body SHALL contain the `version` the change is based on. When it isn't the todo's current version, the server responds 409 with `version_conflict` and changes nothing. It responds 200 with `todo`, the changed todo, and `changed`, every other todo whose version went up through the change, such as subtasks set done.
- `DELETE /api/todos/{id}` deletes the todo as in "Deleting todos" and responds 204.

A todo is returned with `id`, `projectId`, `sectionId`, `parentId`, `position`, `title`, `description` (the document or `null`), `priority`, `due` (as in "Due date", or `null`), `done`, `completedAt` (or `null`), `version`, `createdAt` and `updatedAt`. `description` `null` and `due` `null` in a request remove them, and `sectionId` and `parentId` `null` move the todo to no section and to the top level. A title, priority, due date, done flag, project, section or parent that breaks the rules above responds 400 with `invalid_todo`, an invalid description 400 with `invalid_document`, and a missing or non-integer `version` 400 with `invalid_request`. A todo of another user, or one that doesn't exist, responds 404 with `not_found`.

#### Scenario: Create with due date
- **WHEN** Ann sends `POST /api/todos` with the `projectId` of "Home", the title "Call plumber", the priority `urgent` and the due date `{"date": "2026-12-24"}`
- **THEN** the server responds 201 with the todo, version 1, `done` `false` and `completedAt` `null`

#### Scenario: Stale version
- **WHEN** a todo has version 3 and a `PATCH` with `version: 2` arrives
- **THEN** the server responds 409 with `version_conflict`, and the todo is unchanged

#### Scenario: Completed with subtasks
- **WHEN** Ann sends `PATCH` with `done: true` for "Mow lawn", which has the open subtask "Buy fuel"
- **THEN** the response's `todo` is "Mow lawn" with `done` `true`, and `changed` contains "Buy fuel" with `done` `true` and its new version

#### Scenario: Other user's todo
- **WHEN** Bob sends `PATCH /api/todos/{id}` for one of Ann's todos
- **THEN** the server responds 404 with `not_found`

### Requirement: Calendar data of todos
Every todo SHALL have a UID (1 to 255 characters), unique among the todos of its project's owner, and a resource name (1 to 255 characters), unique in its project, for CalDAV (see the `caldav-api` capability). A todo created in Boardly gets its ID as UID and `<id>.ics` as resource name. A todo created through CalDAV keeps the UID and resource name the client gave it. A todo can also hold calendar data stored as received from a client (see "Properties kept as received" in the `caldav-api` capability). Changes in Boardly keep both, apart from the exceptions listed there. The todos API SHALL return `uid` and `recurring` with every todo, and doesn't accept them in requests.

#### Scenario: Todo made on the web
- **WHEN** Ann creates "Call plumber" on the web
- **THEN** its `uid` equals its `id`, and `recurring` is `false`

### Requirement: Recurring todos
A todo whose stored calendar data has an `RRULE` or `RDATE` SHALL be recurring. Boardly doesn't compute its occurrences. A `PATCH /api/todos/{id}` that changes `done` of a recurring todo SHALL respond 409 with `recurring_todo` and change nothing. Other changes, moving and deleting work as for every todo. Wherever a todo can be ticked off, on the list view, the board, in the todo dialog and in the todo list widget, a recurring todo SHALL show a "Repeats" / "Wiederholt sich" icon next to its title, and its checkbox SHALL be disabled with the tooltip "Repeats in another app. Tick it off there." / "Wiederholt sich in einer anderen App. Hake es dort ab.". Through CalDAV, clients can change it as they like.

#### Scenario: Can't tick off a recurring todo
- **WHEN** "Water plants" came from Tasks.org with `RRULE:FREQ=DAILY` and Ann sends `PATCH` with `done: true`
- **THEN** the server responds 409 with `recurring_todo`, and "Water plants" stays open

#### Scenario: Shown as repeating
- **WHEN** Ann opens the project with "Water plants" on the web
- **THEN** its row shows the "Repeats" icon and a disabled checkbox with the tooltip

#### Scenario: Completed in the client
- **WHEN** Tasks.org completes today's "Water plants" and sends the VTODO with the next `DUE`
- **THEN** Boardly shows "Water plants" open with the new due date

### Requirement: All todos API
`GET /api/todos` SHALL list the todos of every project the signed-in user owns and, unless `shared=false`, of every project shared with them, as `{"todos": [...]}`. Each todo has the fields of "Todos API" plus `sectionPosition` (its section's position, -1 without one), `subtaskCount` and `subtaskDoneCount`, its direct subtasks and the done ones among them. Without `done`, or with `done=open`, only open todos are listed. With `done=recent`, the done todos completed in the 7 days before the request are listed too; older done todos, and done todos without a completion time, never are. There is no way to list all done todos of all projects at once, so the response stays bounded however long the user keeps their todos. Without a session it responds 401.

#### Scenario: Own and shared todos
- **WHEN** Bob has "Club" with "Book room", Ann shares "Home" with "Call plumber" with him, and Bob requests `GET /api/todos`
- **THEN** the response lists "Book room" and "Call plumber"

#### Scenario: Without shared projects
- **WHEN** Bob requests `GET /api/todos?shared=false`
- **THEN** the response lists "Book room" and not "Call plumber"

#### Scenario: Recently completed
- **WHEN** Ann completed "Buy paint" 2 days ago and "Fix fence" 10 days ago, and requests `GET /api/todos?done=recent`
- **THEN** the response lists her open todos and "Buy paint", and not "Fix fence"

#### Scenario: Subtask counts
- **WHEN** "Mow lawn" has the done subtask "Buy fuel" and the open subtask "Rake leaves", and Ann requests `GET /api/todos`
- **THEN** "Mow lawn" has `subtaskCount` 2 and `subtaskDoneCount` 1, and "Buy fuel" isn't listed

### Requirement: All todos API errors
`GET /api/todos` SHALL respond 400 with `invalid_request` for a `done` other than `open` or `recent` and for a `shared` other than `true` or `false`. It SHALL list only todos of projects the user can open at the time of the request, as defined in "Access through projects" in the `todo-project-sharing` capability.

#### Scenario: Invalid parameter
- **WHEN** a client requests `GET /api/todos?done=some`
- **THEN** the server responds 400 with `invalid_request`

#### Scenario: Share removed
- **WHEN** Ann removes her share of "Home" with Bob
- **THEN** Bob's `GET /api/todos` no longer lists todos of "Home"
