## ADDED Requirements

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
