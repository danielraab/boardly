# Design

## Context

See `proposal.md` for the motivation, and the `folder-sharing` and `sharing` specs for the behaviour.

The archived `add-sharing-groups-dashboards` change created `shares` and `invitations` with a `favourite_folder_id` column, and a generic `/api/shares/{type}/{id}` path. Only `dashboard` is valid for now. `add-dashboard-editing` added the level `edit`, changing a share's level, raising a share on accept, and widget ownership. This change builds on both, and `add-dashboard-editing` has to be archived first.

The favourites store is owner-scoped: every method takes `userID` and filters on it. `favourite_nodes` has `FOREIGN KEY (parent_id, user_id) REFERENCES favourite_nodes (id, user_id)`, so a node can't have a parent in another tree. `favourites.Scope{UserID, RootID}` already limits app tokens to one subtree. Nodes outside it behave as if they didn't exist, and its root can't be renamed, moved or deleted (`ErrRootImmutable`, 400 `root_immutable`).

Widgets resolve through `dashboards.Viewer` and call `Subtree`, `FolderLinks` and `RecentLinks` with the widget owner's ID. The results are cached per request under `(ownerID, folderID, …)`.

## Goals / Non-Goals

**Goals:**
- Folder sharing at `read` and `edit` that reuses `Scope` and the existing owner-scoped store, so a handler that forgets the access check finds nothing.
- One access rule (highest level on the node or any ancestor) used by the API, the shared view and widgets.
- Widgets can show shared folders without publishing anyone's data beyond the people who already have access.

**Non-Goals:**
- Sharing single links or the tree's root.
- Public folders.
- Connected apps or app tokens on shared folders.
- The link widget picking a favourite from a shared folder.
- Notes and categories, which are the next roadmap change.
- "Only delete your own" or other rules based on `created_by`. The column is only displayed for now.

## Decisions

### Access is resolved first, then the owner-scoped store runs

A new `favourites.Access` resolves a node ID and a viewer into `(ownerID, level, scope)`:

1. Load the node without a user filter to find its `user_id` (the owner). If the viewer is the owner, the level is `owner` and the usual path runs unchanged.
2. Otherwise, one recursive CTE walks from the node up to the root and joins `shares` on `favourite_folder_id`. It matches `user_id = viewer` or `group_id IN (viewer's groups)`, and takes the highest level. It also returns the topmost ancestor that carries a matching share. That ancestor is the `Scope.RootID`, and the level returned for each folder on the path decides `edit` on the parent.
3. An owner scheduled for deletion gives no access (join `users.deletion_scheduled_at IS NULL`, as `Lookup` does for dashboards).

The handler then calls the existing store with `ownerID`. Each operation checks this rule:

| Operation | Needs |
|---|---|
| read node / subtree | `read` on node |
| create in folder F | `edit` on F |
| update, delete node X | `edit` on parent(X) |
| move X into F | `edit` on parent(X) and on F, same owner |
| bulk | the rule above for every node and target |
| offline GET | `read` on link |
| offline POST | `edit` on link |

The rule "`edit` on the parent" covers the share's root without a special case: the parent of a share root is never shared at a higher level, or else that share would be the root. It also covers the mixed case "read on Recipes, edit on Italian", where "Italian" itself stays fixed. Requests for a share root answer `root_immutable`, as through an app token. Every other refusal answers 404 `not_found`, so a reader can't tell which nodes exist beyond what they already see.

Alternatives: a `SharedStore` with its own queries duplicates every operation. Copying `Scope` checks into each handler without a central `Access` scatters the "highest level on an ancestor" logic.

### Same routes, one new listing

`PATCH/DELETE /api/favourites/{id}`, `POST /api/favourites` (by `parentId`), `/move`, `/bulk` and the offline routes accept shared nodes through `Access`. Only the listing needs something new: `GET /api/favourites?shared=<id>` returns the subtree, the owner, and `level` on the root and on every folder whose level is higher than its parent's. The frontend derives each node's level from the nearest ancestor with a `level`. `GET /api/favourites` without the parameter is unchanged and never contains shared nodes.

The shared view uses a query parameter, because `/favourites/<x>` sub-paths could shadow `/<user-slug>/<dashboard-slug>` for a user with the slug `favourites`. The page is the existing favourites page in a shared mode, so search, the tag filter, collapse state and `?folder=` work the same.

### Tags stay the owner's

Writes go through the owner-scoped store, so `EnsureTagsTx(ownerID, …)` attaches or creates the owner's tags, case-insensitively as today. Suggestions and the tag filter for share holders use `GET /api/tags?shared=<id>`, backed by `SuggestTagsIn` and `ListTagsIn`, which only consider tags linked to nodes inside the scope. Renaming, merging and deleting tags stays owner-only, because renaming, merging or deleting a tag reaches links outside the shared folder.

### `created_by` on `favourite_nodes`

Migration `0033_folder_sharing.sql`:

