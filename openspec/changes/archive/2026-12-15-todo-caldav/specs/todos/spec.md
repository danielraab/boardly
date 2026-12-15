## ADDED Requirements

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

## MODIFIED Requirements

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
