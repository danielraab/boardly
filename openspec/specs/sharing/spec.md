# sharing Specification

## Purpose

Lets the owner of a dashboard give specific users and groups access to it, and shows each user what others have shared with them.

## Requirements

### Requirement: Shares
The owner of a dashboard SHALL be able to share it with a group they belong to, and with a person who accepted an invitation (see the `invitations` capability), at the level `read` or `edit`. No share means no access. A dashboard has at most one share per user and one per group. A share belongs to the dashboard's owner, and only the owner can see, change the level of or remove the dashboard's shares. Deleting the dashboard, the user or the group removes the share.

#### Scenario: Share through an accepted invitation
- **WHEN** Bob accepts Ann's invitation to the dashboard "Work"
- **THEN** Bob can open `/ann/work`

#### Scenario: Remove a share
- **WHEN** Ann removes the share of "Work" with Bob
- **THEN** Bob gets the not-found page at `/ann/work`

#### Scenario: Deleted group
- **WHEN** Ann shared "Work" with the group "Family" and the group is deleted
- **THEN** the share no longer exists and the group's former members who have no other access get the not-found page

#### Scenario: Change the level
- **WHEN** Ann changes the share of "Work" with Bob from `read` to `edit`
- **THEN** Bob can edit the layout of "Work"

### Requirement: Effective access
A viewer's access to a dashboard SHALL be full when they own it. Otherwise it SHALL be the highest level among all shares that match the viewer: the share with the viewer and the shares with every group the viewer belongs to. Shares only add access, so no share or group can take away access another one gives. A viewer with no matching share and a dashboard that isn't public has no access, and every response is the same as for a dashboard that doesn't exist.

#### Scenario: Access through a group
- **WHEN** Ann shared "Work" with "Family" and Bob is a member of "Family"
- **THEN** Bob can open `/ann/work`

#### Scenario: Access removed with the membership
- **WHEN** Bob has access to "Work" only through "Family" and is removed from "Family"
- **THEN** Bob gets the not-found page at `/ann/work`

#### Scenario: Two sources of access
- **WHEN** Ann shared "Work" with Bob and with "Family", Bob is a member of "Family", and Ann removes the share with Bob
- **THEN** Bob can still open `/ann/work` through "Family"

### Requirement: Viewers of a shared dashboard
A person a dashboard is shared with at the level `read` SHALL see it as a visitor of a public dashboard does: they get the same fields, and widgets with "Show to other viewers" off are left out. A person with the level `edit` can also edit its layout as the `dashboard-editing` and `widget-ownership` capabilities describe. Neither can change the dashboard's title, slug, column settings, flags or shares, or delete it, and `GET /api/dashboards` doesn't list it for them.

#### Scenario: Widget that isn't shown to others
- **WHEN** Ann shared "Work" with Bob and a note widget on it has "Show to other viewers" off
- **THEN** Bob doesn't get that widget

#### Scenario: No management
- **WHEN** Ann shared "Work" with Bob and Bob sends `PATCH /api/dashboards/{id}` with its ID
- **THEN** the server responds 404 with `not_found` and "Work" is unchanged

#### Scenario: Editor can't manage the dashboard
- **WHEN** Ann shared "Work" with Bob at the level `edit` and Bob sends `PATCH /api/dashboards/{id}` with its ID
- **THEN** the server responds 404 with `not_found` and "Work" is unchanged

### Requirement: Shares of accounts scheduled for deletion
While the owner's account is scheduled for deletion, their dashboards SHALL NOT be visible through shares, and they SHALL NOT appear on the "Shared with me" page of others. When the deletion is cancelled, the shares work again.

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann shared "Work" with Bob and Ann's account is scheduled for deletion
- **THEN** Bob gets the not-found page at `/ann/work`

#### Scenario: Deletion cancelled
- **WHEN** Ann cancels the scheduled deletion
- **THEN** Bob can open `/ann/work` again

