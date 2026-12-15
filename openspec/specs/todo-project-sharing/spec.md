# todo-project-sharing Specification

## Purpose

Lets the owner of a todo project share it with users and groups to read or edit, and defines what each level allows in the API and on the todos page.

## Requirements

### Requirement: Shareable projects
The owner of a todo project SHALL be able to share it at the level `read` or `edit` (see "Project shares" in the `sharing` capability). A share covers the project, its subprojects at every depth, their sections and every todo in them, also those added later. When the owner moves a todo or a subproject out of the shared project, the share no longer covers it. When the owner moves the shared project itself, the share stays.

#### Scenario: Shared with its subprojects
- **WHEN** Ann shares "Home", which has the subproject "Garden" with the todo "Mow lawn", with Bob
- **THEN** Bob has access to "Home", "Garden" and "Mow lawn"

#### Scenario: Todo added later
- **WHEN** Ann shared "Home" with Bob and adds "Call plumber" to "Home"
- **THEN** Bob has access to "Call plumber"

#### Scenario: Todo moved out
- **WHEN** Ann moves "Mow lawn" from the shared "Home" to her unshared "Work"
- **THEN** Bob no longer has access to "Mow lawn"

### Requirement: Access through projects
A person's level on a project of someone else SHALL be the highest level among the shares that match them, directly or through one of their groups, on that project and on every project above it. Sections and todos have the level of their project. A project without such a share behaves as if it didn't exist, and so do its sections and todos. While the owner is scheduled for deletion, nobody else has access to their projects.

#### Scenario: Inherited level
- **WHEN** Ann shared "Home" with Bob at the level `read`
- **THEN** Bob has the level `read` on "Garden" below it and on every todo in both

#### Scenario: Higher level further down
- **WHEN** Ann shared "Home" with Bob at the level `read` and "Home/Garden" at the level `edit`
- **THEN** Bob can tick off todos in "Garden" but not in "Home"

#### Scenario: Project outside the shared project
- **WHEN** Ann shared "Home" with Bob and Bob requests the todos of Ann's "Work"
- **THEN** the server responds 404 with `not_found`

### Requirement: What people see in a shared project
A person with access to a project SHALL see its title and colour, its subprojects, its sections and all its todos with every field, as the owner does. Projects above the topmost project shared with them SHALL NOT be revealed: for them, such a project has no parent. Their "Show completed" and view preferences for the project are their own (see "Project preferences" in the `todo-projects` capability).

#### Scenario: Nothing above
- **WHEN** "Garden" is below Ann's "Home" and Ann shared only "Garden" with Bob
- **THEN** Bob sees "Garden" as a top-level shared project and nothing about "Home"

#### Scenario: Own view
- **WHEN** Ann views the shared "Home" as a list and Bob switches it to the board
- **THEN** Ann still sees "Home" as a list

### Requirement: What the read level allows in a project
A person with the level `read` on a project SHALL be able to see it as a list and as a board, open its todos and change their own preferences for it. They can't create, change, complete, move or delete todos, sections or projects there. Such requests respond 404 `not_found`, apart from creating a todo or section in the project, which responds 400 `invalid_todo` or `invalid_section`.

#### Scenario: Reader can't tick off
- **WHEN** Bob has the level `read` on "Home" and sends `PATCH /api/todos/{id}` with `done: true` for "Call plumber"
- **THEN** the server responds 404 with `not_found`, and the todo stays open

#### Scenario: Reader can't add
- **WHEN** Bob has the level `read` on "Home" and sends `POST /api/todos` with its `projectId`
- **THEN** the server responds 400 with `invalid_todo`, and no todo is created

### Requirement: What the edit level allows in a project
A person with the level `edit` on a project SHALL be able to do what the level `read` allows and:
- create todos in it and its subprojects. Such a todo belongs to the project's owner (see "Todos created by others");
- change, complete, reopen and delete todos there;
- move todos between projects they have the level `edit` on, within the same owner's tree;
- create, rename, reorder and delete sections there;
- create subprojects in it and its subprojects. Such a project belongs to the project's owner;
- rename, change the colour of, move and delete a project when they have the level `edit` on its parent project.

So the project a share is on, and every project they have the level `edit` on only through that share, can't be renamed, moved or deleted by them. Moving a project is possible only to a parent of the same owner on which they have the level `edit`. The top level, a project of another owner and one of their own respond 400 `invalid_project`. They can't delete a project when it, or a project below it, has shares or open invitations of its own. Such a delete responds 409 `project_in_use` and changes nothing. Moving a todo to a project of another owner, to one of their own projects, or to a project where they have only `read` SHALL respond 400 `invalid_todo` and change nothing. Other requests the level doesn't allow respond 404 `not_found`.

#### Scenario: Editor adds a todo
- **WHEN** Ann shared "Home" with Bob at the level `edit` and Bob adds "Fix fence" to "Home"
- **THEN** "Fix fence" is in Ann's "Home", belongs to Ann, and Ann sees it on her `/todos`

#### Scenario: Editor completes a todo
- **WHEN** Bob with the level `edit` on "Home" ticks off "Call plumber"
- **THEN** "Call plumber" is done for Ann too

