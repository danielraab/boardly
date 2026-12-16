## ADDED Requirements

### Requirement: All todos API
`GET /api/todos` SHALL list the todos of every project the signed-in user owns and, unless `shared=false`, of every project shared with them, as `{"todos": [...]}`. Each todo has the fields of "Todos API" plus `sectionPosition` (its section's position, -1 without one), `subtaskCount` and `subtaskDoneCount`, its direct subtasks and the done ones among them. Without `done`, or with `done=open`, only open todos are listed, and with `done=all` done ones too. Without a session it responds 401.

#### Scenario: Own and shared todos
- **WHEN** Bob has "Club" with "Book room", Ann shares "Home" with "Call plumber" with him, and Bob requests `GET /api/todos`
- **THEN** the response lists "Book room" and "Call plumber"

#### Scenario: Without shared projects
- **WHEN** Bob requests `GET /api/todos?shared=false`
- **THEN** the response lists "Book room" and not "Call plumber"

#### Scenario: Subtask counts
- **WHEN** "Mow lawn" has the done subtask "Buy fuel" and the open subtask "Rake leaves", and Ann requests `GET /api/todos`
- **THEN** "Mow lawn" has `subtaskCount` 2 and `subtaskDoneCount` 1, and "Buy fuel" isn't listed

### Requirement: All todos API errors
`GET /api/todos` SHALL respond 400 with `invalid_request` for a `done` other than `open` or `all` and for a `shared` other than `true` or `false`. It SHALL list only todos of projects the user can open at the time of the request, as defined in "Access through projects" in the `todo-project-sharing` capability.

#### Scenario: Invalid parameter
- **WHEN** a client requests `GET /api/todos?done=some`
- **THEN** the server responds 400 with `invalid_request`

#### Scenario: Share removed
- **WHEN** Ann removes her share of "Home" with Bob
- **THEN** Bob's `GET /api/todos` no longer lists todos of "Home"
