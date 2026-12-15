## ADDED Requirements

### Requirement: CalDAV app tokens
The app of a token SHALL also be `caldav`. A `caldav` token has no root folder and the note scope `none`, and instead a project scope: either all of the user's projects (`rootProjectId` `null`) or one of the user's own projects with all its subprojects at every depth (`rootProjectId`), and `includeShared`, `false` unless it is set. `POST /api/app-tokens` SHALL accept `rootProjectId` (optional) and `includeShared` for `caldav` tokens. A `rootProjectId` that isn't one of the user's own projects, or that is given for another app, responds 400 with `invalid_root_project`. A `rootId` or `rootCategoryId` for a `caldav` token responds 400 with `invalid_root` or `invalid_root_category`. `PATCH /api/app-tokens/{id}` SHALL accept `rootProjectId` and `includeShared` for active `caldav` tokens, with the same validation. `GET /api/app-tokens` and every token response SHALL contain `rootProjectId`: the root project's ID, `null` for the scope "all projects" or when the root project was deleted, and always `null` for other apps. Deleting a project SHALL revoke the active `caldav` tokens whose root project it is or was below.

#### Scenario: Token for all projects
- **WHEN** Ann creates a `caldav` token named "Phone" without `rootProjectId`
- **THEN** the server responds 201 with the app `caldav`, `rootProjectId` `null`, `rootId` `null`, note scope `none` and a secret

#### Scenario: Shared project as root
- **WHEN** Bob creates a `caldav` token with the `rootProjectId` of Ann's project "Home", which she shared with him
- **THEN** the server responds 400 with `invalid_root_project`

#### Scenario: Root project deleted
- **WHEN** Ann deletes "Home", the root project of her active `caldav` token
- **THEN** the token is listed with `rootProjectId` `null` and status `revoked`

### Requirement: CalDAV token project scope
A request authenticated with a `caldav` token SHALL only reach the projects in its project scope: every project of the user, or the root project and its subprojects, and, with `includeShared`, every project shared with the user and its subprojects, with the user's level on them. Projects outside the scope, and their todos, are treated as if they didn't exist. A `caldav` token reaches no favourites and no notes, and `karakeep`, `linkwarden` and `memos` tokens reach no todos.

#### Scenario: Project outside the root
- **WHEN** Ann's token has the root project "Home" and a client requests the collection of "Work"
- **THEN** the server responds 404

#### Scenario: Shared projects off
- **WHEN** Ann shared "Home" with Bob and Bob's token has `includeShared` `false`
- **THEN** Bob's calendar home doesn't list "Home"

### Requirement: Basic authentication for CalDAV
Requests to `/dav/` and `/.well-known/caldav` SHALL be authenticated by `Authorization: Basic` with any username and the secret of an active `caldav` token as the password, or by `Authorization: Bearer <secret>`. The session cookie SHALL NOT authenticate these requests, and the cross-site request check of the web app's API doesn't apply to them. A missing, malformed, unknown, revoked or expired token, or a token for another app, SHALL be answered with 401 and `WWW-Authenticate: Basic realm="Boardly", charset="UTF-8"`, the same in every case. A request authenticated by a token records the token's last use, at most once per minute.

#### Scenario: Basic credentials
- **WHEN** DAVx⁵ sends `PROPFIND /dav/` with the username `ann@example.org` and a `caldav` token as the password
- **THEN** the request succeeds

#### Scenario: Memos token
- **WHEN** a client sends a `caldav` request with an active Memos token as the password
- **THEN** the server responds 401 with the `WWW-Authenticate` header

### Requirement: CalDAV in the connected apps settings
The create dialog SHALL offer the app "CalDAV" with the hint "for task apps like Tasks.org, Thunderbird or Apple Reminders" / "für Aufgaben-Apps wie Tasks.org, Thunderbird oder Apple Erinnerungen". For it, the dialog SHALL show, instead of the root folder and the root category, the root project (picked from the user's own projects as a tree, or "All projects" / "Alle Projekte", preselected) and a checkbox "Include projects shared with me" / "Mit mir geteilte Projekte einbeziehen", off by default. After creating, the dialog SHALL show the server address `<BOARDLY_BASE_URL>/dav/` and the username to enter (the user's email address, with a hint that any username works), each with a copy button, besides the secret. The edit dialog SHALL offer the same project scope and checkbox for active `caldav` tokens. In the list of tokens, a `caldav` token SHALL show a generic calendar icon in place of an app logo, the app name "CalDAV", its root project's path, "All projects" / "Alle Projekte", or "Deleted project" / "Gelöschtes Projekt", and "Shared projects included" / "Inkl. geteilter Projekte" when `includeShared` is on.

#### Scenario: Create a CalDAV token
- **WHEN** Ann switches the app to "CalDAV" in the create dialog
- **THEN** the root folder and root category are no longer shown, the root project and the shared projects checkbox are, and after creating, the dialog shows `<BOARDLY_BASE_URL>/dav/` and her email address

#### Scenario: CalDAV token in the list
- **WHEN** Ann has a `caldav` token for "Home" with shared projects included
- **THEN** the list shows the calendar icon, "CalDAV", "Home" and "Shared projects included"