### Requirement: Share dialog
The share action SHALL open a dialog titled "Share <title>" / "<title> teilen" for the dashboard, available only to its owner. It SHALL contain:
- a "Public" / "Öffentlich" switch with the existing hint, which saves right away;
- a field to invite someone by email address, with an explanation that registered users get a link to accept;
- a choice of the groups the owner belongs to, with a link to `/groups` when they belong to none;
- a choice of the level for an invitation or a group, "Can view" / "Kann ansehen" (default) or "Can edit" / "Kann bearbeiten";
- the list of people and groups with access, each showing its level as a choice of "Can view" and "Can edit" that saves right away, and a remove action, and the open invitations as described in the `invitations` capability;
- a hint, shown when the list contains a group or a group is selected: "Group admins decide who is in a group. Anyone they add gets access." / "Gruppen-Admins entscheiden, wer in einer Gruppe ist. Alle, die sie hinzufügen, erhalten Zugriff."

Server errors are shown in the dialog. There is no way to search for or look up people.

#### Scenario: Invite someone
- **WHEN** Ann opens the share dialog of "Work", enters `bob@example.org` and invites that address
- **THEN** `bob@example.org` appears in the list with "Invited", whether or not an account exists for it

#### Scenario: Invite to edit
- **WHEN** Ann chooses "Can edit" and invites `bob@example.org`
- **THEN** the invitation has the level `edit`

#### Scenario: Make public
- **WHEN** Ann turns on "Public" in the dialog
- **THEN** the dashboard is public without any further save action

#### Scenario: Group hint
- **WHEN** Ann selects the group "Family" in the dialog
- **THEN** the hint about group admins is shown

#### Scenario: Change the level in the list
- **WHEN** Ann changes Bob's entry from "Can view" to "Can edit"
- **THEN** Bob's share has the level `edit` without any further save action

#### Scenario: Remove access
- **WHEN** Ann removes Bob in the dialog
- **THEN** Bob disappears from the list and no longer has that share

### Requirement: Shared with me page
`/shared` SHALL be available only to signed-in users; signed-out visitors are sent to `/login`. It shows the heading "Shared with me" / "Mit mir geteilt" and lists the dashboards shared with the user, directly or through a group, each once, with its title linking to `/<owner-slug>/<dashboard-slug>`, the owner's name, or their slug when they have no name, and "Can edit" / "Kann bearbeiten" when the user's effective level is `edit`. The list is sorted by title, ignoring case, then by owner slug. It doesn't list the user's own dashboards or dashboards that are only public. Above the list, the page shows the user's open invitations (see the `invitations` capability), each with who sent it, what it is for and an "Accept" / "Annehmen" action. After accepting, the invitation disappears and a dashboard appears in the list. Without invitations and dashboards, the page shows an empty state.

