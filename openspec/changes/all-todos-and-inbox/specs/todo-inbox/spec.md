# Spec Delta

## Purpose

The inbox: one of the user's own todo projects, marked as the place where captured todos land when no project is chosen, such as from the all-todos view, the todo list widget with all projects, or the share page.

## ADDED Requirements

### Requirement: Inbox project
Every user SHALL have at most one inbox, one of their own todo projects, stored on their account. `GET /api/me` SHALL return it as `inboxProjectId`, or `null` when none is set. A project shared with the user can't be their inbox. When the inbox project is deleted, the setting SHALL be cleared. Marking another project as the inbox replaces the previous one.

#### Scenario: No inbox by default
- **WHEN** Ann signs up
- **THEN** `GET /api/me` returns `inboxProjectId` `null`

#### Scenario: Replace the inbox
- **WHEN** "Home" is Ann's inbox and she marks "Errands" as the inbox
- **THEN** `inboxProjectId` is the ID of "Errands", and "Home" is no longer the inbox

#### Scenario: Inbox deleted
- **WHEN** Ann deletes "Errands", her inbox
- **THEN** `inboxProjectId` is `null`

#### Scenario: Parent of the inbox deleted
- **WHEN** "Errands", Ann's inbox, is a subproject of "Home" and Ann deletes "Home"
- **THEN** `inboxProjectId` is `null`

### Requirement: Inbox validation
`PATCH /api/me` with `{"inboxProjectId": ...}` SHALL accept the ID of a project the user owns, or `null` to clear the setting. An ID that isn't a project the user owns (unknown, another user's, or one only shared with the user) or a value that isn't a string or `null` SHALL be rejected with 400 and `error.code` `invalid_project`, and the setting stays unchanged. On success it responds 200 with the updated user.

#### Scenario: Shared project refused
- **WHEN** Ann shared "Home" with Bob at the level `edit`, and Bob sends `PATCH /api/me` with the ID of "Home" as `inboxProjectId`
- **THEN** the server responds 400 with `invalid_project`, and Bob's inbox is unchanged

#### Scenario: Clear
- **WHEN** Ann sends `PATCH /api/me` with `{"inboxProjectId": null}`
- **THEN** the server responds 200 and `inboxProjectId` is `null`

### Requirement: Marking the inbox on the todos page
The menu of each of the user's own projects on the todos page SHALL offer "Set as inbox" / "Als Eingang festlegen", or "Remove as inbox" / "Nicht mehr als Eingang" on the inbox. Projects shared with the user don't offer either. The inbox SHALL show an inbox icon in front of its title in the side panel, in place of its colour dot, with the accessible name "Inbox" / "Eingang". A failed save shows a message and keeps the previous inbox.

#### Scenario: Set as inbox
- **WHEN** Ann chooses "Set as inbox" on "Errands"
- **THEN** "Errands" shows the inbox icon in the side panel, and its menu offers "Remove as inbox"

#### Scenario: Not on shared projects
- **WHEN** Bob opens the menu of Ann's "Home", which she shared with him
- **THEN** the menu offers neither "Set as inbox" nor "Remove as inbox"

### Requirement: Inbox as the capture target
Wherever a todo is captured without a project of its own, namely in the all-todos view on the todos page, the todo list widget with "All projects" and the share page, the inbox SHALL be the preselected or used project. Without an inbox, these places SHALL ask for a project and, when the user has no projects they can add todos to, explain that a project is needed.

#### Scenario: Inbox used
- **WHEN** "Errands" is Ann's inbox and she adds "Buy stamps" in the all-todos view
- **THEN** "Buy stamps" is added to "Errands" without a section

#### Scenario: No inbox
- **WHEN** Ann has no inbox and opens the quick add form in the all-todos view
- **THEN** the form shows a project picker, and "Add" stays disabled until she picks a project
