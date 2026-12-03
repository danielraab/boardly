## Context

See `proposal.md` for the motivation, and the `category-sharing` and `note-categories` specs for the behaviour.

`add-category-sharing` (phase 2a) adds `notes.CategoryAccess(viewer, id)` with the owner, the viewer's level and the topmost shared category, and lets editors create, change, move and delete notes in a shared category. The category handlers (`POST`, `PATCH`, `DELETE /api/note-categories`) still call the store with the signed-in user, so others' categories answer 404.

Folder sharing has the same rules for folders: `favourites.Access` carries `Node` and `Parent` levels, and `CanChange` needs `edit` on the parent.

`DeleteCategory` moves direct subcategories to the parent, revokes active tokens rooted at the category, and deletes it. `notes.category_id ON DELETE SET NULL` leaves the notes uncategorized. Category shares and invitations cascade.

## Goals / Non-Goals

**Goals:**
- Editors create, rename, recolour, move and delete subcategories inside what is shared with them, with the folder rules.
- Deleting a category moves its notes to the parent, for everyone.
- Editors can't end other people's shares or revoke the owner's app tokens by deleting a category.

**Non-Goals:**
- Recording who created a category.
- Editors sharing categories.
- Widgets (phase 2c).

## Decisions

### `CategoryAccess` gets the parent's level

`CategoryAccess` returns a struct like `favourites.Access`:

```go
type CategoryAccess struct {
	OwnerID string
	Level   Level // on the category: highest share on it or above
	Parent  Level // on its parent; "" for a top-level category
	RootID  string
}
```

The walk up already visits the ancestors, so `Parent` is the maximum over depth > 0, as in `favourites.Access`. For the owner, both are `owner`.

| Request | Needs |
|---|---|
| `POST` with `parentId` of someone else | `Level(parent) >= edit` |
| `PATCH` title, icon, colour | `Parent >= edit` |
| `PATCH` `parentId` | `Parent >= edit`, and target of the same owner with `Level >= edit`; `null` refused |
| `DELETE` | `Parent >= edit`, and no own shares, invitations or active token roots |

Failures answer 404 `not_found`, except for a bad target parent, which answers 400 `invalid_parent`, as for the owner, and a delete that is in use, which answers 409 `category_in_use`. The cycle check (a category can't move below itself) already runs in the store and stays.

An image icon from an editor fails the existing "image of the same user" check, which runs against the owner, and gives 400 `invalid_category`, as for notes.

### Deleting moves notes to the parent

`DeleteCategory` runs `UPDATE notes SET category_id = ? WHERE category_id = ?` with the parent ID, or `NULL`, before deleting, in the same transaction. It changes neither `updated_at` nor `version`, as the `SET NULL` it replaces didn't. Kept revisions keep the old `category_id`. That matches the existing case, in which revisions keep a deleted category's ID. A three-way merge from an older revision doesn't touch the category unless the save sends one.

The confirmation reads the parent from the category list it already has, so no API change is needed for its text.

### Editors can't delete categories in use

Before deleting for a non-owner, one query checks `shares`, `invitations` (open ones) and active `app_tokens` with `note_category_id` or `root_category_id` = id. Any row answers 409 `category_in_use`. The owner keeps today's behaviour: shares end, invitations go, and tokens are revoked, with the warnings in the confirmation. Subcategories with their own shares are not checked, because they survive the delete and move up inside the subtree.

Alternatives: letting editors delete anyway would end shares the owner gave to others, or break the owner's apps, without the owner's consent. Moving the shares to the parent would change what the owner shared.

### Frontend

The side panel's shared trees (phase 2a) get the menu items from the category's `level` and its parent's `level`, both in the merged category list. The category dialog takes `parentChoices` and `symbolsOnly` props, which the owner's dialog fills with its current values. A 409 `category_in_use` keeps the confirmation open with the reason.

### API documentation

`boardly.yaml` gets the 409 `category_in_use` response on `DELETE /note-categories/{id}`, and descriptions of the access rules on `POST`, `PATCH` and `DELETE`.

## Risks / Trade-offs

- [The owner's delete behaviour changes: notes now go to the parent] → It keeps notes closer to where they were, and matches what subcategories already do. The confirmation names the target. The CHANGELOG notes it.
- [An editor renames or moves the owner's categories] → The owner chose `edit`. The folder rules apply: the shared category itself stays fixed, and nothing leaves the subtree.
- [The owner can't see who created or changed a category] → Accepted; categories are structure. Notes show "Added by".

## Migration Plan

No migration. Rollback: deploy the previous version. Categories editors created stay the owner's, and deletes go back to leaving notes uncategorized.
