## MODIFIED Requirements

### Requirement: Data left out of the export
The export SHALL NOT contain passkeys, app tokens (neither their secrets nor their names), sessions, sign-in links or codes, favicons, background jobs, the state of a scheduled account deletion, feed items without a flag or a listen record of the user, the refresh state of feeds, groups, group memberships, shares, invitations, widgets that other users added to the user's dashboards, widgets the user added to other users' dashboards, earlier versions of notes, who created a note, the user's own pinned and archived flags on notes shared with them, who created a todo, the todos and projects of other users that are shared with the user, the user's preferences for todo projects (such as "Show completed"), or any data of other users. A dashboard's `isPublic` value is exported as before.

#### Scenario: Passkeys and app tokens
- **WHEN** Ann has two passkeys and a Karakeep app token and exports her data
- **THEN** the document contains nothing about her passkeys or app tokens

#### Scenario: Favicons
- **WHEN** Ann's links show favicons and she exports with files
- **THEN** the archive contains no favicon files and the document lists no favicons

#### Scenario: Shares and groups
- **WHEN** Ann shared "Work" with Bob, belongs to the group "Family" and exports her data
- **THEN** the document contains nothing about the share or the group, and "Work" is exported with its `isPublic` value

#### Scenario: Widgets added by others
- **WHEN** Bob added a widget to Ann's dashboard "Work" and Ann exports her data
- **THEN** "Work" is exported with its sections and Ann's own widgets, and without Bob's widget

#### Scenario: Widgets on others' dashboards
- **WHEN** Bob exports his data
- **THEN** the document contains nothing about the widget Bob added to Ann's dashboard

#### Scenario: Earlier versions of notes
- **WHEN** Ann changed "Groceries" ten times and exports her data
- **THEN** the document contains "Groceries" once, as it is now, and none of its earlier versions

#### Scenario: Shared notes
- **WHEN** Ann shared "Groceries" with Bob, Bob added "bread" to it and pinned it for himself, and both export their data
- **THEN** Ann's document contains "Groceries" with "bread" and her own flags, and Bob's contains nothing about "Groceries"

#### Scenario: Note added by someone else
- **WHEN** Bob created "Hardware" in Ann's shared category "Errands", and both export their data
- **THEN** Ann's document contains "Hardware" in "Errands" without saying who created it, and Bob's contains nothing about "Hardware" or "Errands"

#### Scenario: Project preferences
- **WHEN** Ann turned on "Show completed" for "Home" and exports her data
- **THEN** the document contains "Home" and its todos, and nothing about her preferences for it

#### Scenario: Todo added by someone else
- **WHEN** Bob created "Fix fence" in Ann's shared project "Home", and both export their data
- **THEN** Ann's document contains "Fix fence" in "Home" without saying who created it, and Bob's contains nothing about "Fix fence" or "Home"
