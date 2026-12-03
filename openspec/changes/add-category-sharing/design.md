## Context

See `proposal.md` for the motivation, and the `category-sharing` and `note-sharing` specs for the behaviour.

`add-note-sharing` (phase 1) added `notes.Access` (the owner and the viewer's level from the note's own shares), `notes.View` and `ViewedNotes` with `viewColumns` and `viewJoins`, `note_flags`, `include=shared` on `GET /api/notes`, `shares.KindNote` and note invitations. Handlers resolve access first and then call the owner-scoped store as the owner.

`shares.note_category_id` and `invitations.note_category_id` exist since `0030_sharing.sql`, with `ON DELETE CASCADE`. `note_categories` is a tree per user (`parent_id`, with a foreign key on `(parent_id, user_id)`), and `notes.category_id` is `ON DELETE SET NULL`. Deleting a category moves its subcategories up and leaves its notes uncategorized. `notes.Scope` already has a subtree query for app tokens.

Folder sharing is the template: `favourites.Access` walks up the tree with a recursive CTE, keeps the highest level, and records the topmost shared folder as `RootID`. `favourite_nodes.created_by` records who added a node.

## Goals / Non-Goals

**Goals:**
- Share a category as a subtree, at `read` and `edit`, with the existing dialog, invitations and "Shared with me" page.
- One access rule for notes: the highest of the note's shares and the category shares above it.
- Editors create, delete and move notes inside the shared subtree. Every note records `created_by`, and the editor shows "Added by".
- Shared trees in the side panel, with real categories inside the shared root.

**Non-Goals (phases 2b and 2c):**
- Editors creating, renaming, moving or deleting subcategories.
- Shared notes and categories in note widgets, note list, recent notes and selected notes widgets.
- "Added by" on cards, and showing who changed what.

## Decisions

### Access walks up the category tree

`notes.Access` keeps its signature but returns a struct, as `favourites.Access` does:

```go
type Access struct {
	OwnerID  string
	Level    Level // highest of the note's shares and Category
	Category Level // the viewer's level on the note's category; "" without one
}
```

One query loads the note's owner, `category_id` and the owner's deletion state. A second query walks up from `category_id`:

```sql
WITH RECURSIVE up (id, parent_id) AS (
  SELECT id, parent_id FROM note_categories WHERE id = ?
  UNION ALL
  SELECT c.id, c.parent_id FROM note_categories c JOIN up ON c.id = up.parent_id
)
SELECT MAX(s.level = 'edit') FROM up JOIN shares s ON s.note_category_id = up.id
WHERE <viewerShare>
```

`Level` is the maximum of `Category` and the note's own shares from phase 1. Delete and a `categoryId` in a `PATCH` need `Category >= edit`, not `Level`. A direct `edit` share on a note therefore keeps the phase 1 rule. A `categoryId` target is checked with `CategoryAccess(viewer, targetID)`: same owner as the note and `edit`, otherwise 400 `invalid_note`. `null` is always refused for non-owners. `CategoryAccess` returns `(ownerID, level, rootID)`, as `favourites.Access` does. `rootID` is the topmost shared category above or at it.

Alternatives: storing the effective level per note (a closure table) would need updating on every move and every share change. The trees are small, so walking up at request time is cheap.

### Listing shared subtrees

A viewer's shared categories come from one recursive query that walks down from every category share that matches them:

```sql
WITH RECURSIVE sub (id, root_depth, edit) AS (
  SELECT s.note_category_id, 0, s.level = 'edit' FROM shares s WHERE s.note_category_id IS NOT NULL AND <viewerShare>
  UNION ALL
  SELECT c.id, sub.root_depth + 1, sub.edit FROM note_categories c JOIN sub ON c.parent_id = sub.id
)
SELECT id, MAX(edit) FROM sub GROUP BY id
```

It is joined with `note_categories` and `users`, which leaves out owners scheduled for deletion. `notes.SharedCategories(viewer)` returns each category with its level and its parent as the viewer sees it: `parent_id` when the parent is in the set, else `null`. `GET /api/note-categories?include=shared` appends them to the user's own, with `owner` and `level`. Own categories get `level` `owner` and `shared` from `EXISTS (SELECT 1 FROM shares WHERE note_category_id = c.id)`.

`ViewedNotes(viewer, includeShared)` widens its condition to `notes.category_id IN (<that set>)`. `viewColumns` gets the category level as a column, using the same CTE as a common table expression of the query. `scanViewed` sets `categoryId` when the category is in the viewer's set, and `null` with `categoryTitle` otherwise. `View` (single note) uses `Access`, so both paths agree.

### Creating a note in someone else's category

`POST /api/notes` with a `categoryId` that isn't the user's own runs `CategoryAccess`. With `edit`, the handler calls `CreateNote` as the category's owner, with `created_by` = viewer. Without it, the handler answers 400 `invalid_note`, as for an unknown category. The response is the viewed note, with `level` `edit` and `createdBy`. Pinned and archived sent on create go to the creator's `note_flags`, not the note, because the creator isn't the owner.

The editor creates a new note on its first change, as today. An attachment added to a new note in a shared category first creates the note, then uploads with `noteId`. If that order doesn't hold today, the upload button stays disabled until the note exists, as "Share note" does.

