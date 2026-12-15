## Context

Boardly has notes with task lists (`note-document`), nested note categories with their own sharing, and a favourites tree with drag and drop. The new todo area is modelled on Todoist and is the first of five changes:

```
 todo-projects ─► todo-board ─► todo-sharing ─► todo-widget ─► todo-caldav
 (this change)    board view     project shares   dashboard       CalDAV / VTODO
```

This change has to get the data model right for all five. The later changes add a column here and there (`view` in the preferences, `created_by` in sharing, `uid` and stored iCalendar data in CalDAV), but they shouldn't need to restructure anything.

## Goals / Non-Goals

**Goals:**
- Projects (nested), sections, todos (nested) with priority, due date with optional time and time zone, done state and a rich-text description.
- Todoist's rules for subtasks: depth limit, same project and section as the parent, cascading complete, move and delete.
- A `/todos` page with a list view that's fast to use with mouse, touch and keyboard.
- A model that can be mapped to and from VTODO without loss of the fields Boardly uses.

**Non-Goals:**
- Board view (`todo-board`), sharing (`todo-sharing`), widget (`todo-widget`), CalDAV (`todo-caldav`).
- Recurrence, reminders, labels, comments, assignees, attachments in descriptions.
- Cross-project views such as Todoist's "Today" and "Upcoming", and an "Inbox" project.
- Merging concurrent edits of a todo. Notes merge, todos answer `version_conflict`.

## Decisions

### Data model

```
 todo_projects   id, user_id, parent_id NULL, title, color NULL, position, created_at, updated_at
 todo_sections   id, project_id, title, position, created_at, updated_at
 todos           id, project_id, section_id NULL, parent_id NULL, title, description NULL (JSON),
                 priority, due_date NULL, due_time NULL, due_tz NULL, done, completed_at NULL,
                 position, version, created_at, updated_at
 todo_project_prefs  user_id, project_id, show_completed      (PK user_id, project_id)
```

- IDs are UUIDs like the other entities.
- `section_id` and `project_id` are stored on every todo, including subtasks, even though a subtask's section always equals its top-level ancestor's. Queries for "todos of a section" and "open todos of a project" (the widget, CalDAV collections) then need no recursive CTE. The store keeps them consistent inside the transaction that moves a subtree.
- `position` is an integer among siblings: the same project, the same parent and, for top-level todos, the same section. The server renumbers siblings densely (0..n-1) on each move, as the favourites tree does. Fractional keys were considered, but sibling groups are small and dense integers make the API and export simpler.
- Foreign keys use `ON DELETE CASCADE` from user to project, project to section and todo, and todo to child todo. Deleting a section deletes its todos explicitly in the store, so the cascade on `section_id` isn't needed, and the store can count what it deletes for the confirmation.
- The per-user preferences table exists from the start, keyed by user and project, even though only the owner can open a project in this change. Sharing adds other users without a migration, and the board change adds the `view` column.

### Depth limits

Projects nest at most 3 levels deep (a top-level project, a subproject and a sub-subproject), as in Todoist. Todos nest at most 5 levels deep (a top-level todo and 4 levels of subtasks). The server rejects any create or move that would break a limit, measured over the whole moved subtree. Cycles are impossible, because a project or todo can't move below itself or one of its descendants.

### Due date with optional time and time zone

```
 due: null
 due: { "date": "2026-12-24" }                                           date only
 due: { "date": "2026-12-24", "time": "18:00", "timeZone": "Europe/Vienna" }   zoned time
 due: { "date": "2026-12-24", "time": "18:00", "timeZone": null }        floating time
```

The date is stored as `YYYY-MM-DD`, the time as `HH:MM` and the zone as an IANA name. A zone needs a time. A time without a zone is a *floating* time, which iCalendar has too: it means the same wall-clock time wherever the user is. The UI always sends the browser's zone when the user picks a time, so floating times only come in through the API and, later, through CalDAV. Storing the local time and the zone, rather than a UTC instant, keeps "18:00 Vienna" correct across daylight saving changes and maps 1:1 to `DUE;TZID=…`. The browser works out "today", "overdue" and the like in its own zone.

### Priority

There are four levels, `urgent`, `high`, `normal` and `low`, with `normal` as the default, stored as text. Todoist's P1–P4 map onto these. The iCalendar mapping (1/3/5/9) belongs to `todo-caldav`.

### Done and the cascade

```
 tick  parent ─► parent and every open descendant become done (completed_at = now)
 untick child ─► child and every done ancestor become open (completed_at = null)
 untick parent ─► only the parent; its done subtasks stay done
```

The rule behind this is simple: a done todo never has an open descendant. Every write keeps it in one transaction, and each changed todo's version goes up. The response of a `PATCH` that cascades lists every changed todo, so the client can update without fetching again.

### Description: the note document with a reduced block set

The description reuses the note document format (`{"v": 1, "blocks": [...]}`), its Go validator and its Markdown conversion, with a stricter set of allowed blocks: paragraphs, headings, quotes, code, dividers, and bullet and ordered lists. Task lists, attachments and locations are rejected, and the size limit is 64 KB. Reusing the format means the editor, Markdown export for CalDAV `DESCRIPTION` and the export format are already solved. The validator gets an options struct (allowed block types, size limit) so that notes stay exactly as they are.

On the frontend, the description editor is the note content editor with a reduced node set and toolbar: heading, bullet and ordered list, bold, italic, strikethrough, code and link. Its Markdown shortcuts for task lists are turned off.

### API shape