```sql
ALTER TABLE favourite_nodes ADD COLUMN created_by TEXT REFERENCES users (id) ON DELETE SET NULL;
UPDATE favourite_nodes SET created_by = user_id;
CREATE UNIQUE INDEX shares_folder_user  ON shares (favourite_folder_id, user_id)  WHERE favourite_folder_id IS NOT NULL AND user_id IS NOT NULL;
CREATE UNIQUE INDEX shares_folder_group ON shares (favourite_folder_id, group_id) WHERE favourite_folder_id IS NOT NULL AND group_id IS NOT NULL;
CREATE UNIQUE INDEX invitations_folder_email ON invitations (favourite_folder_id, email) WHERE favourite_folder_id IS NOT NULL;
```

SQLite allows `ADD COLUMN` with a reference when its default is NULL, so the table isn't rebuilt. `Create` takes the acting user's ID as `created_by`. Import and app tokens pass the owner. The API sets `createdBy` only when `created_by` is set and differs from `user_id`, and resolves the name and slug in one join. The dashboard lookup never includes it, because dashboard viewers may not know the person.

Alternatives: deriving "added by" from an audit log needs a log that doesn't exist. `NOT NULL` would block deleting accounts whose nodes live in others' trees.

### Shares and invitations get the type `folder`

`shares` and `invitations` already have the columns, so the work is a resolver for the type `folder`. It confirms the folder belongs to the caller, refuses the root and links, and supplies the title. The accept flow and the invitation mail job are type-agnostic apart from the title and the redirect target. The mail template gets a folder variant of the sentence in en and de.

### Widgets on shared folders: owner, data owner and viewer

A folder widget keeps `rootFolderId` / `folderId` as its config. Resolving it:

```
 widget owner W, folder F, data owner D = owner of F, viewer V
 ───────────────────────────────────────────────────────────────
 D == W            → today's behaviour
 D != W:
   W has no access to F → W sees "no longer available"; others: left out
   V == W            → shown
   V signed out      → left out
   flag off          → left out (placeholder for editors)
   V == D or access(V, F) ≥ read → shown
   otherwise         → left out (placeholder for editors)
```

Data is read with `ownerID = D`, so the cached `Subtree`/`FolderLinks`/`RecentLinks` calls and their cache keys work unchanged. `dashboards.Viewer` gets the viewer's own user ID (signed-out: `""`). `Access` results are cached per request under `(viewerID, folderID)`, so a dashboard with several widgets on the same folder runs one CTE per folder and viewer. A widget on a shared folder never offers details or "add", which keeps the details dialog and its owner-only actions out of the shared case.

On save, a widget whose folder isn't the owner's must have `access(W, F) ≥ read`. Kinds get an optional `Check` hook for this, which `SaveLayout` calls only for widgets that are new or whose stored config changed, so a later loss of access doesn't block saving the rest of the layout, as with deleted folders today. Imports don't run it: an imported widget keeps a reference it can't resolve, as it always has, and shows it as missing or unavailable.

Alternatives: (a) only the widget owner's own folders leaves out a common wish. (b) Showing it only to the widget owner makes "Show to other viewers" meaningless. Publishing a shared folder's contents through someone else's widget leaks data the folder's owner never made public, so viewers always need their own access.

### Export and import

The export reads the user's own tree as today, which includes nodes others added. `created_by` isn't added to the document. The import calls `Create` with the importing user as actor. The table coverage test lists `favourite_nodes.created_by` as left out on purpose. The format version stays.

## Risks / Trade-offs

- [An editor adds many links or offline captures to someone else's tree, and this uses the owner's storage] → The level is the owner's choice. Captures keep the per-person limit, and the owner can lower or remove the share.
- [Tags created by editors appear in the owner's tag list] → Intended: they are on the owner's links. The owner can rename, merge or delete them.
- ["Added by" shows an editor's name and slug to everyone with access to the folder, including people who don't know them] → This is the same exposure as a dashboard owner's name on a shared dashboard. Only name and slug are shown, never the address.
- [The recursive access query runs on every request for a shared node] → It walks only up from one node, and trees are shallow. The owner path skips it.
- [A share root's owner moves it under another shared folder] → Access becomes the highest of both shares, by the rule. That's expected, because the owner chose it.
- [A widget on a shared folder disappears for viewers who lose their access] → Intended. The widget owner still sees it, and editors see the placeholder.

## Migration Plan

1. Archive `add-dashboard-editing`.
2. `0033_folder_sharing.sql` adds a nullable column, fills it and adds indexes. Existing data keeps working, and no folder is shared until someone shares it.
3. Rollback: deploy the previous version. It ignores `created_by` and the new indexes, and it rejects the share type `folder` with 404. Folder shares that already exist stay in the table without effect.

## Marking shared folders in the owner's tree

The owner's tree (`GET /api/favourites`) carries `shared: true` on folders with at least one share, so the favourites page can show the share icon without a request per folder. Open invitations don't count. The shared listing and the widget loaders never set it.

## Shared folder view on the frontend

The favourites page shows a shared folder at `/favourites?shared=<id>` with the same tree, search, tag filter and drag and drop as the own tree. The client derives what each row offers from the listing's `level` marks: adding needs `edit` on the folder, changing, moving and deleting a node needs `edit` on its parent, as on the server, which stays the authority. Selection mode, "Manage tags" and the share action are left out there: bulk changes and tags are the owner's, and the bulk move dialog only knows the own tree. Tag suggestions in the link dialog come from `GET /api/tags?shared=<id>`.
