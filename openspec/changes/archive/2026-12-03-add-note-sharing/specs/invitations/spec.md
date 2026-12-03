# Spec Delta

## ADDED Requirements

### Requirement: Note invitations
The owner of a note SHALL be able to invite an email address to it at the level `read` or `edit`, with the same rules as an invitation to a dashboard: the same validation, expiry, limits, notices to unregistered addresses, same result for every address, and `deletion_scheduled` while the owner's account is scheduled for deletion. The routes are:
- `POST /api/shares/note/{id}/invitations`: from `email`, `level` and `locale`. Responds 201 as for a dashboard.
- `DELETE /api/shares/note/{id}/invitations/{invitationId}`: responds 204.

A note the user doesn't own, or an unknown ID, responds 404 `not_found`. In `GET /api/shares/note/{id}`, `POST /api/invitations/preview` and `GET /api/invitations`, a note invitation has the `type` `note`, the note's display title as `title`, and its `level`. Accepting it creates or raises the share of the note as for a dashboard, and `POST /api/invitations/accept` responds with the `type` `note` and the `noteId`. Deleting the note deletes its invitations. Open invitations to notes of an owner scheduled for deletion are left out of the list and can't be accepted.

#### Scenario: Invite to a note
- **WHEN** Ann invites `bob@example.org` to "Groceries" at the level `edit`
- **THEN** the server responds 201 and `bob@example.org` is listed as invited in the note's share dialog

#### Scenario: Accept a note invitation
- **WHEN** Bob, signed in with the invited address, accepts the invitation to "Groceries"
- **THEN** "Groceries" is shared with Bob at the invitation's level and appears on his "Shared with me" page and his `/notes`

#### Scenario: Note deleted
- **WHEN** Ann deletes "Groceries" while `bob@example.org` has an open invitation to it
- **THEN** the invitation no longer exists

#### Scenario: Editor can't invite
- **WHEN** Ann shared "Groceries" with Bob at the level `edit` and Bob invites an address to it
- **THEN** the server responds 404 with `not_found`

### Requirement: Note invitation email and page
The invitation email for a note SHALL say that the inviter invites the recipient to view or to edit the note with its display title, in the inviter's language, as the email for a dashboard does. The invitation page SHALL show the same for a note invitation, and after accepting, the browser shows `/notes/<id>`. The "Shared with me" page shows note invitations among the open invitations, and after accepting one, the note appears in its list.

#### Scenario: Email for a note
- **WHEN** Ann invites the address of Bob's account to "Groceries" at the level `read`
- **THEN** Bob's email says that Ann invited Bob to view the note "Groceries" and has a link to accept

#### Scenario: Accept on the invitation page
- **WHEN** Bob opens the link of an invitation to "Groceries" and activates "Accept"
- **THEN** the browser shows `/notes/<id of Groceries>`
