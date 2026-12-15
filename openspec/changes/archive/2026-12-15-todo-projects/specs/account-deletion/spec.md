## MODIFIED Requirements

### Requirement: Carry out the deletion
The server SHALL check at least once per hour for accounts whose deletion time has passed and delete each of them completely: the account and all data that belongs to it (sessions, passkeys, app tokens, dashboards and their widgets, the widgets they added to other users' dashboards, favourites and tags, notes, note categories, todo projects with their sections, todos and the preferences of every user for them, the user's own preferences for todo projects, attachments, media sources, feed subscriptions, the flags on feed items, uploaded images, including their files, the shares the user made and received, their group memberships, the invitations they created and the invitations sent to their address), the sign-in links and codes issued to its email address, and its pending background jobs. Shared data that doesn't belong to a user, such as favicons and feeds and their items, SHALL be kept, apart from the feed items that only this user had imported (see the `data-import` capability). Feeds and items nobody uses any more are removed by the item cleanup of the `feeds` capability. Groups the user was a member of are handled as the `groups` capability describes. Afterwards the email address can register again (if registration is open) and the user slug can be taken by any user. No email is sent on deletion. Deleting the last remaining user is allowed.

#### Scenario: Account deleted
- **WHEN** Ann's deletion time has passed and the sweep runs
- **THEN** her account, dashboards, favourites, notes, files and tokens no longer exist, and her session responds 401

#### Scenario: Slug free again
- **WHEN** Ann's account with the slug `ann` was deleted and Bob changes his slug to `ann`
- **THEN** the change succeeds

#### Scenario: Other users untouched
- **WHEN** Ann's account is deleted
- **THEN** Bob's data, his feeds and their items, and the shared favicons are unchanged

#### Scenario: Not yet due
- **WHEN** the sweep runs before Ann's deletion time
- **THEN** her account still exists

#### Scenario: Shares removed
- **WHEN** Ann shared "Work" with Bob and Bob shared "Trips" with Ann, and Ann's account is deleted
- **THEN** "Work" and its share no longer exist, and Bob's "Trips" is no longer shared with Ann

#### Scenario: Widgets on another user's dashboard
- **WHEN** Bob's account is deleted and Bob had added a widget to Ann's dashboard "Work"
- **THEN** the widget is gone, and Ann's dashboard and her own widgets are unchanged

#### Scenario: Todos deleted
- **WHEN** Ann has the project "Home" with todos and her deletion time has passed
- **THEN** "Home", its sections and its todos no longer exist after the sweep
