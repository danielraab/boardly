## ADDED Requirements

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
