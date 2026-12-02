# Spec Delta

## MODIFIED Requirements

### Requirement: Invitations
The owner of a dashboard SHALL be able to invite an email address to it at the level `read` or `edit`, and a group admin SHALL be able to invite an email address to the group with the role `admin` or `member`. Addresses are trimmed and lowercased as for sign-in; an invalid one responds 400 with `invalid_email`. An invitation expires 14 days after it was created and can be accepted once. There is at most one open invitation per address and dashboard or group; a second one responds 409 with `already_invited`. Inviting one's own address responds 400 with `cannot_invite_self`. While the owner's account is scheduled for deletion, inviting to their dashboards responds 409 with `deletion_scheduled`; an invitation whose owner's deletion was scheduled before its email went out is deleted without sending anything.

#### Scenario: Invite to a dashboard
- **WHEN** Ann invites `bob@example.org` to "Work" at the level `read`
- **THEN** the response is 201 and `bob@example.org` is listed as invited

#### Scenario: Invite to edit a dashboard
- **WHEN** Ann invites `bob@example.org` to "Work" at the level `edit`
- **THEN** the response is 201 with the level `edit`

#### Scenario: Invite to a group
- **WHEN** Ann, a group admin, invites `bob@example.org` to "Family" with the role `member`
- **THEN** the response is 201 and `bob@example.org` is listed as invited

#### Scenario: Already invited
- **WHEN** `bob@example.org` has an open invitation to "Work" and Ann invites that address again
- **THEN** the server responds 409 with `already_invited`

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann's account is scheduled for deletion and she invites `bob@example.org` to "Work"
- **THEN** the server responds 409 with `deletion_scheduled` and no invitation is created

### Requirement: Invitation email to registered users
When an account exists for the invited address, the server SHALL send it an email in the language the inviter was using. It names the inviter by their name, or their slug when they have no name, says what is being shared (the dashboard's title or the group's name) and, for a dashboard, whether the invitation is to view or to edit it and contains a link to `/invitation` with a single-use token. Only a hash of the token is stored. When sending fails, the server SHALL try again later with a new token, up to 5 attempts in all. The email doesn't contain the inviter's email address.

#### Scenario: Email to a registered user
- **WHEN** Ann invites the address of Bob's account to "Work"
- **THEN** Bob gets an email that names Ann and "Work" and has a link to accept

#### Scenario: Email for editing
- **WHEN** Ann invites the address of Bob's account to "Work" at the level `edit`
- **THEN** Bob's email says that Ann invited Bob to edit "Work"

#### Scenario: Mail server briefly unavailable
- **WHEN** Ann invites Bob and the first attempt to send the email fails
- **THEN** the server tries again later, up to 5 attempts in all, and Bob gets an email with a working link once a send succeeds

### Requirement: Accepting an invitation
An invitation SHALL be accepted only by a signed-in user whose account has the invited address, either with the token from the email or from the list of open invitations. Nobody gets access or joins a group without accepting, also not by signing up. Accepting a dashboard invitation creates a share with that user at the invitation's level. Accepting a group invitation makes the user a member with the invitation's role. When the user already has a share of the dashboard with a lower level, accepting raises it to the invitation's level; a share with the same or a higher level stays as it is. When the user already has the membership, it stays as it is. Accepting succeeds in all these cases. An accepted invitation is used up and no longer listed. A dashboard whose owner's account is scheduled for deletion can't be accepted and answers like an unknown invitation.

#### Scenario: Accept a dashboard invitation
- **WHEN** Bob, signed in with the invited address, accepts the invitation to "Work"
- **THEN** Ann's dashboard is shared with Bob and appears on Bob's "Shared with me" page

#### Scenario: Accept a group invitation
- **WHEN** Bob, signed in with the invited address, accepts the invitation to "Family"
- **THEN** Bob is a member of "Family" with the role from the invitation

#### Scenario: Raise an existing share
- **WHEN** Bob already has a `read` share of "Work" and accepts an invitation to it at the level `edit`
- **THEN** Bob's share has the level `edit`

#### Scenario: Never lowered
- **WHEN** Bob already has an `edit` share of "Work" and accepts an invitation to it at the level `read`
- **THEN** Bob's share keeps the level `edit`

