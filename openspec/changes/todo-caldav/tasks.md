## 1. Spike

- [ ] 1.1 Try `github.com/emersion/go-webdav/caldav` with a toy backend against DAVx⁵ and Thunderbird: `sync-collection`, `MOVE`, `MKCALENDAR`, `current-user-privilege-set`, precondition error bodies, `getctag`, `calendar-color`, custom auth
- [x] 1.2 Decide between go-webdav and an own handler on `encoding/xml` (with `go-ical` either way), and record the decision and its reasons in `design.md`

## 2. Database and store

- [x] 2.1 Add migration `0040_todo_caldav.sql`: `todos.uid`, `dav_name`, `ical_extra`, `ical_priority`, `dav_revision`; `todo_projects.dav_revision`; `todo_dav_tombstones`; the revision counter; `app_tokens.root_project_id`; unique indexes (owner, uid) and (project, dav_name); backfill `uid` = `id` and `dav_name` = `id || '.ics'`
- [x] 2.2 Give every todo write (web, API, widget, CalDAV, cascades, moves, deletes) a new revision, and write tombstones when todos leave a project; bump the project's revision on title, colour or place changes
- [x] 2.3 Add a daily cleanup of tombstones older than 30 days to the existing jobs
- [x] 2.4 Add `uid` and `recurring` to todo responses, reject done changes of recurring todos with `409 recurring_todo`, and skip recurring subtasks in the done cascade
- [x] 2.5 Store tests: revisions on every kind of write, tombstones on delete and move, recurring rules, UID and resource name uniqueness

## 3. App tokens

- [x] 3.1 Add the app `caldav` with `rootProjectId` and `includeShared` on create, edit and list, with `invalid_root_project`, and revoke `caldav` tokens when their root project is deleted
- [x] 3.2 Add the project scope check for `caldav` tokens in the todos store, and make sure other apps reach no todos and `caldav` tokens reach no favourites or notes
- [x] 3.3 Add Basic and Bearer authentication middleware for `/dav/` and `/.well-known/caldav` with the uniform 401 and last-used tracking
- [x] 3.4 Tests for every scenario of the `app-tokens` delta
- [x] 3.5 Update the token schemas (`caldav`, `rootProjectId`) in `backend/internal/httpapi/openapi/boardly.yaml`

## 4. iCalendar mapping

- [x] 4.1 Create package `backend/internal/caldav` and parse a `PUT` body with `go-ical`: one VCALENDAR, one UID, master and overrides, VTIMEZONEs, size limit, and rejection of other components
- [x] 4.2 Map the master VTODO to todo fields (title, description from Markdown with task items and images downgraded, priority with raw value, due with IANA, UTC, Windows-zone and floating cases, status and completion, parent, section), and everything else into `ical_extra`
- [x] 4.3 Write a todo as VCALENDAR: generated properties merged into the stored master, stored overrides, `X-APPLE-SORT-ORDER` from the position, and the exceptions of "Properties kept as received"
- [x] 4.4 Generate VTIMEZONEs from Go's zone database for zones without a stored VTIMEZONE
- [x] 4.5 Table-driven round-trip tests: every property in "Properties kept as received" survives a `PUT`, a web edit and a `GET`; priority, due, status and description mappings both ways

## 5. WebDAV and CalDAV protocol

- [x] 5.1 Add discovery: `/.well-known/caldav` redirect, `/dav/` with `current-user-principal`, principal properties, the calendar home
- [x] 5.2 Add collections for the projects in scope with all properties of "Collections", flattened and owner-suffixed names, colours and order
- [x] 5.3 Add `OPTIONS` and `PROPFIND` (depth 0 and 1, `propfind-finite-depth`, 404 for unknown properties), and 403 for `PROPPATCH`, collection `DELETE`, `COPY`, `MKCOL`, `LOCK` and `UNLOCK`
- [x] 5.4 Add `GET` and `HEAD` with strong ETags
- [x] 5.5 Add `PUT` with conditional headers, every precondition of "Writing todos", no ETag on normalised responses, and the structure checks with `valid-parent`
- [x] 5.6 Add `DELETE` with subtasks, `MOVE`, and moves by `PUT` of a known UID within the same owner
- [x] 5.7 Add `MKCALENDAR` creating a project at the top level or below the token's root
- [x] 5.8 Add `calendar-multiget`, `calendar-query` with the full filter evaluation of RFC 4791 9.7 and 9.9 (including partial `calendar-data`), and `sync-collection` with tombstones and `valid-sync-token`
- [x] 5.9 Add read-only collections for `read` shares, with `current-user-privilege-set` and `need-privileges`
- [x] 5.10 Exclude `/dav/` and `/.well-known/caldav` in `TestOpenAPIDocumentsMatchRoutes`, and add the CalDAV note with the RFC 4791 link to the Boardly document's description

## 6. Export and import

- [x] 6.1 Export `calendar` (`uid`, `resourceName`, `data`) for each todo, keep the format version at 5, and list the tombstones table as left out in the table coverage test
- [x] 6.2 Import `calendar` with the UID and resource name conflict rules, and give todos without it their new ID as UID
- [x] 6.3 Export and import tests for the scenarios of the deltas, including importing into the same account

## 7. Frontend

- [x] 7.1 Load the `frontend-design` skill for the CalDAV token UI and the "Repeats" state
- [x] 7.2 Add "CalDAV" to the create and edit dialogs: root project tree picker with "All projects", "Include projects shared with me", and after creating the server address `<BOARDLY_BASE_URL>/dav/` and the username with copy buttons
- [x] 7.3 Show `caldav` tokens in the list with the calendar icon, root project path or "All projects" or "Deleted project", and "Shared projects included"
- [x] 7.4 Show the "Repeats" icon and the disabled checkbox with the tooltip for recurring todos on the list view, the board, the todo dialog and the todo list widget
- [x] 7.5 Add every new string in en and de, and Vitest tests for the dialogs, the list and the recurring state

## 8. Tests with real clients

- [ ] 8.1 Record request sequences from DAVx⁵ (with Tasks.org and jtx Board), Thunderbird and Apple Reminders, and replay them in Go tests against the handler
- [ ] 8.2 Test by hand with each target client: discovery, initial sync, create, edit, complete, subtasks, move between lists, delete, a read-only shared list, recurring todos, and an edit on the web picked up by the next sync
- [ ] 8.3 Check whether any client sends a subtask before its parent. If one does, note it in `design.md` as input for a follow-up change

## 9. Checks and docs

- [x] 9.1 Run the backend checks and tests, then the frontend checks and tests
- [x] 9.2 Add a "CalDAV sync" section to `README.md`: setup in DAVx⁵, Thunderbird and Apple Reminders, what is synced, recurring todos, and known limits (order, nested lists shown flat, parents must exist first)

## 10. Sections as extended status (jtx Board)

- [x] 10.1 Write the section title as `X-STATUS` in the VTODO, and add `X-STATUS` to the mapped properties so a stored value is never written twice
- [x] 10.2 On `PUT`, let a non-empty `X-STATUS` that differs from the current section's title choose or create the section of a top-level todo, as in "Sections as extended status"; ignore it on subtasks
- [x] 10.3 Give the todos of a section new revisions when the section is renamed
- [x] 10.4 Tests for every scenario of "Sections as extended status", including the HTTP tests of a jtx-style move and a sync after a rename
- [x] 10.5 Mention the jtx Board kanban (columns from extended statuses) in the README's "CalDAV sync" section
