# Spec Delta

## ADDED Requirements

### Requirement: Folder invitations
The owner of a folder in their favourites, other than the root folder, SHALL be able to invite an email address to it at the level `read` or `edit`, with the same rules as an invitation to a dashboard: the same validation, expiry, limits, notices to unregistered addresses, same result for every address, and `deletion_scheduled` while the owner's account is scheduled for deletion. The routes are:
- `POST /api/shares/folder/{id}/invitations`: from `email`, `level` and `locale`. Responds 201 as for a dashboard.
- `DELETE /api/shares/folder/{id}/invitations/{invitationId}`: responds 204.

A link, a folder the user doesn't own, or an unknown ID responds 404 `not_found`, and the root folder responds 400 `cannot_share_root`. In `GET /api/shares/folder/{id}`, `POST /api/invitations/preview` and `GET /api/invitations`, a folder invitation has the `type` `folder`, the folder's name as `title`, and its `level`. Accepting it creates or raises the share of the folder as for a dashboard, and `POST /api/invitations/accept` responds with the `type` `folder` and the `folderId`. Deleting the folder deletes its invitations. Open invitations to folders of an owner scheduled for deletion are left out of the list and can't be accepted.

#### Scenario: Invite to a folder
- **WHEN** Ann invites `bob@example.org` to "Recipes" at the level `edit`
- **THEN** the server responds 201 and `bob@example.org` is listed as invited in the folder's share dialog

#### Scenario: Accept a folder invitation
- **WHEN** Bob, signed in with the invited address, accepts the invitation to "Recipes"
- **THEN** "Recipes" is shared with Bob at the invitation's level and appears on his "Shared with me" page

#### Scenario: Root folder
- **WHEN** Ann invites an address to the root folder of her tree
- **THEN** the server responds 400 with `cannot_share_root`

#### Scenario: Folder deleted
- **WHEN** Ann deletes "Recipes" while `bob@example.org` has an open invitation to it
- **THEN** the invitation no longer exists

### Requirement: Folder invitation email and page
The invitation email for a folder SHALL say that the inviter invites the recipient to view or to edit the folder with its name, in the inviter's language, as the email for a dashboard does. The invitation page SHALL show the same for a folder invitation, and after accepting, the browser shows `/favourites?shared=<id>`. The "Shared with me" page shows folder invitations among the open invitations, and after accepting one, the folder appears in its list.

#### Scenario: Email for a folder
- **WHEN** Ann invites the address of Bob's account to "Recipes" at the level `read`
- **THEN** Bob's email says that Ann invited Bob to view the folder "Recipes" and has a link to accept

#### Scenario: Accept on the invitation page
- **WHEN** Bob opens the link of an invitation to "Recipes" and activates "Accept"
- **THEN** the browser shows the shared view of "Recipes"
