## ADDED Requirements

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
