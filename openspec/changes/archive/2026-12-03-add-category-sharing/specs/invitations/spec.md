# Spec Delta

## ADDED Requirements

### Requirement: Category invitations
The owner of a note category SHALL be able to invite an email address to it at the level `read` or `edit`, with the same rules as an invitation to a dashboard: the same validation, expiry, limits, notices to unregistered addresses, same result for every address, and `deletion_scheduled` while the owner's account is scheduled for deletion. The routes are:
- `POST /api/shares/category/{id}/invitations`: from `email`, `level` and `locale`. Responds 201 as for a dashboard.
- `DELETE /api/shares/category/{id}/invitations/{invitationId}`: responds 204.

A category the user doesn't own, or an unknown ID, responds 404 `not_found`. In `GET /api/shares/category/{id}`, `POST /api/invitations/preview` and `GET /api/invitations`, a category invitation has the `type` `category`, the category's title as `title`, and its `level`. Accepting it creates or raises the share of the category as for a dashboard, and `POST /api/invitations/accept` responds with the `type` `category` and the `categoryId`. Deleting the category deletes its invitations. Open invitations to categories of an owner scheduled for deletion are left out of the list and can't be accepted.

#### Scenario: Invite to a category
- **WHEN** Ann invites `bob@example.org` to "Errands" at the level `edit`
- **THEN** the server responds 201 and `bob@example.org` is listed as invited in the category's share dialog

#### Scenario: Accept a category invitation
- **WHEN** Bob, signed in with the invited address, accepts the invitation to "Errands"
- **THEN** "Errands" is shared with Bob at the invitation's level and appears on his "Shared with me" page and in his side panel on `/notes`

#### Scenario: Category deleted
- **WHEN** Ann deletes "Errands" while `bob@example.org` has an open invitation to it
- **THEN** the invitation no longer exists

#### Scenario: Editor can't invite
- **WHEN** Ann shared "Errands" with Bob at the level `edit` and Bob invites an address to it
- **THEN** the server responds 404 with `not_found`

### Requirement: Category invitation email and page
The invitation email for a category SHALL say that the inviter invites the recipient to view or to edit the notes of the category with its title, in the inviter's language, as the email for a dashboard does. The invitation page SHALL show the same for a category invitation, and after accepting, the browser shows `/notes?category=<id>`. The "Shared with me" page shows category invitations among the open invitations, and after accepting one, the category appears in its list.

#### Scenario: Email for a category
- **WHEN** Ann invites the address of Bob's account to "Errands" at the level `read`
- **THEN** Bob's email says that Ann invited Bob to view the notes in the category "Errands" and has a link to accept

#### Scenario: Accept on the invitation page
- **WHEN** Bob opens the link of an invitation to "Errands" and activates "Accept"
- **THEN** the browser shows `/notes?category=<id of Errands>`
