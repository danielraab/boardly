# Spec Delta

## Purpose

Decides what people a favourite folder is shared with can see and do in it, how a shared folder is shown, who added its nodes, and how widgets show folders shared with their owner.

## ADDED Requirements

### Requirement: Shareable folders
The owner of a folder SHALL be able to share it at the level `read` or `edit` (see the `sharing` capability). Sharing a folder includes every folder and link below it, including nodes added later. The root folder of a tree and links can't be shared. A node that is moved out of a shared folder is no longer shared through it, and a node that is moved into one is.

#### Scenario: Shared with its contents
- **WHEN** Ann shares "Recipes", which contains the folder "Italian" with the link "Pasta", with Bob
- **THEN** Bob can see "Recipes", "Italian" and "Pasta"

#### Scenario: Moved out
- **WHEN** Ann moves "Pasta" from the shared "Recipes" into her private folder "Work"
- **THEN** Bob can no longer see "Pasta"

#### Scenario: Root folder
- **WHEN** Ann tries to share the root folder of her tree
- **THEN** the server responds 400 with `cannot_share_root` and nothing is shared

### Requirement: Access to a shared node
A person's level on a node in someone else's tree SHALL be the highest level among the shares that match them (the share with them and the shares with every group they belong to), on the node itself and on every folder above it. Without such a share, the node behaves as if it didn't exist, and every response is the same as for a node that doesn't exist. Access never comes from public dashboards or app tokens. While the tree's owner is scheduled for deletion, nobody else has access.

#### Scenario: Inherited level
- **WHEN** Ann shares "Recipes" with Bob at the level `edit`
- **THEN** Bob has the level `edit` on "Italian" and "Pasta" inside it

#### Scenario: Higher level further down
- **WHEN** Ann shares "Recipes" with Bob at the level `read` and "Recipes/Italian" at the level `edit`
- **THEN** Bob has `read` on "Recipes" and `edit` on "Italian" and everything in it

#### Scenario: Node outside the shared folder
- **WHEN** Bob requests a node of Ann's folder "Work", which isn't shared with him
- **THEN** the server responds 404 as for a node that doesn't exist

### Requirement: What the read level allows
A person with the level `read` on a node SHALL be able to see it and, for a link, open it, see its title, URL, favicon, description, preview, tags and "Added by", open its details and view its offline copy. They can search the shared folder and filter it by tag. They can't create, change, move or delete nodes, change tags or request an offline copy; such requests respond 404 `not_found`.

#### Scenario: Reader opens a link
- **WHEN** Bob has the level `read` on "Recipes" and opens its shared view
- **THEN** he sees its folders and links with their tags and can open the links

#### Scenario: Reader can't change
- **WHEN** Bob has the level `read` on "Recipes" and sends `PATCH /api/favourites/{id}` for "Pasta"
- **THEN** the server responds 404 with `not_found` and "Pasta" is unchanged

### Requirement: What the edit level allows
A person with the level `edit` on a folder SHALL be able to add folders and links to it. To change, move or delete a node, they need the level `edit` on its parent folder. So the folder a share is on, and every folder that only the share gives them, can't be renamed, moved or deleted by them. Moves are only possible between folders of the same tree on which they have the level `edit`. Deleting a folder with "move its contents up" is allowed when they may delete the folder. Bulk actions are allowed when every selected node and the target are allowed. Every node and tag they create belongs to the folder's owner. Requests that the level doesn't allow respond 404 `not_found`, and requests for the folder a share is on respond as they do for the root folder of a tree.

#### Scenario: Editor adds a link
- **WHEN** Bob has the level `edit` on "Recipes" and adds the link "Risotto" to "Italian"
- **THEN** "Risotto" belongs to Ann's tree, and Ann sees it in "Italian"

#### Scenario: Shared folder stays fixed
- **WHEN** Bob has the level `edit` on "Recipes" and tries to rename, move or delete "Recipes"
- **THEN** the server rejects it and "Recipes" is unchanged

#### Scenario: Higher level only further down
- **WHEN** Bob has the level `read` on "Recipes" and `edit` on "Recipes/Italian" and tries to rename "Italian"
- **THEN** the server rejects it, because he doesn't have the level `edit` on "Recipes"

