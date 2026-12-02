## Context

`TreeRow` in `frontend/src/features/favourites/FavouritesPage.tsx` lays a row out on one line: drag handle or checkbox (28px), chevron button (28px; links get a 32px spacer), node icon, the name block, and up to five 28px action buttons. On a 375px phone the fixed parts take about 240px. The name block has a minimum width, and the row is `w-max`, so once the name is down to its minimum the row grows wider than the tree and the actions scroll out of view.

The tree frame is already a `@container` (`TreeView`), and the indentation is the CSS variable `--indent` (0.75rem below `sm`, 1.5rem from it). `flatten` in `tree.ts` gives each row its depth. Tailwind is v4, so container variants (`@lg:`, `@max-lg:`) are available. The feeds page already uses a `Menu` from `@base-ui/react/menu` with an `EllipsisVertical` trigger for row actions (`FeedItemRow.tsx`).

## Goals / Non-Goals

**Goals:**
- A row at depth 0 on a 375px phone needs about 90px of fixed space instead of about 240px.
- Names stay on one line; tags stay visible on phones.
- The nesting stays readable with thin guide lines.
- Desktop rows keep their inline buttons.

**Non-Goals:**
- No change to drag and drop, the drag handle or keyboard moving.
- No change to the favourite explorer dashboard widget (`ExplorerTree.tsx`).
- No folder-at-a-time navigation, swipe actions or bottom action bar.

## Decisions

### Breakpoint on the tree's width, 32rem

The narrow layout is chosen with a container query on the tree frame (`@max-lg:` / `@lg:`, 32rem), not with a viewport breakpoint. The tree's width is what decides whether the buttons fit, and a container query keeps working if the tree is ever placed in a narrower column. 32rem leaves room for five inline buttons (140px) next to a useful name on a small tablet, and catches every phone in portrait.

Alternative: the `sm` viewport breakpoint, which the indentation already uses. Rejected because it ties the layout to the window rather than to the space the tree actually gets.

### Actions: both forms rendered, CSS picks one

`TreeRow` renders the inline buttons in a wrapper with `hidden @lg:flex` and a `RowActionsMenu` with `@lg:hidden`. Both read from the same list of actions (`{ key, icon, label, onSelect, danger? }`), built once per row, so they can't drift apart. When the list is empty, neither is rendered.

The menu uses `Menu.Root` / `Menu.Trigger` / `Menu.Portal` / `Menu.Positioner align="end"` / `Menu.Popup` with `menuPopup` and `menuItem`, like `FeedItemRow`. The trigger is an `iconButton` with `EllipsisVertical`, labelled "More actions for <name>". Items have short labels ("Add folder", "Add link", "Share", "Edit", "Delete"), since the menu already belongs to one row; delete is coloured `text-danger`.

Alternative: measure the row with a `ResizeObserver` and render only one form. Rejected: more code, and a layout flash on first render. With CSS, jsdom shows both forms, but the menu items only exist while the menu is open, so the inline buttons' accessible names stay unique and the existing tests keep finding them.

### Folder icon is the toggle

The chevron button is removed. For folders, the icon slot becomes an `iconButton` holding `Folder` (collapsed) or `FolderOpen` (expanded), with the existing `aria-expanded` and "Collapse/Expand <name>" labels. For links, the `ImageIcon` sits in a 28px (`size-7`) centred slot, so folder and link icons share one column and the old 32px spacer is gone. The open/closed folder replaces the chevron's rotation as the state cue.

Alternative: make the whole name toggle the folder. Rejected: the name of a folder may later become a link to the folder, and a larger hit area competes with the drag handle on touch.

### Tags on a second line on narrow trees

The name block becomes a column on narrow trees: the first line holds the name, link count, shared marker and "added by"; the second line holds the tags. From `@lg` it goes back to one line as today. The tag line keeps the current trick (`h-5`, `flex-wrap`, `overflow-hidden`) so only whole tags show, and uses smaller tag chips (`text-[0.6875rem]`, less padding) so the row grows by about 18px, not a full line. Rows without tags stay one line high.

The tag line has `sm:flex` removed in favour of being always shown; the old rule that hid tags below `sm` goes away.

### Guide lines from depth alone

Each row renders `depth` absolutely positioned 1px lines (`aria-hidden`, `pointer-events-none`, `bg-line`), one per ancestor level `L` from 0 to `depth - 1`, spanning the row's full height (`inset-y-0`). Line `L` sits under the icon of the ancestor at level `L`:

```
left = calc(var(--indent) * L + 0.25rem + 28px + 4px + 14px)
         indent of level L   row pad  handle  gap   half icon
```

Rows sit flush in the list (no vertical margin), so the line segments of consecutive rows join. A line ends with the ancestor's last descendant, because the next row has a smaller depth and doesn't draw it. No extra data is needed beyond `depth`.

The offset lives in one CSS variable (`--guide-offset`) on the list, next to `--indent`, and the drop indicator's `left` is rewritten to use the same variables, so lines, rows and the indicator can't disagree.

Alternative: L-shaped connectors (├ └). Rejected: they need to know whether a row is the last child, and add visual noise to a dense list.

## Risks / Trade-offs

- [Both action forms are in the DOM] → Hidden with `display: none`, so they're not focusable or announced; only the menu items are lazy.
- [Guide lines under a highlighted or drop-target row] → Lines are drawn under the row's content and stay visible through `bg-accent/10`; acceptable.
- [Tests can't see container queries in jsdom] → Unit tests cover the menu by opening it directly; the narrow layout itself is checked by hand at 375px and 800px.
- [Folder icon as button is less obvious than a chevron] → The open/closed icon shows state, the cursor and hover background show it's a button, and the label says what it does.
