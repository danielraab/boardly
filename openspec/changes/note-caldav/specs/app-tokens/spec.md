## MODIFIED Requirements

### Requirement: CalDAV app tokens
The app of a token SHALL also be `caldav`. A `caldav` token has no root folder. It has a note scope (`none`, `all` or `category`, `none` unless it is set; see "CalDAV token note scope") and a project scope: either all of the user's projects (`rootProjectId` `null`) or one of the user's own projects with all its subprojects at every depth (`rootProjectId`), and `includeShared`, `false` unless it is set. `POST /api/app-tokens` SHALL accept `rootProjectId` (optional) and `includeShared` for `caldav` tokens. A `rootProjectId` that isn't one of the user's own projects, or that is given for another app, responds 400 with `invalid_root_project`. For `caldav` tokens, `POST` and `PATCH` SHALL also accept `noteScope` (`none`, `all` or `category`) and, for `category`, `rootCategoryId`. Another `noteScope` value, or `noteScope` for another app, responds 400 with `invalid_request`; the scope `category` without a category of the user responds 400 with `invalid_root_category`. A `rootId` for a `caldav` token responds 400 with `invalid_root`. `PATCH /api/app-tokens/{id}` SHALL accept `rootProjectId` and `includeShared` for active `caldav` tokens, with the same validation. `GET /api/app-tokens` and every token response SHALL contain `rootProjectId`: the root project's ID, `null` for the scope "all projects" or when the root project was deleted, and always `null` for other apps. Deleting a project SHALL revoke the active `caldav` tokens whose root project it is or was below.

#### Scenario: Token for all projects
- **WHEN** Ann creates a `caldav` token named "Phone" without `rootProjectId`
- **THEN** the server responds 201 with the app `caldav`, `rootProjectId` `null`, `rootId` `null`, note scope `none` and a secret

#### Scenario: Token with notes
- **WHEN** Ann creates a `caldav` token with `noteScope` `category` and her category "Home" as `rootCategoryId`
- **THEN** the token is listed with the note scope `category` and `rootCategoryId` the ID of "Home"

#### Scenario: Root category deleted
- **WHEN** Ann deletes "Home", the root category of her active `caldav` token
- **THEN** the token is listed with `rootCategoryId` `null` and status `revoked`, as for other tokens with a root category

#### Scenario: Shared project as root
- **WHEN** Bob creates a `caldav` token with the `rootProjectId` of Ann's project "Home", which she shared with him
- **THEN** the server responds 400 with `invalid_root_project`

#### Scenario: Root project deleted
- **WHEN** Ann deletes "Home", the root project of her active `caldav` token
- **THEN** the token is listed with `rootProjectId` `null` and status `revoked`

### Requirement: CalDAV token project scope
A request authenticated with a `caldav` token SHALL only reach the projects in its project scope: every project of the user, or the root project and its subprojects, and, with `includeShared`, every project shared with the user and its subprojects, with the user's level on them. Projects outside the scope, and their todos, are treated as if they didn't exist. A `caldav` token reaches no favourites, and notes only as "CalDAV token note scope" describes. `karakeep`, `linkwarden` and `memos` tokens reach no todos.

#### Scenario: Project outside the root
- **WHEN** Ann's token has the root project "Home" and a client requests the collection of "Work"
- **THEN** the server responds 404

#### Scenario: Shared projects off
- **WHEN** Ann shared "Home" with Bob and Bob's token has `includeShared` `false`
- **THEN** Bob's calendar home doesn't list "Home"

### Requirement: CalDAV in the connected apps settings
The create dialog SHALL offer the app "CalDAV" with the hint "for task and note apps like Tasks.org, jtx Board, Thunderbird or Apple Reminders" / "für Aufgaben- und Notiz-Apps wie Tasks.org, jtx Board, Thunderbird oder Apple Erinnerungen". For it, the dialog SHALL show, instead of the root folder and the root category, the root project (picked from the user's own projects as a tree, or "All projects" / "Alle Projekte", preselected) and a checkbox "Include projects shared with me" / "Mit mir geteilte Projekte einbeziehen", off by default. After creating, the dialog SHALL show the server address `<BOARDLY_BASE_URL>/dav/` and the username to enter (the user's email address, with a hint that any username works), each with a copy button, besides the secret. Below the project scope, the dialog SHALL show the note scope "Notes" / "Notizen": "No notes" / "Keine Notizen" (preselected), "All notes" / "Alle Notizen", or one of the user's own categories picked as a tree. The checkbox for shared projects SHALL read "Include projects and notes shared with me" / "Mit mir geteilte Projekte und Notizen einbeziehen". The edit dialog SHALL offer the same project scope, note scope and checkbox for active `caldav` tokens. In the list of tokens, a `caldav` token SHALL show a generic calendar icon in place of an app logo, the app name "CalDAV", its root project's path, "All projects" / "Alle Projekte", or "Deleted project" / "Gelöschtes Projekt", its note scope ("No notes" / "Keine Notizen", "All notes" / "Alle Notizen", the root category's path, or "Deleted category" / "Gelöschte Kategorie"), and "Shared items included" / "Inkl. geteilter Inhalte" when `includeShared` is on.

#### Scenario: Create a CalDAV token
- **WHEN** Ann switches the app to "CalDAV" in the create dialog
- **THEN** the root folder and root category are no longer shown, the root project and the shared projects checkbox are, and after creating, the dialog shows `<BOARDLY_BASE_URL>/dav/` and her email address

#### Scenario: CalDAV token in the list
- **WHEN** Ann has a `caldav` token for "Home" with shared projects included
- **THEN** the list shows the calendar icon, "CalDAV", "Home", "No notes" and "Shared items included"

#### Scenario: Note scope in the create dialog
- **WHEN** Ann picks "CalDAV" in the create dialog
- **THEN** the note scope "No notes" is preselected, and she can pick "All notes" or one of her categories

## ADDED Requirements

### Requirement: CalDAV token note scope
A request authenticated with a `caldav` token SHALL reach no notes with the note scope `none`. With `all` it reaches every note and category of the user, and with `category` the root category with its subcategories and their notes. With `includeShared`, it also reaches the categories and notes shared with the user, with the user's level on them. Notes and categories outside the scope are treated as if they didn't exist.

#### Scenario: Existing CalDAV token
- **WHEN** Ann created a `caldav` token before tokens had a note scope for CalDAV
- **THEN** the token has the note scope `none`, and her calendar home lists no note collections

#### Scenario: Category outside the root
- **WHEN** Ann's token has the root category "Home" and a client requests the collection of her category "Work"
- **THEN** the server responds 404

#### Scenario: Shared notes need includeShared
- **WHEN** Ann shared the category "Errands" with Bob, and Bob's token has the note scope `all` without `includeShared`
- **THEN** Bob's calendar home doesn't list "Errands (Ann)"