```
 GET    /api/todo-projects                     flat list: id, parentId, title, color, position, openCount, todoCount, prefs
 POST   /api/todo-projects                     {title, color?, parentId?}
 PATCH  /api/todo-projects/{id}                {title?, color?, parentId?, position?}
 DELETE /api/todo-projects/{id}                cascades
 PUT    /api/todo-projects/{id}/prefs          {showCompleted}

 GET    /api/todo-projects/{id}/todos          ?done=all|open (default open): sections + todos (flat)
 POST   /api/todo-sections                     {projectId, title, position?}
 PATCH  /api/todo-sections/{id}                {title?, position?}
 DELETE /api/todo-sections/{id}                deletes its todos

 POST   /api/todos                             {projectId, sectionId?, parentId?, title, ...}
 GET    /api/todos/{id}
 PATCH  /api/todos/{id}                        {version, title?, description?, priority?, due?, done?,
                                                projectId?, sectionId?, parentId?, position?}
 DELETE /api/todos/{id}                        deletes the subtree
```

Moving a todo is a `PATCH` with any of `projectId`, `sectionId`, `parentId` and `position`. It is one endpoint rather than a separate `/move`, because drag and drop changes several of them at once. A `PATCH` responds with `{ "todo": …, "changed": [ … ] }`, where `changed` holds the other todos whose version went up (cascade, renumbering does not count). Sibling positions aren't versioned changes. A reorder never conflicts, and the client reloads the project's list after a drop.

`openCount` on a project counts the open todos directly in that project, subtasks included, and is shown in the side panel. `todoCount` counts all of them, and sections have one too, so that the delete confirmations can say how many todos go, done ones included, without loading them.

### Moving, reordering and creating

- A `PATCH` that changes only `position` (and keeps project, section and parent) doesn't raise the todo's version. The `version` sent must still match, as for every `PATCH`, but the siblings that get renumbered are not checked and don't change version, so reordering one todo never makes another client's next edit conflict.
- A todo moved to another project without a `parentId` becomes a top-level todo there, whatever its parent was before; its subtasks move with it. The project and section picker in the todo dialog does the same for subtasks, so picking a place always takes a subtask out of its parent.
- Adding an open todo under a done one, or moving an open todo there, reopens the done todos above it, so that a done todo still never has an open descendant. The reopened ones are listed in `changed`.
- `POST /api/todo-projects` takes no `position`: a new project goes last among its siblings, and the side panel's drag and drop places it afterwards.

### Frontend structure

```
 /todos                    side panel + "Pick or create a project" empty state
 /todos/$projectId         side panel + list view
 /todos/$projectId?todo=…  list view + todo dialog (same pattern as note-modal-in-url)

 ┌──────────────┬────────────────────────────────────────────┐
 │ Projects   + │ Home                       ⋯  ☐ Show done   │
 │ ▾ Home     4 │ ○ Call plumber              !!   Today      │
 │   Garden   2 │   ○ Find number                             │
 │   Kitchen    │ + Add todo                                  │
 │ Work       7 │ ── Garden ──────────────────────────── ⋯    │
 │              │ ○ Mow lawn                       Sat        │
 │              │ + Add todo                                  │
 │              │ + Add section                               │
 └──────────────┴────────────────────────────────────────────┘
```

Drag and drop uses `@dnd-kit/sortable`, as in the favourites tree. The horizontal offset while dragging sets the depth (indent and outdent), as Todoist does. Keyboard: with a todo's drag handle focused, Space picks it up, the arrow keys move it, and Space drops it. With a row focused, Tab and Shift+Tab indent and outdent. The row menu offers the same moves.

### Visual design

The page lives inside the existing Boardly look (Schibsted Grotesk, the theme tokens `paper`, `surface`, `ink`, `muted`, `line`, `accent`, `danger`), so it reads as a sibling of /notes rather than a separate app:

- **Side panel**: the notes category panel's shape and spacing: `w-64`, entries `rounded-md px-2 py-1.5`, the same chevrons and ⋯ menus, a coloured dot in place of the category icon, the open count in `muted` with tabular figures. A drawer below `md`.
- **List**: no card per todo. The groups sit on `surface` panels (`rounded-xl border border-line`), rows separated by hairlines (`divide-line/70`), subtasks indented by 1.5 rem with a thin guide line, like the favourites tree. Section headings are plain `text-base font-semibold` with their menu, not labels in capitals.
- **The one loud element is the checkbox**: a 1.125 rem ring in the priority's colour (`danger` for urgent, a new `--color-priority-high` orange, `line` for normal, `accent` for low) with a faint fill of the same colour. Ticking it fills the ring and draws the check; the row turns `muted` and struck through, then fades out over the 2 seconds when completed todos are hidden. Motion is skipped with reduced motion.
- **Meta line**: due date, description icon and subtask count in `text-xs`, the due date in `danger` when overdue and `success` for today.
- **Dialog**: a wide dialog (`max-w-3xl`): title and description on the left, a narrow column of properties (project and section, due date, priority) on the right, stacked below on phones.

## Risks / Trade-offs

- [Redundant `project_id` and `section_id` on subtasks can drift] → Every subtree move goes through one store function in a transaction, and the store tests assert the invariant after each kind of move.
- [No merge for todos, so two tabs editing the same todo give `version_conflict`] → Todos are small and the dialog shows a message and reloads the todo. The description could reuse the note merge later.
- [Floating times are unfamiliar to users] → The UI never creates them. When it shows one, it has no zone hint, which is what the user's other app meant.
- [Deleting a section or project deletes many todos] → The confirmation says how many todos and subprojects go with it.
- [Dense renumbering writes every sibling on each move] → Sibling groups are small (a section of a project), and it's one transaction.

## Migration Plan

One additive migration (`0037_todos.sql`) with no backfill. Rolling back means dropping the four tables. Older Boardly versions can't import a version 5 export, as with every version bump before.

## Open Questions

- Should the side panel show subprojects' open counts summed into their parent when it's collapsed? For now each project shows its own count.
