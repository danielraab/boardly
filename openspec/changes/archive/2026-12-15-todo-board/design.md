## Context

`todo-projects` gives every project sections, todos with a `section_id` and `position`, a list view, and per-user preferences with `showCompleted`. In Todoist, a board is just another layout of the same project: columns are sections, and being in a column says nothing about being done. The board therefore needs no new entity, only a new view and a new preference.

## Goals / Non-Goals

**Goals:**
- A board that uses the existing todos and sections API without new routes.
- Dragging cards between columns and reordering columns, with mouse, touch and keyboard.
- A view choice per user and project.

**Non-Goals:**
- Statuses or workflow columns. "Done" stays a flag.
- Subtasks as cards of their own, swimlanes, WIP limits, or column colours.
- Collapsing columns.

## Decisions

### Columns and cards

```
 ┌ No section ┐ ┌ Kitchen ──⋯┐ ┌ Garden ───⋯┐ ┌──────────────┐
 │ ○ Call     │ │ ○ Tiles  ▤ │ │ ○ Mow lawn │ │ + Add section│
 │   plumber  │ │   Fri   1/3│ │   Sat  0/2 │ └──────────────┘
 │ + Add todo │ │ + Add todo │ │ + Add todo │
 └────────────┘ └────────────┘ └────────────┘
```

- The "No section" column comes first, as in the list view. It is shown when it has todos or when the project has no sections at all. Otherwise an empty "No section" column would be noise in every project that uses sections.
- Only top-level todos are cards. The badge counts the done and all subtasks at every depth below the card. The dialog shows the subtasks. This matches Todoist and keeps the board readable.
- Card order within a column is the existing top-level `position` in that section. Done cards keep their position and are struck through when "Show completed" is on.

### Moves reuse the todo and section PATCH

| Action | Request |
|---|---|
| Card moved within a column | `PATCH /api/todos/{id}` with `version`, `position` |
| Card moved to another column | `PATCH /api/todos/{id}` with `version`, `sectionId` (or `null`), `position` |
| Column moved | `PATCH /api/todo-sections/{id}` with `position` |

The server already moves the subtree with the card, renumbers the siblings and keeps subtasks in their parent's section. `position` is the index among the visible and hidden top-level todos of the target section. When done cards are hidden, the client works out the index from the full list it loaded with `done=all`. The board always loads `done=all` and filters on the client, so that positions are exact. The "No section" column can't be moved, and it stays first.

### Drag and drop

`@dnd-kit/core` drives the drags, as in the list view: cards and section columns are draggable and droppable, and an accent line shows where the card or column will land, rather than the other cards making room as with `@dnd-kit/sortable`. The line works the same way for pointer and keyboard, and the card stays where it is until the drop, so its focused handle doesn't remount while it moves between columns. `DragOverlay` shows the dragged card, slightly tilted (not with reduced motion), and the original stays in place, dimmed. Cards and column headers have drag handles. A mouse drags a card from anywhere after moving 4 px. On touch screens, a card drags after a 250 ms press, so that scrolling the board keeps working. dnd-kit's auto-scroll moves the board horizontally near its edges while dragging. The keyboard works on the focused handle, with its own key handling as in the list view: Space or Enter picks up, the arrows move (left and right between columns), Space or Enter drops and Escape cancels, with screen reader announcements such as "Moved Mow lawn to Garden, position 2 of 3".

### View preference

`todo_project_prefs.view` is `TEXT NOT NULL DEFAULT 'list'` with a `CHECK` constraint. `PUT /api/todo-projects/{id}/prefs` accepts `view` and `showCompleted`, each optional, and at least one. The switch in the project header saves it right away, and the page renders the chosen view. The URL doesn't carry the view. The preference is the source, so a shared link opens each user's own choice.

### Layout

Columns are 18rem wide and scroll horizontally in the main area. On screens narrower than the mobile breakpoint, a column is 85% of the viewport wide, with scroll snapping per column. The side panel and header stay as in the list view.

## Risks / Trade-offs

- [The board loads done todos too, which can be many in old projects] → One request per project, as the list with "Show completed" does. If it gets slow, the API can get a "done since" filter later.
- [Dragging on touch screens fights with horizontal scrolling] → Press-and-hold to drag on touch.
- [Positions from the client can be stale after someone else changed the project] → `version_conflict` on the todo, or a renumbering on the server, followed by a reload. Sharing (`todo-sharing`) makes this more likely, and the reload after each drop handles it.

## Migration Plan

One migration that adds a column with a default. Rolling back means dropping the column.

## Open Questions

None.
