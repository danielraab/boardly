## ADDED Requirements

### Requirement: Project invitations
The owner of a todo project SHALL be able to invite an email address to it at the level `read` or `edit`, with the same rules as an invitation to a dashboard: the same validation, expiry, limits, notices to unregistered addresses, same result for every address, and `deletion_scheduled` while the owner's account is scheduled for deletion. The routes are:
- `POST /api/shares/project/{id}/invitations`: from `email`, `level` and `locale`. Responds 201 as for a dashboard.
- `DELETE /api/shares/project/{id}/invitations/{invitationId}`: responds 204.

A project the user doesn't own, or an unknown ID, responds 404 `not_found`. In `GET /api/shares/project/{id}`, `POST /api/invitations/preview` and `GET /api/invitations`, a project invitation has the `type` `project`, the project's title as `title`, and its `level`. Accepting it creates or raises the share of the project as for a dashboard, and `POST /api/invitations/accept` responds with the `type` `project` and the `projectId`. Deleting the project deletes its invitations. Open invitations to projects of an owner scheduled for deletion are left out of the list and can't be accepted.

#### Scenario: Invite to a project
- **WHEN** Ann invites `bob@example.org` to "Home" at the level `edit`
- **THEN** the server responds 201 and `bob@example.org` is listed as invited in the project's share dialog

#### Scenario: Accept a project invitation
- **WHEN** Bob accepts Ann's invitation to "Home" at the level `edit`
- **THEN** Bob has the level `edit` on "Home", and the response has the `type` `project` and the `projectId` of "Home"

#### Scenario: Project deleted
- **WHEN** Ann deletes "Home" while an invitation to it is open
- **THEN** the invitation no longer exists and can't be accepted

### Requirement: Project invitation email and page
The invitation email for a todo project SHALL say that the inviter invites the recipient to view or to edit the todos of the project with its title, in the inviter's language, as the email for a dashboard does. The invitation page SHALL show the same for a project invitation, and after accepting, the browser shows `/todos/<projectId>`. The "Shared with me" page shows project invitations among the open invitations, and after accepting one, the project appears in its list.

#### Scenario: Email for a project
- **WHEN** Ann invites `bob@example.org` to view "Home"
- **THEN** Bob's email says that Ann invited Bob to view the todos in the project "Home" and has a link to accept

#### Scenario: Page after accepting
- **WHEN** Bob accepts a project invitation on the invitation page
- **THEN** the browser shows `/todos/<id of Home>`
