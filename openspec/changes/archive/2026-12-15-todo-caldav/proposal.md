## Why

People keep their todos on their phone and in their mail client too. Every todo app that syncs with a server (Tasks.org, jtx Board and OpenTasks through DAVx⁵, Thunderbird, Evolution, GNOME Errands and Planify, Apple Reminders) speaks CalDAV with VTODO components. A CalDAV endpoint lets all of them see and edit Boardly's todos, the way the Karakeep, Linkwarden and Memos servers already let other apps use bookmarks and notes.

## What Changes

- A **CalDAV server** (RFC 4791 on WebDAV, RFC 4918) under `/dav/`, with discovery through `/.well-known/caldav` (RFC 6764), principals, a calendar home per user, and one **VTODO calendar collection per todo project**. Nested projects are listed flat with names such as "Home / Garden".
- Full VTODO support: the properties Boardly uses are mapped to its fields (`UID`, `SUMMARY`, `DESCRIPTION` as Markdown, `PRIORITY`, `DUE` with `TZID`, `STATUS`, `COMPLETED`, `RELATED-TO;RELTYPE=PARENT`, a new `X-BOARDLY-SECTION`, and the section's title as `X-STATUS`, which jtx Board's kanban uses for its columns). **Every other property and component** (recurrence, alarms, categories, attendees, attachments, geo, X- properties, and so on) is stored as received and written back unchanged.
- Reports `calendar-query` (with comp, prop, param, text-match and time-range filters), `calendar-multiget` and `sync-collection` (RFC 6578), plus `getctag`, ETags, conditional requests and the CalDAV preconditions.
- `PUT` of an existing UID into another collection of the same owner, and WebDAV `MOVE`, **move** the todo and keep its ID. `DELETE` deletes the todo with its subtasks. `MKCALENDAR` creates a project.
- Structure that Boardly can't keep (a parent in another collection, a cycle, more than 5 levels, a parent that doesn't exist) is **rejected**.
- **Recurring todos** (with an `RRULE` or `RDATE` from a client) can't be ticked off in Boardly, on the page, the board or the widget. They show a "Repeats" icon. Boardly doesn't compute recurrences.
- A new app-token app **`caldav`**, scoped to all projects or one root project, optionally including projects shared with the user, used with HTTP Basic authentication (any username, the token as password) or a Bearer header.
- Shared projects appear in the calendar home of the people they're shared with, read-only for the level `read`.

## Capabilities

### New Capabilities
- `caldav-api`: the CalDAV endpoint: discovery, authentication, collections and their properties, methods, reports, sync, the VTODO mapping, stored properties, structure rules, moves and limits.

### Modified Capabilities
- `app-tokens`: the app `caldav` with its project scope, its settings in the create and edit dialogs, Basic authentication on `/dav/`, and revocation when its root project is deleted.
- `todos`: todos get a UID, a resource name and their stored calendar data. Recurring todos can't be completed or reopened in Boardly, and completing a parent leaves them unchanged.
- `api-docs`: the CalDAV routes are not part of the OpenAPI documents, which point to this spec instead.
- `data-export`: todos carry their calendar data (UID, resource name and stored iCalendar properties). CalDAV sync state is left out.
- `data-import`: imported todos keep their calendar data, with a new UID when it is already used.

## Impact

- **Backend**: new package `backend/internal/caldav` (WebDAV/CalDAV handler, VTODO mapping, VTIMEZONE generation), migration `0040_todo_caldav.sql` (`todos.uid`, `todos.dav_name`, `todos.ical_extra`, `todos.ical_priority`, `todos.dav_revision`, project revisions, a tombstones table, `app_tokens.root_project_id`), new dependencies `github.com/emersion/go-ical` and, depending on the spike, `github.com/emersion/go-webdav`, auth middleware for Basic credentials, and token scope checks in the todos store.
- **Frontend**: "CalDAV" in the connected apps tab and dialogs (root project picker, include shared projects, server address and username), a "Repeats" icon and disabled checkbox for recurring todos on the page, the board and the widget, and en and de strings.
- **API docs**: the token schemas (`caldav`, `rootProjectId`) and the `recurring` and `recurring_todo` additions in `boardly.yaml`. `TestOpenAPIDocumentsMatchRoutes` skips `/dav/` and `/.well-known/caldav`, which are described here instead.
- **Export and import**: todos gain an optional `calendar` object in the export, and the import restores it. Older version 5 imports ignore the field and still read the document, so the version stays 5. Tombstones and revisions are left out.