#### Scenario: Another account
- **WHEN** Carol opens Bob's invitation link while signed in with another address
- **THEN** the server responds 403 with `invitation_wrong_account` and nothing changes

#### Scenario: Accept from the list
- **WHEN** Bob accepts an invitation by its ID from the list of open invitations
- **THEN** Ann's dashboard is shared with Bob and the link in the email answers `invitation_not_found`

#### Scenario: Someone else's invitation ID
- **WHEN** Carol sends the ID of an invitation sent to Bob's address
- **THEN** the server responds 404 with `invitation_not_found` and nothing changes

#### Scenario: Link used twice
- **WHEN** Bob accepted an invitation and opens the same link again
- **THEN** the server responds 404 with `invitation_not_found`

### Requirement: Invitations API
The API SHALL provide, for signed-in users only:
- `POST /api/shares/dashboard/{id}/invitations`: for the dashboard's owner, from `email`, `level` and `locale`. Responds 201 with `id`, `email`, `level`, `createdAt` and `expiresAt`.
- `DELETE /api/shares/dashboard/{id}/invitations/{invitationId}`: for the dashboard's owner. Responds 204.
- `POST /api/groups/{id}/invitations`: for group admins, from `email`, optional `role` (default `member`) and `locale`. Responds 201 with `id`, `email`, `role`, `createdAt` and `expiresAt`.
- `DELETE /api/groups/{id}/invitations/{invitationId}`: for group admins. Responds 204.
- `POST /api/invitations/preview`: from `token`. Responds with the `type` (`dashboard` or `group`), the `title`, the `inviterName` and the `level` or `role`.
- `GET /api/invitations`: the open invitations of the signed-in user's address, as described above.
- `POST /api/invitations/accept`: from exactly one of `token` and `invitationId`. Responds with the `type` and, for a dashboard, its `ownerSlug` and `slug`, or for a group, its `groupId`.

An unknown, expired or used token responds 404 with `invitation_not_found`, and a token for another account's address responds 403 with `invitation_wrong_account`. An `invitationId` that is unknown, expired, used or sent to another address responds 404 with `invitation_not_found`. Sending neither or both of `token` and `invitationId` responds 400 with `invalid_request`. A dashboard invitation's `level` SHALL be `read` or `edit`, and any other value responds 400 with `invalid_share_level`. Requests without a session get 401. Dashboards the user doesn't own and groups they don't belong to respond 404 with `not_found`; a group member who isn't an admin gets 403 with `forbidden`.

#### Scenario: Invalid level
- **WHEN** a client invites an address with the level `admin`
- **THEN** the server responds 400 with `invalid_share_level`

#### Scenario: Revoke
- **WHEN** Ann revokes the open invitation of `bob@example.org` to "Work"
- **THEN** the response is 204, the address is no longer listed and its link answers `invitation_not_found`

#### Scenario: Viewer can't invite
- **WHEN** Ann shared "Work" with Bob and Bob invites an address to it
- **THEN** the server responds 404 with `not_found`

### Requirement: Invitation page
`/invitation?token=…` SHALL send signed-out visitors to `/login` and return them to the invitation after signing in. For signed-in users it shows who invited them and to what, for a dashboard whether to view or to edit it, and an "Accept" / "Annehmen" action. After accepting, the browser shows the dashboard or the group. When the link is unknown, expired or used, the page says the invitation is no longer valid. When the account has another address, the page says to sign in with the address the invitation was sent to, without showing that address. Leaving the page without accepting changes nothing.

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens an invitation link
- **THEN** the browser shows `/login`, and after signing in the invitation

#### Scenario: Accept
- **WHEN** Bob opens the link and activates "Accept" for "Work"
- **THEN** the browser shows `/ann/work`

#### Scenario: Invitation to edit
- **WHEN** Bob opens the link of an invitation to "Work" at the level `edit`
- **THEN** the page says that Ann invited Bob to edit "Work"

#### Scenario: Expired
- **WHEN** Bob opens the link 15 days after it was sent
- **THEN** the page says the invitation is no longer valid
