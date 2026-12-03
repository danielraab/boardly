## 1. Translations

- [x] 1.1 Add `favourites.rowActions` ("More actions for {{name}}" / "Weitere Aktionen für {{name}}") and short menu labels under `favourites.rowMenu` (add folder, add link, share, edit, delete) to `frontend/src/locales/en.json` and `de.json`

## 2. Row actions menu

- [x] 2.1 In `TreeRow`, build the row's actions once as a list (`key`, `icon`, `label`, `onSelect`, `danger`) and render the inline buttons from it inside a `hidden @lg:flex` wrapper, keeping their current accessible names
- [x] 2.2 Add `RowActionsMenu` (base-ui `Menu`, `EllipsisVertical` trigger, `menuPopup` / `menuItem`, `align="end"`) rendered from the same list in an `@lg:hidden` wrapper; render neither form when the list is empty
- [x] 2.3 Test: opening "More actions for Work" lists add folder, add link, share, edit and delete, and choosing edit opens the edit dialog of "Work"; a read-only shared link row has no menu button

## 3. Folder icon as toggle

- [x] 3.1 Remove the chevron button and the link spacer; make the folder icon an `iconButton` showing `Folder` / `FolderOpen`, with the existing `aria-expanded` and "Collapse/Expand <name>" labels; put link icons in a centred `size-7` slot
- [x] 3.2 Test: the folder button switches its label and `aria-expanded` and hides and shows the children (adapt the existing collapse tests if needed)

## 4. Tags on a second line

- [x] 4.1 Make the name block a column below `@lg` (name, count, shared marker and "added by" on the first line, tags on the second) and a single line from `@lg`; always render the tag line instead of hiding it below `sm`, with smaller chips below `@lg`
- [x] 4.2 Keep names on one line with `truncate` and the tooltip; check that rows without tags stay one line high

## 5. Guide lines

- [x] 5.1 Add `--guide-offset` next to `--indent` on the tree list and render `depth` `aria-hidden`, `pointer-events-none` 1px guide lines per row at `calc(var(--indent) * L + var(--guide-offset))`
- [x] 5.2 Rewrite the drop indicator's `left` to use the same variables, and check it still lines up with the rows while dragging
- [x] 5.3 Test: a row at depth 2 renders two guide lines and a top-level row none

## 6. Check

- [ ] 6.1 Check by hand at 375px and 800px tree width: shallow and ten-level-deep trees, selection mode, drag and drop, highlighted row, dark mode
- [x] 6.2 Run the frontend checks and tests (`cd frontend && pnpm check && pnpm exec tsc --noEmit && pnpm test`)
