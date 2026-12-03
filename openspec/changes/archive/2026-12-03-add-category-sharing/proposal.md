## Why

`add-note-sharing` shares single notes. People who keep a whole area together, such as a household's "Errands" or a team's "Meetings", have to share every note on its own, and notes added later aren't shared. Sharing a category as a subtree, the way favourites folders are shared, fixes that and lets people add notes to it. This is phase 2a of note sharing. Phase 2b (`add-category-editing`) lets editors manage subcategories, and phase 2c (`add-shared-notes-in-widgets`) adds shared notes to widgets.

## What Changes

- The owner of a note category can share it with a group they belong to, or invite an email address to it, at the level `read` or `edit`. This uses the share dialog, invitations and `/api/shares/{type}/{id}` routes with the new type `category`. The share covers the category, its subcategories at every depth, and every note in them, including notes added later.
- A person's level on a note becomes the highest of its direct shares and the shares of its category and every category above it. While the owner is scheduled for deletion, nobody else has access, as for single notes.
- Inside a shared category, people see the subcategories with their titles, icons and colours, and the notes' real categories. They see nothing above the shared category. Notes shared on their own outside such a category still show only their category's title.
- People with `edit` on a category can also create notes in it and its subcategories. They can delete notes there and move them between categories of that subtree. These notes belong to the category's owner. Every note records who created it (`created_by`), and notes created by someone other than the owner show "Added by <name>". The shared category itself, its subcategories, moving notes out of the subtree, and its shares stay with the owner. With only a direct `edit` share on a note, delete and category changes stay refused, as in phase 1.
- `GET /api/note-categories?include=shared` adds the shared categories, with `owner` and `level`. A shared category with no shared category above it has `parentId` `null` for the recipient. `GET /api/notes?include=shared` adds the notes of shared categories.
- On `/notes`, below each owner under "Shared with me", the side panel shows the owner's shared category trees with counts. The address is `?category=<id>`. A new note started from a shared category with `edit` is created in it; with `read`, it starts without a category, as in phase 1.
- The owner's categories that have a share show a share icon in the side panel. Their menu gets "Share" / "Teilen". Deleting a shared category ends its shares and invitations, and the confirmation says so.
- The "Shared with me" page lists shared categories in a section "Categories" / "Kategorien" between "Folders" and "Notes". A category or note reachable through a shared category above it is listed only when its own level is higher. Invitations, the invitation email and the invitation page support categories.
- With `includeShared`, Karakeep and Memos tokens also reach notes shared through a category, with the same levels and own flags. Creating, deleting and moving through a token stay limited to the token owner's own notes. A token's root category and the default category for new notes stay limited to the user's own categories.
- Widgets keep offering and showing only the widget owner's own notes, until phase 2c.

## Capabilities

### New Capabilities

- `category-sharing`: shareable categories, access through categories, what each level allows in a shared category, creating, deleting and moving notes as an editor, "Added by", shared categories on `/notes`, and the owner-only features.

### Modified Capabilities

- `note-sharing`: shares are no longer limited to single notes; access includes category shares; the category of a note reached through a shared category is shown in full; the editor and cards follow the effective level.
- `sharing`: category shares and their API, the share dialog for categories, categories on the "Shared with me" page, and hidden categories of accounts scheduled for deletion.
- `invitations`: invitations to categories, their email, preview, accepting and the invitation page.
- `notes`: `createdBy` on notes; `POST /api/notes` in a shared category; `include=shared` lists the notes of shared categories.
- `note-categories`: `GET /api/note-categories?include=shared`, the shared trees in the side panel, the share icon and "Share" action, and deleting a shared category.
- `app-tokens`: `includeShared` also covers notes shared through categories, and the root category stays one of the user's own.
- `data-export`: `created_by` of notes is left out.

## Impact

- **Backend:** migration `0036_category_sharing.sql` adds `notes.created_by` (backfilled with `user_id`), the partial unique indexes for category shares and invitations, and an index on `shares.note_category_id`. `notes.Access` adds the category shares of the note's category and its ancestors, and also returns the level reached through categories, which delete and move need. The notes store lists the notes of shared subtrees, and `POST /api/notes` creates a note as the category's owner. The categories store lists shared subtrees. `shares` and `invitations` accept the type `category`. `GET /api/shared-with-me` gets `categories`.
- **API:** `/api/shares/category/{id}` and `/api/shares/category/{id}/invitations`, `GET /api/note-categories?include=shared` with `owner`, `level` and `shared`, `createdBy` on notes, `categoryId` of shared categories accepted by `POST` and `PATCH /api/notes`, `categories` in `GET /api/shared-with-me`, and the invitation type `category`. `boardly.yaml` documents all of it. `memos.yaml` and `karakeep.yaml` don't change.
- **Frontend:** shared category trees under "Shared with me" in the side panel, "Share" in the category menu and the share icon, the share dialog and "Shared with me" page for categories, the category invitation, new notes in shared categories, "Added by" in the editor, the category picker for editors limited to the shared subtree, and en and de translations.
- **Export and import:** the export format stays at its version. `created_by` is left out of the export, as for favourites, and listed as left out on purpose. A user's export holds their own notes, including notes others created in their shared categories. It holds nothing from categories shared with them. Category shares and invitations are left out, like all shares. The import sets `created_by` to the importing user, and is otherwise unaffected.
- **Order:** `add-note-sharing` has to be archived before this change, because this change modifies the `note-sharing` capability it adds.
