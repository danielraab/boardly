## Why

Dashboards can be shared, but favourites can't. Families and teams keep link collections together (recipes, tools, holiday planning) and want everyone to see them, and some people to add to them. This is the second change of the sharing roadmap in the archived `add-sharing-groups-dashboards` design. It delivers read and edit access together, because folders need no conflict handling: every change is a small, atomic operation.

## What Changes

- The owner of a folder can share it with a group they belong to, or invite an email address to it, at the level `read` or `edit`. Sharing a folder includes everything below it. A person's level on a node is the highest level of the shares on that node and on every folder above it. The tree's root folder and links can't be shared.
- People with `read` access can browse the shared folder, open its links, see tags, search and filter by tag, and view existing offline copies. People with `edit` access can also add, rename, re-tag, move and delete inside the folder, and request offline copies. To rename, move or delete a node, the person needs `edit` access to its parent. This keeps the shared folder itself fixed for everyone except its owner.
- Nodes never move between owners. Everything added to a shared folder belongs to the folder's owner, including new tags.
- Favourites get "Added by": each node records who created it (`created_by`). Nodes added by someone other than the owner show "Added by <name>" to everyone with access to the folder. When that account is deleted, the node stays and the attribution disappears.
- A shared folder opens at `/favourites?shared=<id>`. The page shows only that subtree, with its owner's name and the viewer's level, and offers only the actions the level allows.
- The "Shared with me" page lists shared folders next to dashboards. The share dialog, invitations, the invitation email and the invitation page support folders.
- The folder setting of the favourite explorer, link list and recent favourites widgets also offers folders shared with the widget's owner. Such a widget shows the folder owner's data. It is shown to another viewer only when "Show to other viewers" is on **and** that viewer has their own access to the folder. Public visitors never see it. It has no details buttons and no "add" action. When its owner loses access, it shows "This folder is no longer available".
- While the folder owner's account is scheduled for deletion, their shared folders are hidden from others, as their dashboards are.
- Shares of folders, tag management, bookmark import and app tokens stay with the owner. Connected apps (Karakeep, Linkwarden, Memos) keep seeing only the token owner's own folders. The link widget keeps offering only the owner's own favourites.

## Capabilities

### New Capabilities

- `folder-sharing`: access to shared folders, what each level allows, the shared folder view, "Added by", tags and offline copies for people with access, and widgets that show a folder shared with their owner.

### Modified Capabilities

- `sharing`: folder shares and their API, folders in the share dialog and on the "Shared with me" page, and hidden folders of accounts scheduled for deletion.
- `invitations`: invitations to folders, their email, preview, accepting and the invitation page.
- `favourites`: other users' nodes stay invisible except for folders shared with the user.
- `widget-ownership`: a widget on a folder shared with its owner reads the folder owner's data and is shown only to viewers with their own access to the folder.

## Impact

- **Order:** `add-dashboard-editing` has to be archived first, because this change modifies its `widget-ownership` capability and builds on its `sharing` and `invitations` requirements.
- **Backend:** a migration adds `favourite_nodes.created_by` (filled from `user_id`) and the partial unique indexes for folder shares and invitations. A share access check is added to `favourites` (resolve the real owner and the viewer's level, then call the store as the owner). The favourites, bulk, offline-copy and tag-suggestion handlers accept shared nodes. `shares` and `invitations` accept the type `folder`. The widget lookup in `dashboards` and `widgets` decides per viewer.
- **API:** `/api/shares/folder/{id}` and `/api/shares/folder/{id}/invitations` (the existing generic routes with a new type), `GET /api/favourites?shared=<id>`, `createdBy` on favourite nodes, and `folders` in `GET /api/shared-with-me`. Invitation preview and accept get the type `folder`. All of this is documented in `boardly.yaml`. Existing shapes only gain fields.
- **Frontend:** a shared mode of the favourites page, a share action on folders, the share dialog and the "Shared with me" page for folders, "Added by" in rows and details, shared folders in the widgets' folder picker, and en and de translations.
- **Export and import:** the export format is unchanged and stays at its version. A user's export contains every node of their own tree, including nodes others added to their shared folders. It contains nothing from folders shared with them. `created_by` refers to another account, so it is not exported. Imported nodes get the importing user as `created_by`, so they show no attribution. Folder shares and invitations are left out, like all shares.
- **Connected apps:** Karakeep, Linkwarden and Memos are unaffected. App tokens can only use a folder of their owner's own tree.