#### Scenario: Move into another tree
- **WHEN** Bob tries to move "Pasta" from Ann's shared folder into his own tree
- **THEN** the server responds 404 with `not_found` and "Pasta" stays in Ann's tree

#### Scenario: Bulk delete with a node outside
- **WHEN** Bob sends a bulk delete for "Pasta" and a node of Ann's private folder "Work"
- **THEN** the server responds 404 with `not_found` and nothing is deleted

### Requirement: Owner-only favourites features
Renaming, merging and deleting tags (`PATCH` and `DELETE /api/tags/{id}`), bookmark import, app tokens, and the shares and invitations of a folder SHALL stay with the tree's owner. People with access to a shared folder can't use them for it, whatever their level.

#### Scenario: Editor can't rename a tag
- **WHEN** Bob has the level `edit` on "Recipes" and sends `PATCH /api/tags/{id}` for one of its tags
- **THEN** the server responds 404 with `not_found`

#### Scenario: App token
- **WHEN** Bob creates an app token with `rootId` set to Ann's shared folder
- **THEN** the server responds 400 with `invalid_root`

### Requirement: Tags in shared folders
People with access to a shared folder SHALL see the tags of its links. The tags offered to them, as suggestions while editing and in the tag filter, SHALL be only tags that are on links inside the shared folder they are viewing. A tag name that an editor types and that the owner already has, in any case, attaches the owner's tag. A new name creates a tag of the owner. `GET /api/tags?shared=<id>` answers as `GET /api/tags` does, with `q` for suggestions or `all=true` for the list, but only with the tags on links inside the folder `id`, for anyone with access to it; for others it responds 404 `not_found`.

#### Scenario: Suggestions from the shared folder only
- **WHEN** Ann has the tag "italian" on a link in "Recipes" and the tag "salary" only in "Work", and Bob types "" or "s" in a tag input in "Recipes"
- **THEN** "salary" is never suggested

#### Scenario: Existing tag of the owner
- **WHEN** Ann has the tag "Quick" on a link in "Work" and Bob tags a link in "Recipes" with "quick"
- **THEN** the link gets Ann's tag "Quick"

### Requirement: Offline copies in shared folders
People with the level `read` on a link SHALL be able to get its offline copy status, article and screenshot. People with the level `edit` can request a new capture. The copy stays the owner's, and the limit of 30 requests per hour applies to the person who asks.

#### Scenario: Reader views a copy
- **WHEN** Bob has the level `read` on "Recipes" and requests the article of "Pasta"
- **THEN** the server responds with the article

#### Scenario: Reader can't capture
- **WHEN** Bob has the level `read` and sends `POST /api/favourites/{id}/offline` for "Pasta"
- **THEN** the server responds 404 with `not_found`

### Requirement: Added by
Every node SHALL record who created it. Nodes that existed before this capability, imported nodes and nodes created through app tokens are recorded as created by the tree's owner. In the API, a node created by someone other than the tree's owner has `createdBy` with that person's `id`, `slug` and `name`; otherwise `createdBy` is left out. When that person's account is deleted, the node stays and `createdBy` is left out. The favourites page and the details dialog SHALL show "Added by <name>" / "Hinzugefügt von <name>" with the name, or the slug when there is no name, for such nodes, to the owner and to everyone with access. Dashboard lookup responses SHALL NOT contain `createdBy`.

#### Scenario: Link added by an editor
- **WHEN** Bob adds "Risotto" to Ann's shared "Recipes" and Ann opens her favourites
- **THEN** "Risotto" shows "Added by Bob"

#### Scenario: Owner's own link
- **WHEN** Ann adds a link herself
- **THEN** the link shows no "Added by"

#### Scenario: Editor's account deleted
- **WHEN** Bob's account is deleted
- **THEN** "Risotto" stays in Ann's tree and shows no "Added by"