### `created_by`

```sql
ALTER TABLE notes ADD COLUMN created_by TEXT REFERENCES users (id) ON DELETE SET NULL;
UPDATE notes SET created_by = user_id;
CREATE INDEX notes_created_by ON notes (created_by) WHERE created_by IS NOT NULL;
```

The column is set on every insert: the owner for their own notes, tokens and imports, and the viewer for notes created in shared categories. The API adds `createdBy` (`id`, `slug`, `name`) only when `created_by` is neither `NULL` nor the owner, as for favourites. It isn't part of the note's version, its kept revisions or the merge. `note_revisions` doesn't get the column.

### Shares and invitations get the type `category`

`shares.KindCategory` maps to `note_category_id`. Its resolver checks that the caller owns the category and supplies the title. Migration `0036_category_sharing.sql` adds:

```sql
CREATE UNIQUE INDEX shares_category_user  ON shares (note_category_id, user_id)  WHERE note_category_id IS NOT NULL AND user_id IS NOT NULL;
CREATE UNIQUE INDEX shares_category_group ON shares (note_category_id, group_id) WHERE note_category_id IS NOT NULL AND group_id IS NOT NULL;
CREATE INDEX shares_category ON shares (note_category_id) WHERE note_category_id IS NOT NULL;
CREATE UNIQUE INDEX invitations_category_email ON invitations (note_category_id, email) WHERE note_category_id IS NOT NULL;
```

and `notes.created_by`. Accepting answers with `categoryId`, and the invitation page redirects to `/notes?category=<id>`. The mail templates get a category variant in en and de.

Deleting a category already cascades its shares and invitations. The confirmation dialog reads the category's `shared` flag and its open invitations from `GET /api/shares/category/{id}` to add the line about ending the sharing.

### "Shared with me" page

`categories` in `GET /api/shared-with-me` lists the share roots: each category with a matching share, its highest level, and the levels of its shared ancestors. A category is listed when no ancestor is shared, or when its level is higher than the highest level of its shared ancestors, as for folders. `notes` is filtered the same way: a note in a shared subtree is listed only when its own share is higher than its category level.

### Side panel and address

The client builds each owner's trees from `GET /api/note-categories?include=shared`. Categories with `parentId` `null` and `owner` not the user are roots under that owner's entry. The address stays `?category=<id>`, because category IDs are global. The owner entry `?category=shared&owner=<slug>` keeps listing every note of that owner shared with the user. `filterNotes` already handles a category subtree by ID. It now looks the category up in the merged list, so own and shared categories work the same way. Counts follow the user's own archived flag, as in phase 1.

`notesWithSharedQueryOptions` and the category query with `include=shared` are invalidated together after a share change, a category invitation is accepted, or a note is created in a shared category.

### Editor, cards and the badge picker

`canEditNote` stays on `level`. New helpers, `canMoveNote(note, categories)` and `canDeleteNote`, read the category's `level` from the merged category list. The editor menu offers "Delete note" when `canDeleteNote`. The badge picker of a note in a shared category shows the subtree from the root returned by the owner's tree, limited to categories with `level` `edit`. "Added by <name>" sits in the header line next to "Shared by", and for the owner on its own.

### Connected apps

`ScopedNotes` with `IncludeShared` calls `ViewedNotes`, so notes of shared categories come along with no extra code. `Access` changes its return type, so the Karakeep and Memos paths check `Category` for delete, which stays refused through tokens anyway. The token root category validation already queries `note_categories` with `user_id`, so shared categories already fail. A test pins that down.

### Export and import

The export reads `notes` of the user. It leaves out `created_by`. The table coverage test (`TestEveryUserTableIsCovered`) checks tables, not columns, so an export test checks that a note created by someone else is exported without who created it. The import inserts notes with `created_by` = importing user. The format version stays.

### API documentation

`boardly.yaml` gets the type `category` in the share and invitation paths and enums, `/shares/category/{id}/invitations`, `include` on `GET /note-categories`, `owner`, `level` and `shared` on `NoteCategory`, `createdBy` on `Note`, `categories` in shared-with-me, and `categoryId` on `AcceptedInvitation`.

## Risks / Trade-offs

- [An editor creates notes that fill the owner's account] → The owner chose `edit`, sees "Added by", and can lower the level or delete the notes.
- [The owner moves a note out of the shared category without noticing] → This matches folders: moving out ends access. The share icon on the category shows what is shared.
- [Shared category titles, icons and colours inside the subtree are visible] → That is the decision for phase 2. Nothing above the shared root is revealed.
- [The recursive queries run on every listing] → They walk only the viewer's shared subtrees, and `shares_category`, `notes_category` and `note_categories_parent` index them.
- [Phase 1 spec text is modified before it is archived] → `add-note-sharing` is archived first, so the MODIFIED requirements apply to the archived text.

## Migration Plan

1. `0036_category_sharing.sql` adds `notes.created_by` (backfilled), the indexes and nothing else. No category is shared until someone shares one.
2. Rollback: deploy the previous version. It rejects the share type `category` with 404 and ignores `created_by`. Category shares stay in the table without effect, and notes created by others stay the owner's notes.