#### Scenario: Editor can't move a todo out
- **WHEN** Bob with the level `edit` on "Home" moves "Call plumber" to his own project "Errands"
- **THEN** the server responds 400 with `invalid_todo`, and the todo is unchanged

#### Scenario: Shared project stays fixed
- **WHEN** Bob with the level `edit` on "Home" renames "Home"
- **THEN** the server responds 404 with `not_found`, and "Home" is unchanged

#### Scenario: Editor adds a subproject
- **WHEN** Bob with the level `edit` on "Home" creates "Garage" below "Home"
- **THEN** "Garage" is in Ann's tree below "Home", and it belongs to Ann

#### Scenario: Subproject shared on its own
- **WHEN** Ann also shared "Home/Garden" with Carol, and Bob deletes "Garden"
- **THEN** the server responds 409 with `project_in_use`, and Carol's share stays

### Requirement: Owner-only project features
Sharing projects, inviting people to them, and changing a project that the user has the level `edit` on only through a share on that project itself, SHALL stay with the project's owner (see "What the edit level allows in a project").

#### Scenario: Editor can't share
- **WHEN** Bob has the level `edit` on "Home" and sends `POST /api/shares/project/{id}` for it
- **THEN** the server responds 404 with `not_found`

### Requirement: Todos created by others
Every todo SHALL record who created it. Todos that existed before this capability, and imported todos, are recorded as created by the project's owner. In the API, a todo created by someone other than its project's owner has `createdBy` with that person's `id`, `slug` and `name`. Otherwise `createdBy` is left out. When that person's account is deleted, the todo stays and `createdBy` is left out. The todo dialog SHALL show "Added by <name>" / "Hinzugefügt von <name>", with the name, or the slug when there is no name, for such todos, to the owner and to everyone with access.

#### Scenario: Todo added by an editor
- **WHEN** Bob created "Fix fence" in Ann's shared "Home" and Ann opens it
- **THEN** the dialog shows "Added by Bob"

#### Scenario: Owner's own todo
- **WHEN** Ann created "Call plumber" herself
- **THEN** its dialog shows no "Added by", and its API response has no `createdBy`

### Requirement: Shared projects in the API
Every project in the API SHALL carry `owner` (`id`, `slug`, `name`), `level` (`owner`, `edit` or `read`, the user's level on it) and `shared`, which is `true` for the owner's own project that has at least one share of its own or through a project above it, and always `false` for others. `GET /api/todo-projects` lists only the user's own projects. With `include=shared`, it also lists, after them, the projects shared with the user and their subprojects, with `parentId` `null` for the topmost shared ones. `GET /api/todo-projects/{id}/todos`, `GET /api/todos/{id}` and the write endpoints work on shared projects and their todos as far as the user's level allows.

#### Scenario: Shared projects on request
- **WHEN** Ann shared "Home" with Bob, and Bob sends `GET /api/todo-projects` and then `GET /api/todo-projects?include=shared`
- **THEN** the first list contains only Bob's own projects, and the second also "Home" with `owner` Ann, `parentId` `null` and Bob's `level`

#### Scenario: Owner's shared flag
- **WHEN** Ann shared "Home" with Bob and lists her projects
- **THEN** "Home" and its subproject "Garden" have `shared` `true` and `level` `owner`

### Requirement: Shared projects on the todos page
The side panel on `/todos` SHALL show, below the user's own projects, a heading "Shared with me" / "Mit mir geteilt" when anything is shared with them, and below it each owner's name, or slug when they have no name, with the projects that owner shares with them as trees from the topmost shared projects, sorted as the user's own projects are, with their colours, titles and numbers of open todos. They can be collapsed and expanded. Their menus offer only what the user's level allows. The user's own shared projects show a share icon. The header of a shared project shows "Shared by <name>" / "Geteilt von <name>". With the level `read`, the list and the board show the todos without drag handles, "Add todo", "Add section" or menus, the checkboxes are disabled with the tooltip "You can only view this project" / "Du kannst dieses Projekt nur ansehen", and the todo dialog can't be edited.

#### Scenario: Shared tree in the side panel
- **WHEN** Ann shared "Home" with its subproject "Garden" with Bob
- **THEN** Bob's side panel shows "Home" below "Ann" under "Shared with me", with "Garden" below it

#### Scenario: Read-only list
- **WHEN** Bob has the level `read` on "Home" and opens it
- **THEN** the list shows the todos with disabled checkboxes and without "Add todo" or drag handles

#### Scenario: Owner sees the share icon
- **WHEN** Ann shared "Home" and opens `/todos`
- **THEN** "Home" shows a share icon in her side panel

### Requirement: Project share dialog
The menu of a project, in the side panel and in the project's header, SHALL offer "Share project" / "Projekt teilen" to the project's owner. It opens the share dialog for the project, as for a dashboard but without the "Public" switch, titled with the project's title. People the project is shared with don't get the action.

#### Scenario: Share a project
- **WHEN** Ann chooses "Share project" on "Home", chooses "Can edit" and invites `bob@example.org`
- **THEN** the dialog lists `bob@example.org` as "Invited" with the level `edit`, and has no "Public" switch

#### Scenario: Not for others
- **WHEN** Bob opens the menu of "Home", which Ann shared with him at the level `edit`
- **THEN** it has no "Share project"
