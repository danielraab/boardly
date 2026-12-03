## Why

On a phone the favourites tree on `/favourites` is hard to use. Each row spends about 240px on fixed parts (drag handle, chevron, icon and up to five action buttons), so names are cut off after a few characters and the action buttons are pushed out of the tree, where they can only be reached by scrolling sideways.

## What Changes

- On a narrow tree, a row's actions (add folder, add link, share, edit, delete) move into one "More actions" menu at the end of the row. A wide tree keeps the inline buttons.
- The separate chevron button goes away. The folder icon itself expands and collapses the folder and shows an open folder while expanded. Link rows no longer reserve room for a chevron, so the icons of folders and links line up in one column.
- Names stay on one line and are cut off with "…" as before. On a narrow tree, a link's tags move to a small second line under its name instead of being hidden.
- Rows keep their indentation per level. Thin vertical guide lines are drawn for every ancestor level, so the nesting stays readable.
- The drag handle stays as it is.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `favourites`: "Favourites page" (folder icon toggles, row actions menu on narrow trees) and "Deeply nested trees stay readable" (tags on a second line on narrow trees, guide lines).

## Impact

- Frontend only: `frontend/src/features/favourites/FavouritesPage.tsx` (`TreeView`, `TreeRow`), its tests, and the English and German translations.
- No API, route or schema change; the OpenAPI documents are unaffected.
- No user data changes; export and import are unaffected.
- The favourite explorer dashboard widget (`ExplorerTree.tsx`) is not changed.
