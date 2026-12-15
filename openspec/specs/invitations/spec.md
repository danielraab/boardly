# invitations Specification

## Purpose

Lets a user invite someone by email address to a shared item or a group, without ever revealing to the inviter whether that address has an account.

## Requirements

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

### Requirement: Same result for every address
Creating an invitation SHALL give the same result whether or not an account exists for the address, and whether or not that account already has access. The response, its status, its timing and the way the invitation is listed SHALL NOT differ. The email is sent in the background after the response. Nothing else in the app SHALL show the inviter whether an address has an account until the invitation is accepted.

#### Scenario: Known and unknown address
- **WHEN** Ann invites an address that has an account and one that hasn't
- **THEN** both responses have the status 201 and the same fields, and both addresses are listed as invited

#### Scenario: Address that already has access
- **WHEN** Ann invites the address of someone who already has access to "Work"
- **THEN** the response is 201 and the address is listed as invited, as for any other address

#### Scenario: Notice not sent because of the limit
- **WHEN** an address without an account already received a notice in the last 24 hours and Ann invites it
- **THEN** the response is 201 and the address is listed as invited, as for any other address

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

### Requirement: Notice to unregistered addresses
When no account exists for the invited address, the server SHALL send it a notice that somebody tried to share something with this address on the app. The notice SHALL NOT contain the inviter's name or address, the title of what is being shared, the group's name, or a link to accept. When registration is open, it says that the recipient can sign up with this address within 14 days to see the invitation. When registration is closed, it doesn't suggest signing up. An address gets at most one notice per 24 hours; invitations whose notice was held back by this limit can be accepted all the same. The invitation stays open, and the recipient finds it in the app after signing up with that address (see "Open invitations in the app").

#### Scenario: Notice
- **WHEN** Ann invites `new@example.org`, which has no account
- **THEN** that address gets a notice that doesn't name Ann or the dashboard and has no accept link

#### Scenario: Closed registration
- **WHEN** registration is closed and Ann invites an address without an account
- **THEN** the notice doesn't suggest creating an account

#### Scenario: Only one notice a day
- **WHEN** Ann and Carol each invite `new@example.org` on the same day
- **THEN** that address gets one notice

### Requirement: Open invitations in the app
`GET /api/invitations` SHALL list, for the signed-in user, the open invitations sent to their account's address, including those from before the account existed. Each has its `id`, `type` (`dashboard` or `group`), `title`, `inviterName`, `level` or `role`, and `expiresAt`, newest first. Expired invitations and dashboards whose owner's account is scheduled for deletion are left out. Requests without a session get 401. Having an account doesn't change how an invitation is shown to the inviter: it stays "Invited" until it is accepted.

#### Scenario: Registering after a notice
- **WHEN** `new@example.org` got a notice about Ann's invitation to "Work" and signs up with that address within 14 days
- **THEN** the new account's list contains the invitation with Ann's name and "Work", and it has no access to "Work" until it accepts

#### Scenario: Registered user without the email
- **WHEN** Bob has an open invitation and lost the invitation email
- **THEN** Bob's list contains the invitation and Bob can accept it

#### Scenario: Other people's invitations
- **WHEN** Carol requests the list and has no invitations
- **THEN** the list is empty, even though others have open invitations

#### Scenario: Signing up too late
- **WHEN** `new@example.org` signs up 15 days after the invitation was created
- **THEN** the list doesn't contain it

### Requirement: Limit on invitations
Each user SHALL be able to create at most 30 invitations per hour. Further ones respond 429 with `rate_limited`, whatever the address is.

#### Scenario: Too many invitations
- **WHEN** Ann has created 30 invitations in the last hour and creates another one
- **THEN** the server responds 429 with `rate_limited` and no email is sent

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

### Requirement: Invited addresses are shown as invited
The share dialog SHALL list the dashboard's open invitations with the email address and the status "Invited" / "Eingeladen". The group page SHALL show them the same way, to group admins only. Each has a revoke action. After it is accepted, the person is shown by name and slug, without the email address. An expired invitation is no longer listed.

#### Scenario: Listed in the share dialog
- **WHEN** Ann invited `bob@example.org` to "Work" and opens its share dialog
- **THEN** the dialog shows `bob@example.org` with "Invited"

#### Scenario: Group member's view
- **WHEN** Carol, a group member who isn't an admin, opens "Family", which has an open invitation
- **THEN** Carol doesn't see the invited address

#### Scenario: After accepting
- **WHEN** Bob accepted the invitation and Ann opens the share dialog
- **THEN** the dialog shows Bob's name and slug and not the email address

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

### Requirement: Removing invitations
Expired invitations SHALL be deleted within a day after they expire. Deleting the dashboard, the group or the inviter's account deletes its invitations, and deleting an account also deletes the invitations sent to its address. A group invitation stays open when the admin who created it leaves the group; the remaining admins can revoke it.

#### Scenario: Expired invitation deleted
- **WHEN** an invitation has been expired for more than a day
- **THEN** the stored address no longer exists

#### Scenario: Account deleted
- **WHEN** Bob's account is deleted and has an open invitation
- **THEN** the invitation and its stored address no longer exist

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
