## Why

With `add-category-sharing` (phase 2a), people with `edit` on a shared category can add, change, move and delete notes, but the structure stays with the owner. A household that shares "Errands" can't add a "Hardware store" subcategory without asking the owner. Shared favourites folders already let editors manage subfolders. This is phase 2b of note sharing. Phase 2c adds shared notes to widgets.

Deleting a category today leaves its notes uncategorized. Inside a shared category, that would take the notes out of what is shared, and the editor who deleted it would lose them. Notes move up to the parent category instead, as subcategories already do.

## What Changes

- People with `edit` on a shared category can create subcategories in it and its subcategories. These belong to the category's owner.
- To rename a category, change its icon (symbols only) or colour, move it or delete it, they need `edit` on its parent category. So the shared category itself, and every category whose only `edit` comes from a share on that category, stays fixed. Moves are possible only between categories of the same owner where they have `edit`, never to the top level or out of the shared category.
- **BREAKING (behaviour):** deleting a category moves its notes to its parent category, or makes them uncategorized when it has no parent, for everyone. Subcategories move up as before. The delete confirmation says where the notes go.
- Editors can't delete a category that has shares or open invitations of its own, or that is the root category of an active app token of the owner. The server answers 409 `category_in_use`, and the confirmation says why.
- In the side panel, shared categories get the menu items the user's level allows: "Edit", "New subcategory" and "Delete". The category dialog offers only the categories they may move to as parents, and only "Symbol" in the icon chooser.
- Categories don't record who created them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `category-sharing`: the edit level allows managing subcategories; owner-only features shrink to the shared category itself, sharing, and the owner's settings.
- `note-categories`: the categories API answers people with access; deleting a category moves its notes to the parent; the side panel menu and dialog for shared categories.

## Impact

- **Backend:** `notes.CategoryAccess` gets the level on the parent category, as `favourites.Access` has. The category handlers resolve access first and call the store as the owner. `DeleteCategory` moves notes to the parent. A check for shares, invitations and active tokens guards deletes by editors. No migration.
- **API:** `POST`, `PATCH` and `DELETE /api/note-categories` accept people with access as the level allows. A new error, 409 `category_in_use`. `boardly.yaml` documents the error and the access rules.
- **Frontend:** the category menu and dialog for shared categories, and the new delete confirmation text, with en and de translations.
- **Export and import:** unaffected. Categories gain no field, and the export holds the owner's categories, including those editors created.
- **Order:** apply after `add-category-sharing`, and archive after it, because this change modifies the `category-sharing` capability it adds.