The page loads `GET /api/shared-with-me`, which responds with `dashboards`, each with `ownerSlug`, `ownerName`, `slug`, `title` and `level`, the user's effective level. Requests without a session get 401.

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/shared`
- **THEN** the browser shows `/login`

#### Scenario: Direct and group share
- **WHEN** Bob accepted an invitation to "Work" and Ann also shared it with a group Bob belongs to
- **THEN** Bob's page lists "Work" once, with Ann's name and the link `/ann/work`

#### Scenario: Highest level
- **WHEN** Ann shared "Work" with Bob at the level `read` and with a group Bob belongs to at the level `edit`
- **THEN** Bob's page lists "Work" once with "Can edit"

#### Scenario: Own dashboard shared with a group
- **WHEN** Ann shared "Work" with a group Ann belongs to
- **THEN** Ann's page doesn't list "Work"

#### Scenario: Public dashboard
- **WHEN** Ann's dashboard "Home" is public but isn't shared with Bob
- **THEN** Bob's page doesn't list "Home"

#### Scenario: Open invitation
- **WHEN** Bob has an open invitation from Ann to "Work" and opens the page
- **THEN** the page shows the invitation with Ann's name and "Work", and "Work" isn't in the list until Bob activates "Accept"

#### Scenario: Accept on the page
- **WHEN** Bob activates "Accept" for the invitation to "Work"
- **THEN** the invitation disappears and "Work" is in the list

#### Scenario: Empty
- **WHEN** nothing is shared with Bob and Bob has no open invitations
- **THEN** the page shows the empty state

### Requirement: Dashboard shares API
The API SHALL provide, for signed-in users only and for dashboards they own:
- `GET /api/shares/dashboard/{id}`: responds with `shares`, each with its `id`, its `level` and either a `user` (`id`, `slug`, `name`) or a `group` (`id`, `name`), and with `invitations`, the open invitations as described in the `invitations` capability. Users are sorted before groups, each by name, ignoring case.
- `POST /api/shares/dashboard/{id}`: share with a group, from `groupId` and `level`. Responds 201 with the share.
- `PATCH /api/shares/dashboard/{id}/{shareId}`: change a share's level, from `level`. Responds 200 with the share.
- `DELETE /api/shares/dashboard/{id}/{shareId}`: remove a share. Responds 204.

#### Scenario: Share with a group and list
- **WHEN** Ann, a member of "Family", sends `POST /api/shares/dashboard/{id}` with its `groupId` and the level `read`, and then lists the shares
- **THEN** the first response is 201 and the list contains a share with "Family" and the level `read`

#### Scenario: No email address of a person with access
- **WHEN** Ann lists the shares of a dashboard shared with Bob
- **THEN** the entry for Bob doesn't contain Bob's email address

#### Scenario: Share for editing
- **WHEN** Ann shares "Work" with "Family" at the level `edit`
- **THEN** the server responds 201 with the level `edit`

#### Scenario: Change a share's level
- **WHEN** Ann sends `PATCH /api/shares/dashboard/{id}/{shareId}` with the level `edit` for Bob's share
- **THEN** the server responds 200 with the level `edit`

### Requirement: Dashboard shares API errors
The shares API SHALL respond:
- 404 `not_found` for a dashboard the user doesn't own, an unknown share or an unknown resource type in the path;
- 400 `invalid_share_level` for any level other than `read` and `edit`;
- 404 `group_not_found` when the group doesn't exist or the owner isn't a member of it;
- 409 `already_shared` when the dashboard is already shared with that group;
- 401 for requests without a session.

#### Scenario: Unknown level
- **WHEN** a client sends the level `admin`
- **THEN** the server responds 400 with `invalid_share_level`

#### Scenario: Group the owner isn't in
- **WHEN** Ann sends the ID of a group Ann isn't a member of
- **THEN** the server responds 404 with `group_not_found`

#### Scenario: Viewer can't manage shares
- **WHEN** Ann shared "Work" with Bob and Bob requests `GET /api/shares/dashboard/{id}` for it
- **THEN** the server responds 404 with `not_found`

#### Scenario: Editor can't manage shares
- **WHEN** Ann shared "Work" with Bob at the level `edit` and Bob sends `PATCH /api/shares/dashboard/{id}/{shareId}` for his own share
- **THEN** the server responds 404 with `not_found` and the share is unchanged

#### Scenario: Duplicate share
- **WHEN** Ann shares "Work" with "Family" a second time
- **THEN** the server responds 409 with `already_shared`

### Requirement: Folder shares
The owner of a folder in their favourites SHALL be able to share it with a group they belong to, and with a person who accepted an invitation (see the `invitations` capability), at the level `read` or `edit`. A folder has at most one share per user and one per group. A share belongs to the folder's owner, and only the owner can see, change the level of or remove the folder's shares. Deleting the folder, the user or the group removes the share. What a share gives access to is described in the `folder-sharing` capability.

#### Scenario: Share through an accepted invitation
- **WHEN** Bob accepts Ann's invitation to the folder "Recipes"
- **THEN** Bob can open the shared view of "Recipes"

#### Scenario: Folder deleted
- **WHEN** Ann shared "Recipes" with Bob and deletes "Recipes"
- **THEN** the share no longer exists and "Recipes" is no longer on Bob's "Shared with me" page

#### Scenario: Folder moved by its owner
- **WHEN** Ann moves the shared "Recipes" into another of her folders
- **THEN** the share stays and Bob still has access to "Recipes"

### Requirement: Folder shares API
The API SHALL provide, for signed-in users only and for folders of their own favourites:
- `GET /api/shares/folder/{id}`: responds as `GET /api/shares/dashboard/{id}` does.
- `POST /api/shares/folder/{id}`: share with a group, from `groupId` and `level`. Responds 201 with the share.
- `PATCH /api/shares/folder/{id}/{shareId}`: change a share's level, from `level`. Responds 200 with the share.
- `DELETE /api/shares/folder/{id}/{shareId}`: remove a share. Responds 204.

The errors are those of the dashboard shares API. In addition, the root folder of a tree responds 400 with `cannot_share_root`, and the ID of a link, or of a folder the user doesn't own, responds 404 with `not_found`, also when the folder is shared with the user.

#### Scenario: Share a folder with a group
- **WHEN** Ann, a member of "Family", sends `POST /api/shares/folder/{id}` for "Recipes" with its `groupId` and the level `edit`
- **THEN** the server responds 201 with the level `edit`, and the list of the folder's shares contains "Family"

#### Scenario: Editor can't manage the folder's shares
- **WHEN** Ann shared "Recipes" with Bob at the level `edit` and Bob requests `GET /api/shares/folder/{id}` for it
- **THEN** the server responds 404 with `not_found`

#### Scenario: Link
- **WHEN** Ann sends `POST /api/shares/folder/{id}` with the ID of a link
- **THEN** the server responds 404 with `not_found`

### Requirement: Folder share dialog
On the favourites page, each folder of the user's own tree except the root SHALL have a "Share" / "Teilen" action, which opens the share dialog for the folder, as for a dashboard but without the "Public" switch. The dialog explains that sharing a folder includes everything in it. Folders that are shared show a share icon in the tree. The action isn't offered in a shared folder view.

#### Scenario: Share a folder
- **WHEN** Ann chooses "Share" on "Recipes", chooses "Can edit" and invites `bob@example.org`
- **THEN** the dialog lists `bob@example.org` as "Invited" with the level `edit`, and has no "Public" switch

#### Scenario: Shared icon
- **WHEN** Ann shared "Recipes" with "Family"
- **THEN** "Recipes" shows a share icon in her tree

#### Scenario: Root folder
- **WHEN** Ann looks at the actions of the root folder
- **THEN** there is no "Share" action

### Requirement: Shared folders on the Shared with me page
The "Shared with me" page SHALL also list the folders shared with the user, directly or through a group, in a section "Folders" / "Ordner" below the dashboards. Each folder is listed once, with its name linking to `/favourites?shared=<id>`, the owner's name, or their slug when they have no name, and "Can edit" / "Kann bearbeiten" when the user's effective level on it is `edit`. A folder inside another folder that is also shared with the user is listed only when the user's level on it is higher than on the folder above it. The list is sorted by name, ignoring case, then by owner slug. The page shows its empty state only when it has no invitations, dashboards, folders, categories or notes.

`GET /api/shared-with-me` SHALL also respond with `folders`, each with `id`, `name`, `ownerSlug`, `ownerName` and `level`.

#### Scenario: Shared folder listed
- **WHEN** Ann shared "Recipes" with a group Bob belongs to, at the level `read`
- **THEN** Bob's page lists "Recipes" with Ann's name under "Folders", linking to its shared view

#### Scenario: Nested share with the same level
- **WHEN** Ann shared "Recipes" and "Recipes/Italian" with Bob, both at the level `read`
- **THEN** Bob's page lists only "Recipes"

#### Scenario: Nested share with a higher level
- **WHEN** Ann shared "Recipes" with Bob at the level `read` and "Recipes/Italian" at the level `edit`
- **THEN** Bob's page lists "Recipes" and "Italian" with "Can edit"

#### Scenario: Only notes shared
- **WHEN** Bob has no invitations, dashboards or folders shared with him, and Ann shared "Groceries" with him
- **THEN** the page lists "Groceries" and doesn't show its empty state

### Requirement: Folders of accounts scheduled for deletion
While the owner's account is scheduled for deletion, their folders SHALL NOT be accessible through shares, and they SHALL NOT appear on the "Shared with me" page of others. When the deletion is cancelled, the shares work again.

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann shared "Recipes" with Bob and Ann's account is scheduled for deletion
- **THEN** Bob's "Shared with me" page doesn't list "Recipes", and its shared view says the folder isn't available

#### Scenario: Deletion cancelled
- **WHEN** Ann cancels the scheduled deletion
- **THEN** Bob can open the shared view of "Recipes" again

### Requirement: Note shares
The owner of a note SHALL be able to share it with a group they belong to, and with a person who accepted an invitation (see the `invitations` capability), at the level `read` or `edit`. A note has at most one share per user and one per group. A share belongs to the note's owner, and only the owner can see, change the level of or remove the note's shares. Deleting the note, the user or the group removes the share. What a share gives access to is described in the `note-sharing` capability.

#### Scenario: Share through an accepted invitation
- **WHEN** Bob accepts Ann's invitation to the note "Groceries"
- **THEN** Bob can open `/notes/<id of Groceries>`

#### Scenario: Note deleted
- **WHEN** Ann shared "Groceries" with Bob and deletes "Groceries"
- **THEN** the share no longer exists and "Groceries" is no longer on Bob's "Shared with me" page or `/notes`

### Requirement: Note shares API
The API SHALL provide, for signed-in users only and for notes they own:
- `GET /api/shares/note/{id}`: responds as `GET /api/shares/dashboard/{id}` does.
- `POST /api/shares/note/{id}`: share with a group, from `groupId` and `level`. Responds 201 with the share.
- `PATCH /api/shares/note/{id}/{shareId}`: change a share's level, from `level`. Responds 200 with the share.
- `DELETE /api/shares/note/{id}/{shareId}`: remove a share. Responds 204.

The errors are those of the dashboard shares API. The ID of a note the user doesn't own responds 404 with `not_found`, also when the note is shared with the user.

#### Scenario: Share a note with a group
- **WHEN** Ann, a member of "Family", sends `POST /api/shares/note/{id}` for "Groceries" with its `groupId` and the level `edit`
- **THEN** the server responds 201 with the level `edit`, and the list of the note's shares contains "Family"

#### Scenario: Editor can't manage the note's shares
- **WHEN** Ann shared "Groceries" with Bob at the level `edit` and Bob requests `GET /api/shares/note/{id}` for it
- **THEN** the server responds 404 with `not_found`

### Requirement: Note share dialog
The menu of the note editor page SHALL offer "Share note" / "Notiz teilen" after "Archive note" / "Unarchive note" to the note's owner, also for a note that hasn't been shared yet. It opens the share dialog for the note, as for a dashboard but without the "Public" switch, titled with the note's display title. On `/notes/new`, the action is offered only once the note was created. People the note is shared with don't get the action.

#### Scenario: Share a note
- **WHEN** Ann chooses "Share note" on "Groceries", chooses "Can edit" and invites `bob@example.org`
- **THEN** the dialog lists `bob@example.org` as "Invited" with the level `edit`, and has no "Public" switch

#### Scenario: Not for others
- **WHEN** Bob opens the menu of "Groceries", which Ann shared with him
- **THEN** it has no "Share note"

### Requirement: Shared notes on the Shared with me page
The "Shared with me" page SHALL also list the notes shared with the user, directly or through a group, in a section "Notes" / "Notizen" below the categories. A note in a category shared with the user is listed only when the user's level on the note is higher than on its category. Each note is listed once, with its display title linking to `/notes/<id>`, the owner's name, or their slug when they have no name, and "Can edit" / "Kann bearbeiten" when the user's effective level on it is `edit`. The list is sorted by display title, ignoring case, then by owner slug.

`GET /api/shared-with-me` SHALL also respond with `notes`, each with `id`, `title` (the note's title, or `null` when it has none), `firstLine` (the first line of text of its content, cut to 80 characters, or `null` when it has no text), `ownerSlug`, `ownerName` and `level`. The web app builds the display title from `title` and `firstLine` as the `notes` capability describes.

#### Scenario: Shared note listed
- **WHEN** Ann shared "Groceries" with a group Bob belongs to, at the level `read`
- **THEN** Bob's page lists "Groceries" with Ann's name under "Notes", linking to `/notes/<id>`

#### Scenario: Shared twice
- **WHEN** Ann shared "Groceries" with Bob at the level `read` and with "Family", which Bob belongs to, at the level `edit`
- **THEN** Bob's page lists "Groceries" once, with "Can edit"

#### Scenario: Note in a shared category
- **WHEN** Ann shared "Errands" with Bob at the level `read`, and "Groceries" in it at the level `read` too
- **THEN** Bob's page lists "Errands" under "Categories", and "Groceries" isn't listed under "Notes"

### Requirement: Notes of accounts scheduled for deletion
While the owner's account is scheduled for deletion, their notes SHALL NOT be accessible through shares, and they SHALL NOT appear on the "Shared with me" page or `/notes` of others. When the deletion is cancelled, the shares work again.

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann shared "Groceries" with Bob and Ann's account is scheduled for deletion
- **THEN** Bob's "Shared with me" page and `/notes` don't list "Groceries", and `/notes/<id>` shows him the not-found page

#### Scenario: Deletion cancelled
- **WHEN** Ann cancels the scheduled deletion
- **THEN** Bob can open "Groceries" again

### Requirement: Category shares
The owner of a note category SHALL be able to share it with a group they belong to, and with a person who accepted an invitation (see the `invitations` capability), at the level `read` or `edit`. A category has at most one share per user and one per group. A share belongs to the category's owner, and only the owner can see, change the level of or remove the category's shares. Deleting the category, the user or the group removes the share. What a share gives access to is described in the `category-sharing` capability.

#### Scenario: Share through an accepted invitation
- **WHEN** Bob accepts Ann's invitation to the category "Errands"
- **THEN** Bob can open `/notes?category=<id of Errands>`

#### Scenario: Category deleted
- **WHEN** Ann shared "Errands" with Bob and deletes "Errands"
- **THEN** the share no longer exists and "Errands" is no longer on Bob's "Shared with me" page or `/notes`

#### Scenario: Category moved by its owner
- **WHEN** Ann moves the shared "Errands" below another of her categories
- **THEN** the share stays and Bob still has access to "Errands"

### Requirement: Category shares API
The API SHALL provide, for signed-in users only and for categories they own:
- `GET /api/shares/category/{id}`: responds as `GET /api/shares/dashboard/{id}` does.
- `POST /api/shares/category/{id}`: share with a group, from `groupId` and `level`. Responds 201 with the share.
- `PATCH /api/shares/category/{id}/{shareId}`: change a share's level, from `level`. Responds 200 with the share.
- `DELETE /api/shares/category/{id}/{shareId}`: remove a share. Responds 204.

The errors are those of the dashboard shares API. The ID of a category the user doesn't own responds 404 with `not_found`, also when the category is shared with the user.

#### Scenario: Share a category with a group
- **WHEN** Ann, a member of "Family", sends `POST /api/shares/category/{id}` for "Errands" with its `groupId` and the level `edit`
- **THEN** the server responds 201 with the level `edit`, and the list of the category's shares contains "Family"

#### Scenario: Editor can't manage the category's shares
- **WHEN** Ann shared "Errands" with Bob at the level `edit` and Bob requests `GET /api/shares/category/{id}` for it
- **THEN** the server responds 404 with `not_found`

### Requirement: Shared categories on the Shared with me page
The "Shared with me" page SHALL also list the categories shared with the user, directly or through a group, in a section "Categories" / "Kategorien" between the folders and the notes. Each category is listed once, with its icon and title linking to `/notes?category=<id>`, the owner's name, or their slug when they have no name, and "Can edit" / "Kann bearbeiten" when the user's effective level on it is `edit`. A category below another category that is also shared with the user is listed only when the user's level on it is higher than on the category above it. The list is sorted by title, ignoring case, then by owner slug.

`GET /api/shared-with-me` SHALL also respond with `categories`, each with `id`, `title`, `icon`, `color`, `ownerSlug`, `ownerName` and `level`.

#### Scenario: Shared category listed
- **WHEN** Ann shared "Errands" with a group Bob belongs to, at the level `read`
- **THEN** Bob's page lists "Errands" with Ann's name under "Categories", linking to `/notes?category=<id>`

#### Scenario: Nested share with the same level
- **WHEN** Ann shared "Errands" and "Errands/Pharmacy" with Bob, both at the level `read`
- **THEN** Bob's page lists only "Errands"

#### Scenario: Nested share with a higher level
- **WHEN** Ann shared "Errands" with Bob at the level `read` and "Errands/Pharmacy" at the level `edit`
- **THEN** Bob's page lists "Errands" and "Pharmacy" with "Can edit"

### Requirement: Categories of accounts scheduled for deletion
While the owner's account is scheduled for deletion, their categories SHALL NOT be accessible through shares, and they SHALL NOT appear on the "Shared with me" page or `/notes` of others. When the deletion is cancelled, the shares work again.

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann shared "Errands" with Bob and Ann's account is scheduled for deletion
- **THEN** Bob's "Shared with me" page and side panel don't list "Errands", and its notes aren't on his `/notes`

### Requirement: Project shares
The owner of a todo project SHALL be able to share it with a group they belong to, and with a person who accepted an invitation (see the `invitations` capability), at the level `read` or `edit`. A project has at most one share per user and one per group. A share belongs to the project's owner, and only the owner can see, change the level of or remove the project's shares. Deleting the project, the user or the group removes the share. What a share gives access to is described in the `todo-project-sharing` capability.

#### Scenario: Share through an accepted invitation
- **WHEN** Bob accepts Ann's invitation to the project "Home"
- **THEN** Bob can open `/todos/<id of Home>`

#### Scenario: Project deleted
- **WHEN** Ann shared "Home" with Bob and deletes "Home"
- **THEN** the share no longer exists and "Home" is no longer on Bob's "Shared with me" page or `/todos`

#### Scenario: Project moved by its owner
- **WHEN** Ann moves the shared "Home" below another of her projects
- **THEN** the share stays and Bob still has access to "Home"

### Requirement: Project shares API
The API SHALL provide, for signed-in users only and for projects they own:
- `GET /api/shares/project/{id}`: responds as `GET /api/shares/dashboard/{id}` does.
- `POST /api/shares/project/{id}`: share with a group, from `groupId` and `level`. Responds 201 with the share.
- `PATCH /api/shares/project/{id}/{shareId}`: change a share's level, from `level`. Responds 200 with the share.
- `DELETE /api/shares/project/{id}/{shareId}`: remove a share. Responds 204.

The errors are those of the dashboard shares API. The ID of a project the user doesn't own responds 404 with `not_found`, also when the project is shared with the user.

#### Scenario: Share a project with a group
- **WHEN** Ann, a member of "Family", sends `POST /api/shares/project/{id}` for "Home" with its `groupId` and the level `edit`
- **THEN** the server responds 201 with the level `edit`, and the list of the project's shares contains "Family"

#### Scenario: Editor can't manage the project's shares
- **WHEN** Ann shared "Home" with Bob at the level `edit` and Bob requests `GET /api/shares/project/{id}` for it
- **THEN** the server responds 404 with `not_found`

### Requirement: Shared projects on the Shared with me page
The "Shared with me" page SHALL also list the todo projects shared with the user, directly or through a group, in a section "Projects" / "Projekte" after the notes. Each project is listed once, with a dot in its colour and its title linking to `/todos/<id>`, the owner's name, or their slug when they have no name, and "Can edit" / "Kann bearbeiten" when the user's effective level on it is `edit`. A project below another project that is also shared with the user is listed only when the user's level on it is higher than on the project above it. The list is sorted by title, ignoring case, then by owner slug.

`GET /api/shared-with-me` SHALL also respond with `projects`, each with `id`, `title`, `color`, `ownerSlug`, `ownerName` and `level`.

#### Scenario: Shared project listed
- **WHEN** Ann shared "Home" with a group Bob belongs to, at the level `read`
- **THEN** Bob's page lists "Home" with Ann's name under "Projects", linking to `/todos/<id of Home>`

#### Scenario: Nested share with the same level
- **WHEN** Ann shared "Home" and "Home/Garden" with Bob, both at the level `read`
- **THEN** Bob's page lists only "Home"

### Requirement: Projects of accounts scheduled for deletion
While the owner's account is scheduled for deletion, their todo projects SHALL NOT be accessible through shares, and they SHALL NOT appear on the "Shared with me" page or `/todos` of others. When the deletion is cancelled, the shares work again.

#### Scenario: Owner scheduled for deletion
- **WHEN** Ann shared "Home" with Bob and Ann's account is scheduled for deletion
- **THEN** Bob's "Shared with me" page and side panel don't list "Home", and its todos respond 404 for him