### Requirement: Shared folder view
`/favourites?shared=<id>` SHALL show the folder with that ID, shared with the signed-in user, and everything below it, in the same tree as the favourites page. Above it, the page shows the folder's name, "Shared by <name>" / "Geteilt von <name>" with the owner's name or slug, and "Can view" / "Kann ansehen" or "Can edit" / "Kann bearbeiten" for the user's level on it. The page offers only the actions the user's level allows on each node, and no actions to manage tags, import bookmarks or share. Search and the tag filter work within the shared folder. `?folder=<id>` can be combined with it to open a folder inside. For an ID that isn't shared with the user, the page says that the folder isn't available and links to "Shared with me". Signed-out visitors are sent to `/login`.

The page loads `GET /api/favourites?shared=<id>`, which responds with `node`, the folder with its subtree as for the user's own tree, `owner` (`id`, `slug`, `name`) and `level`, and with `level` on every folder whose level is higher than its parent's. An ID that isn't shared with the user responds 404 `not_found`.

#### Scenario: Reader's view
- **WHEN** Bob has the level `read` on "Recipes" and opens its shared view
- **THEN** the page shows "Recipes", "Shared by Ann" and "Can view", and no add, edit, move, delete or selection actions

#### Scenario: Mixed levels
- **WHEN** Bob has `read` on "Recipes" and `edit` on "Recipes/Italian" and opens the shared view of "Recipes"
- **THEN** "Italian" offers adding links and folders, its contents offer edit, move and delete, and "Italian" itself offers none of these

#### Scenario: No longer shared
- **WHEN** Ann removes the share and Bob reloads the shared view
- **THEN** the page says the folder isn't available and links to "Shared with me"

### Requirement: Widgets on shared folders
The folder setting of the favourite explorer, the link list and the recent favourites widget SHALL also offer the folders shared with the widget's owner, below the owner's own folders under "Shared with me" / "Mit mir geteilt", each with its owner's name. Saving such a widget requires that its owner has at least the level `read` on the folder at that time; otherwise the layout is rejected with 400 and `invalid_layout`. The tag offered by a link list on such a folder is one of the tags on links inside it.

Such a widget SHALL show the data of the folder's owner, limited to that folder, as the widget kind describes for its own folders. Its owner sees it while they have access. Anyone else sees it only when its "Show to other viewers" is on and they have their own access to the folder: they own it or have at least the level `read` on it. It is left out for everyone else, including signed-out visitors, and people who can edit the layout see the placeholder described in the `widget-ownership` capability. It has no details buttons and no action to add a favourite. When its owner no longer has access, it shows "This folder is no longer available" / "Dieser Ordner ist nicht mehr verfügbar" to its owner and is left out for others. Next to "Show to other viewers", its settings dialog says "Shown only to people who also have access to this folder." / "Nur für Personen sichtbar, die auch Zugriff auf diesen Ordner haben."

#### Scenario: Pick a shared folder
- **WHEN** Bob has access to Ann's "Recipes" and opens the folder setting of a new link list
- **THEN** it offers his own folders and, under "Shared with me", "Recipes" with Ann's name

#### Scenario: Viewer with their own access
- **WHEN** Bob's dashboard "Home" is shared with Carol and Dave, Bob's link list on Ann's "Recipes" has "Show to other viewers" on, and Ann shared "Recipes" with Carol but not with Dave
- **THEN** Carol sees the link list and Dave's response contains no trace of it

#### Scenario: Public dashboard
- **WHEN** Bob's dashboard "Home" with that link list is public and a signed-out visitor opens it
- **THEN** the response contains no trace of the link list

#### Scenario: Folder owner views
- **WHEN** Ann opens Bob's dashboard "Home", which is shared with her
- **THEN** Ann sees the link list on her "Recipes"

#### Scenario: Access removed
- **WHEN** Ann removes the share of "Recipes" with Bob
- **THEN** Bob's link list shows "This folder is no longer available" to Bob, and Carol no longer gets it

#### Scenario: No details buttons
- **WHEN** Bob views his explorer on Ann's "Recipes"
- **THEN** it shows no details buttons and no action to add a favourite

#### Scenario: Folder not shared
- **WHEN** a client saves a layout with a link list whose folder is a folder of Ann that isn't shared with Bob
- **THEN** the server responds 400 with `invalid_layout`
