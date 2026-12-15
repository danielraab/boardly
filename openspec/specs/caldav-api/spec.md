# caldav-api Specification

## Purpose

Serves the user's todo projects and note categories as CalDAV calendar collections under /dav/, authenticated with a CalDAV app token, so that task and note apps sync them in both directions.

## Requirements

### Requirement: CalDAV endpoint and discovery
Boardly SHALL serve CalDAV (RFC 4791) for todos under `/dav/`, authenticated as described in "Basic authentication for CalDAV" in the `app-tokens` capability. `/.well-known/caldav` SHALL redirect with 301 to `/dav/`. `PROPFIND` on `/dav/` SHALL answer `DAV:current-user-principal` with `/dav/principals/<userId>/`. The principal SHALL answer `DAV:displayname` (the user's name, or slug), `CALDAV:calendar-home-set` with `/dav/calendars/<userId>/`, `DAV:principal-URL` and `CALDAV:calendar-user-address-set` with `mailto:<email>`. `OPTIONS` on any path under `/dav/` SHALL answer with `DAV: 1, 3, calendar-access` and `Allow` listing the methods of that resource. A principal or calendar home of another user, and any unknown path, answers 404.

#### Scenario: Discovery from the server address
- **WHEN** DAVx⁵ is set up with the address `https://boardly.example/` and a CalDAV token
- **THEN** it follows `/.well-known/caldav` to `/dav/`, finds the principal and the calendar home, and lists the user's projects as task lists

#### Scenario: Another user's home
- **WHEN** Bob's client sends `PROPFIND /dav/calendars/<Ann's userId>/`
- **THEN** the server responds 404

### Requirement: Collections
The calendar home SHALL contain one calendar collection per todo project in the token's scope (see "CalDAV token project scope" in the `app-tokens` capability), at `/dav/calendars/<userId>/<projectId>/`, the note collections of the token's note scope (see "Note collections" in the `caldav-notes` capability), and nothing else. Nested projects are listed side by side. A collection's `DAV:displayname` SHALL be the titles of the project and of its ancestors within the scope, joined with " / ", from the top. For a project of someone else, " (<owner's name or slug>)" is added. Every project collection SHALL answer these properties: `DAV:resourcetype` (`DAV:collection` and `CALDAV:calendar`), `DAV:displayname`, `CALDAV:supported-calendar-component-set` (only `VTODO`), `CALDAV:supported-calendar-data` (`text/calendar` version 2.0), `CALDAV:max-resource-size` (1048576), `DAV:supported-report-set` (`calendar-query`, `calendar-multiget`, `sync-collection`), `DAV:current-user-privilege-set`, `DAV:sync-token`, `CS:getctag` (namespace `http://calendarserver.org/ns/`), `ICAL:calendar-color` (namespace `http://apple.com/ns/ical/`) as the hex value of the project's colour when it has one, and `ICAL:calendar-order` as the project's place in a depth-first walk of the tree. Unknown properties are answered with 404 in the multistatus, as WebDAV requires.

#### Scenario: Flattened names
- **WHEN** Ann's token has the scope `all` and she has "Home" with the subproject "Garden"
- **THEN** her calendar home lists two collections named "Home" and "Home / Garden"

#### Scenario: Shared project name
- **WHEN** Ann shared "Home" with Bob, and Bob's token includes shared projects
- **THEN** Bob's calendar home lists a collection named "Home (Ann)"

#### Scenario: Only todos
- **WHEN** a client asks a project collection for `supported-calendar-component-set`
- **THEN** the answer contains only `VTODO`

#### Scenario: Projects and categories
- **WHEN** Ann's token has the project scope `all` and the note scope `all`, and she has the project "Home" and the category "Ideas"
- **THEN** her calendar home lists a VTODO collection "Home" and VJOURNAL collections "Ideas" and "Notes"

### Requirement: Supported methods
Calendar collections SHALL support `OPTIONS`, `PROPFIND` with `Depth` `0` or `1`, `REPORT`, and `MOVE` of their resources. Todo resources SHALL support `OPTIONS`, `GET`, `HEAD`, `PUT`, `DELETE`, `PROPFIND` and `MOVE`. `PROPFIND` with `Depth: infinity` SHALL answer 403 with the precondition `DAV:propfind-finite-depth`. `MKCALENDAR` on a new path directly in the calendar home SHALL create a project as described in "Creating projects from a client". `PROPPATCH` SHALL answer 207 with 403 for every property. `DELETE` of a collection, `COPY`, `MKCOL`, `LOCK` and `UNLOCK` SHALL answer 403, or 405 for methods the resource doesn't support at all.

#### Scenario: Infinite depth
- **WHEN** a client sends `PROPFIND` with `Depth: infinity` to the calendar home
- **THEN** the server responds 403 with `DAV:propfind-finite-depth`

#### Scenario: Collection can't be deleted
- **WHEN** a client sends `DELETE` for the collection of "Home"
- **THEN** the server responds 403, and "Home" still exists

#### Scenario: Rename from a client
- **WHEN** a client sends `PROPPATCH` setting the `displayname` of "Home" to "House"
- **THEN** the multistatus answers 403 for `displayname`, and the project is still called "Home"

### Requirement: Creating projects from a client
`MKCALENDAR` on `/dav/calendars/<userId>/<name>/` SHALL create a project of the user: at the top level for a token with the scope `all`, or as the last subproject of the token's root project. Its title is the `displayname` from the request body, or `<name>`, and its colour is the note colour closest to a given `calendar-color`. A `supported-calendar-component-set` with `VJOURNAL` and without `VTODO` SHALL create a category instead (see "Creating categories from a client" in the `caldav-notes` capability). A `supported-calendar-component-set` with neither SHALL be rejected with 403 and `CALDAV:supported-calendar-component`. A title the project rules reject, or a depth beyond the limit, SHALL be rejected with 403 and `CALDAV:valid-calendar-data`. The new collection is at `/dav/calendars/<userId>/<projectId>/`, and the response carries that address in `Location`.

#### Scenario: New list in Tasks.org
- **WHEN** Ann creates the list "Errands" in Tasks.org with an `all` token
- **THEN** a top-level project "Errands" exists in Boardly, and the client finds it in the calendar home

#### Scenario: Events calendar
- **WHEN** a client sends `MKCALENDAR` with a component set of only `VEVENT`
- **THEN** the server responds 403 with `CALDAV:supported-calendar-component`, and no project is created

### Requirement: Todo resources
Each todo of a project in scope SHALL be one resource in its project's collection, named by its resource name: the name a client gave it when creating it, or `<id>.ics` for todos created in Boardly. `GET` SHALL return `text/calendar; charset=utf-8` with one `VCALENDAR` (`VERSION:2.0`, `PRODID:-//Boardly//Todos//EN`), the todo as one master `VTODO` with its mapped properties (see "Mapped properties") and the properties kept as received (see "Properties kept as received"), any stored overrides, and a `VTIMEZONE` for every `TZID` used. Every resource SHALL have a strong `ETag` that changes whenever its content changes, and `PROPFIND` SHALL answer `DAV:getetag`, `DAV:getcontenttype`, `DAV:getcontentlength`, `DAV:getlastmodified` and `DAV:resourcetype` for it. Subtasks are resources of their own in the same collection.

#### Scenario: Todo made in Boardly
- **WHEN** Ann created "Call plumber" in "Home" on the web
- **THEN** the collection of "Home" contains `<id>.ics` with a VTODO whose `UID` is the todo's UID and whose `SUMMARY` is "Call plumber"

#### Scenario: ETag changes on change
- **WHEN** Ann renames "Call plumber" on the web
- **THEN** the resource's `ETag` differs from before

### Requirement: Reports
`REPORT` on a collection SHALL support:
- `CALDAV:calendar-multiget` for the given resources, answering 404 for unknown ones,
- `CALDAV:calendar-query` with the filters of RFC 4791 section 9.7 on `VCALENDAR` and `VTODO`: `comp-filter` (including `is-not-defined`), `prop-filter`, `param-filter`, `text-match` (with `collation` `i;ascii-casemap`, `i;octet` and `i;unicode-casemap`, `negate-condition`), and `time-range` on `VTODO` as in RFC 4791 section 9.9, also on `VALARM`, with the properties as `GET` would return them,
- `DAV:sync-collection` (RFC 6578) with `sync-level` `1`, see "Sync".

All three SHALL honour `DAV:prop` and `CALDAV:calendar-data`, including partial retrieval with `comp` and `prop` elements. A query for `VEVENT` or `VJOURNAL` returns no resources. Other reports, and `free-busy-query`, answer 403 with `DAV:supported-report`.

#### Scenario: Open todos only
- **WHEN** Thunderbird sends a `calendar-query` for VTODOs whose `COMPLETED` is not defined and whose `STATUS` is not `CANCELLED`
- **THEN** the response contains only the open todos of the collection

#### Scenario: Due this week
- **WHEN** a client queries VTODOs with a `time-range` for this week
- **THEN** the todos whose due dates fall into it are returned, by the rules of RFC 4791 section 9.9

### Requirement: Sync
Every change that affects what a collection returns SHALL change its `CS:getctag` and its `DAV:sync-token`: a todo added, changed, deleted, moved in or moved out, by any means (the web app, the Boardly API, the widget, CalDAV, or a cascade), and a change of the project's title, colour or place. A `sync-collection` report with a token SHALL return the resources changed since that token with their requested properties, and the resources removed since then with status 404, and a new `sync-token`. Removed resources are remembered for 30 days. A token that is older, or that wasn't issued for this collection, SHALL answer 403 with `DAV:valid-sync-token`. A report without a token returns every resource.

#### Scenario: Ticked off on the web
- **WHEN** Ann ticks off "Mow lawn", with its subtask "Buy fuel", on the web, and DAVx⁵ then syncs with its last token
- **THEN** the report lists the resources of "Mow lawn" and "Buy fuel" as changed

#### Scenario: Deleted on the web
- **WHEN** Ann deletes "Call plumber" on the web and a client syncs with its last token
- **THEN** the report lists the resource of "Call plumber" with status 404

#### Scenario: Old token
- **WHEN** a client syncs with a token from 40 days ago
- **THEN** the server responds 403 with `DAV:valid-sync-token`

### Requirement: Writing todos
`PUT` of a resource in a collection the user can edit SHALL create or replace a todo from a `text/calendar` body with exactly one `VCALENDAR`, which contains VTODO components with one and the same `UID`: one master without `RECURRENCE-ID`, and any number of overrides with one, besides `VTIMEZONE` components. The server SHALL answer:
- 201 when it created a todo, and 204 when it replaced one,
- 412 when `If-Match` doesn't match the current `ETag`, or `If-None-Match: *` is given and the resource exists,
- 403 with `CALDAV:supported-calendar-data` for another content type, `CALDAV:valid-calendar-data` for a body that isn't valid iCalendar, `CALDAV:supported-calendar-component` for a `VEVENT`, `VJOURNAL` or `VFREEBUSY`, `CALDAV:valid-calendar-object-resource` for several UIDs, no master VTODO, or values Boardly can't keep (see "Mapped properties"), `CALDAV:max-resource-size` for a body larger than 1 MiB, and `CALDAV:no-uid-conflict` with the existing resource's address for a new resource name whose UID another resource of this collection already has, or of a collection of the same owner that the user can't edit,
- 403 with `DAV:need-privileges` in a collection the user can only read.

The response to a `PUT` SHALL NOT carry an `ETag` when the stored todo differs from the body, which is the case whenever Boardly fills in or normalises properties, so that clients fetch it again.

#### Scenario: New todo from Tasks.org
- **WHEN** Tasks.org sends `PUT .../<id of Home>/a1b2.ics` with `If-None-Match: *` and a VTODO with the UID `a1b2` and `SUMMARY:Buy milk`
- **THEN** the server responds 201, "Buy milk" is at the end of the top-level todos of "Home" without a section, and its resource name is `a1b2.ics`

#### Scenario: Stale edit
- **WHEN** Ann edited "Buy milk" on the web after the client fetched it, and the client sends `PUT` with its old `ETag` in `If-Match`
- **THEN** the server responds 412, and the todo keeps Ann's edit

#### Scenario: Event
- **WHEN** a client sends `PUT` with a `VEVENT`
- **THEN** the server responds 403 with `CALDAV:supported-calendar-component`

### Requirement: Mapped properties
The master VTODO SHALL be mapped to the todo as follows, on `PUT` and on `GET`:
- `UID` is the todo's UID.
- `SUMMARY` is the title. Line breaks in it become spaces. A missing or empty `SUMMARY`, or one longer than 500 characters, is rejected with `CALDAV:valid-calendar-object-resource`.
- `DESCRIPTION` is the description as Markdown (see "Description over CalDAV").
- `PRIORITY` is the priority (see "Priority over CalDAV").
- `DUE` is the due date (see "Due date over CalDAV").
- `STATUS` and `COMPLETED` are the done state (see "Status over CalDAV").
- `RELATED-TO` with `RELTYPE=PARENT`, or without `RELTYPE`, is the parent (see "Subtasks over CalDAV").
- `X-BOARDLY-SECTION` is the ID of the todo's section. On `PUT`, an unknown ID, or one of a section of another project, means no section, and a subtask always takes its parent's section.
- `X-STATUS` is the title of the todo's section, and is missing for a todo without a section (see "Sections as extended status").
- `X-APPLE-SORT-ORDER` is written as the todo's position among its siblings. Incoming values are ignored: a todo created through CalDAV goes to the end of its siblings, and an existing todo keeps its position unless its parent or section changes.
- `DTSTAMP` and `LAST-MODIFIED` are the time of last change, `CREATED` the creation time, and `SEQUENCE` the todo's version minus 1. Incoming values of these are ignored.

#### Scenario: Title with a line break
- **WHEN** a client sends a VTODO with `SUMMARY:Call\nplumber`
- **THEN** the todo's title is "Call plumber"

#### Scenario: Missing summary
- **WHEN** a client sends a VTODO without `SUMMARY`
- **THEN** the server responds 403 with `CALDAV:valid-calendar-object-resource`, and nothing is stored

#### Scenario: Section on the board
- **WHEN** Ann moves "Mow lawn" to the column "Garden" on the board, and a client fetches it
- **THEN** its VTODO has `X-BOARDLY-SECTION` with the ID of "Garden" and `X-STATUS:Garden`

### Requirement: Sections as extended status
On `PUT`, a non-empty `X-STATUS` (after trimming) SHALL decide the section of a top-level todo when the todo has no section yet or its section has another title. It names the section of the todo's project with exactly that title, the first by position when several have it. When the project has no section with that title, Boardly SHALL create one with that title at the end of the project's sections; a title longer than 200 characters is ignored. In every other case `X-BOARDLY-SECTION` decides, as described in "Mapped properties": a missing or empty `X-STATUS` never removes the todo from its section on its own. A subtask always takes its parent's section, whatever its `X-STATUS` says. Renaming a section SHALL give each of its todos a new revision, because their `X-STATUS` changes.

#### Scenario: Card moved in jtx Board
- **WHEN** "Mow lawn" is in the section "Garden", and jtx Board sends it with the old `X-BOARDLY-SECTION` of "Garden" and `X-STATUS:Later`, and "Home" has a section "Later"
- **THEN** "Mow lawn" is in the section "Later"

#### Scenario: New column in jtx Board
- **WHEN** a client sends "Mow lawn" with `X-STATUS:Next week`, and "Home" has no section with that title
- **THEN** "Home" gets the section "Next week" at the end of its sections, and "Mow lawn" is in it

#### Scenario: Section ID changed by another client
- **WHEN** "Mow lawn" is in "Garden", and a client sends it with `X-STATUS:Garden` and the `X-BOARDLY-SECTION` of "Later"
- **THEN** "Mow lawn" is in the section "Later"

#### Scenario: Extended status dropped
- **WHEN** "Mow lawn" is in "Garden", and jtx Board sends it without `X-STATUS` and with the `X-BOARDLY-SECTION` of "Garden"
- **THEN** "Mow lawn" stays in "Garden"

#### Scenario: Subtask with another status
- **WHEN** a client sends the subtask "Buy fuel" of "Mow lawn" in "Garden" with `X-STATUS:Later`
- **THEN** "Buy fuel" stays in "Garden", and no section "Later" is created

#### Scenario: Section renamed
- **WHEN** Ann renames "Garden" to "Yard" on the web, and a client syncs
- **THEN** the sync reports "Mow lawn" and its subtasks as changed, and their VTODOs have `X-STATUS:Yard`

### Requirement: Priority over CalDAV
Boardly SHALL write `PRIORITY` as 1 for `urgent`, 3 for `high`, 5 for `normal` and 9 for `low`, and read 1 and 2 as `urgent`, 3 and 4 as `high`, 0, 5 and a missing `PRIORITY` as `normal`, and 6 to 9 as `low`. When a client sends a value, Boardly SHALL keep it and write it back for as long as the todo's priority stays the level it was read as. A priority changed in Boardly is written as the level's value above.

#### Scenario: Client value kept
- **WHEN** a client sends `PRIORITY:7` and nobody changes the priority in Boardly
- **THEN** the todo's priority is `low`, and the client gets `PRIORITY:7` back

#### Scenario: Changed in Boardly
- **WHEN** Ann then sets the priority to `urgent` on the web
- **THEN** the VTODO has `PRIORITY:1`

### Requirement: Due date over CalDAV
`DUE;VALUE=DATE` SHALL be read as a date-only due date. `DUE` as a date-time in UTC (ending in `Z`) is read as a time in the zone `UTC`. With a `TZID` that is an IANA zone name, or whose `VTIMEZONE` has an `X-LIC-LOCATION` or `TZID` that names one, the zone is that IANA name. A date-time with another `TZID` is converted to UTC with its `VTIMEZONE` and stored in the zone `UTC`. A date-time without `TZID` is a floating time. Seconds are dropped. Boardly SHALL write the due date back the same way: a date as `VALUE=DATE`, a zoned time with `TZID`, `UTC` with `Z`, and a floating time without `TZID`. A VTODO with `DURATION` and without `DUE` has no due date in Boardly, and its `DTSTART` and `DURATION` are kept as received.

#### Scenario: Zoned due time
- **WHEN** a client sends `DUE;TZID=Europe/Vienna:20261224T180000`
- **THEN** the todo is due on 2026-12-24 at 18:00 in `Europe/Vienna`, and the client gets back the same `DUE` with a `VTIMEZONE` for `Europe/Vienna`

#### Scenario: Windows zone name
- **WHEN** Outlook-style data sends `DUE;TZID=W. Europe Standard Time:20261224T180000` with its `VTIMEZONE`
- **THEN** the todo is due at 17:00 in `UTC`

### Requirement: Status over CalDAV
On `PUT`, `STATUS:COMPLETED`, a `COMPLETED` property, or `STATUS:CANCELLED` SHALL set the todo done, with `COMPLETED` as its completion time, or the time of the request without one. `STATUS:NEEDS-ACTION`, `STATUS:IN-PROCESS` or no `STATUS` without `COMPLETED` set it open. `IN-PROCESS` and `CANCELLED` are kept and written back while the todo stays open or done, respectively. Otherwise Boardly SHALL write `STATUS:COMPLETED` with `COMPLETED` for a done todo and `STATUS:NEEDS-ACTION` for an open one. A done change through CalDAV SHALL cascade as described in "Completing todos" in the `todos` capability.

#### Scenario: Completed in the phone app
- **WHEN** Tasks.org sends "Mow lawn" with `STATUS:COMPLETED` and `COMPLETED:20261210T080000Z`
- **THEN** "Mow lawn" and its open subtasks are done in Boardly, completed at that time

#### Scenario: Cancelled
- **WHEN** a client sends `STATUS:CANCELLED`
- **THEN** the todo is done in Boardly, and the client gets `STATUS:CANCELLED` back

#### Scenario: Reopened on the web
- **WHEN** Ann reopens that cancelled todo on the web
- **THEN** the VTODO has `STATUS:NEEDS-ACTION` and no `COMPLETED`

### Requirement: Description over CalDAV
Boardly SHALL write the description as Markdown in `DESCRIPTION` (see "Content as Markdown" in the `note-document` capability), and leave `DESCRIPTION` out without a description. On `PUT`, `DESCRIPTION` SHALL be read as Markdown (see "Content from Markdown" in the `note-document` capability), with task items turned into bullet items that start with `[ ] ` or `[x] `, and images into links. A description that would be larger than allowed is rejected with `CALDAV:max-resource-size`. Other forms of the description (`X-ALT-DESC`, `STYLED-DESCRIPTION`) are kept as received until the description is changed in Boardly, and are then left out.

#### Scenario: Markdown both ways
- **WHEN** Ann writes a bullet list "kitchen", "bathroom" in the description on the web
- **THEN** the VTODO's `DESCRIPTION` is `- kitchen\n- bathroom`

#### Scenario: Plain text from a client
- **WHEN** Apple Reminders sends `DESCRIPTION:Ask about the\nboiler`
- **THEN** the description is one paragraph "Ask about the", a line break, "boiler"

### Requirement: Properties kept as received
Every property, parameter and component of a VTODO that "Mapped properties" doesn't map SHALL be stored as received and written back unchanged on every `GET` and report, also after the todo was changed in Boardly. This includes `RRULE`, `RDATE`, `EXDATE`, `RECURRENCE-ID` overrides, `DTSTART`, `DURATION`, `PERCENT-COMPLETE`, `CATEGORIES`, `CLASS`, `URL`, `LOCATION`, `GEO`, `COMMENT`, `ATTACH`, `ORGANIZER`, `ATTENDEE`, `CONTACT`, `RESOURCES`, `REQUEST-STATUS`, `RELATED-TO` with another `RELTYPE`, `COLOR`, `IMAGE`, `CONFERENCE`, `LINK`, `CONCEPT`, `REFID`, `STRUCTURED-DATA`, `VALARM` with its properties, and every `X-` and IANA property. The only exceptions SHALL be:
- `X-ALT-DESC` and `STYLED-DESCRIPTION` are left out once the description is changed in Boardly.
- `DURATION` is left out once a due date is set in Boardly.
- `PERCENT-COMPLETE` is left out when the todo is set done or open in Boardly and it says otherwise (below 100 for done, 100 for open).
- A `PUT` replaces everything that was stored before with what it contains.

#### Scenario: Alarm survives an edit on the web
- **WHEN** Tasks.org saved "Call plumber" with a `VALARM` and `CATEGORIES:Phone`, and Ann renames it on the web
- **THEN** the client gets the new `SUMMARY` together with the same `VALARM` and `CATEGORIES:Phone`

#### Scenario: Unknown X- property
- **WHEN** a client sends `X-OC-HIDESUBTASKS:1`
- **THEN** every later `GET` of the todo contains `X-OC-HIDESUBTASKS:1`

### Requirement: Subtasks over CalDAV
A VTODO with a parent `RELATED-TO` SHALL become a subtask of the todo with that UID in the same project. The server SHALL reject a `PUT` or `MOVE` with 403 and the precondition `valid-parent` in the namespace `https://boardly.app/ns/` when the parent UID isn't a todo in the same collection, when there is more than one parent, when the parent is the todo itself or one of its subtasks, or when the todo or one of its subtasks would be deeper than allowed (see "Subtasks" in the `todos` capability). A VTODO without a parent `RELATED-TO` is a top-level todo. Boardly SHALL write a subtask's parent as `RELATED-TO;RELTYPE=PARENT:<parent's UID>`.

#### Scenario: Subtask from jtx Board
- **WHEN** jtx Board sends "Buy fuel" with `RELATED-TO;RELTYPE=PARENT:<UID of Mow lawn>` in the same list
- **THEN** "Buy fuel" is a subtask of "Mow lawn" in Boardly, in its section

#### Scenario: Parent not there yet
- **WHEN** a client sends a subtask whose parent UID doesn't exist in the collection
- **THEN** the server responds 403 with `valid-parent`, and nothing is stored

#### Scenario: Parent in another list
- **WHEN** a client sends a subtask whose parent is a todo in another collection
- **THEN** the server responds 403 with `valid-parent`

### Requirement: Deleting over CalDAV
`DELETE` of a todo resource in a collection the user can edit SHALL delete the todo with all its subtasks (see "Deleting todos" in the `todos` capability), honouring `If-Match`, and answer 204. Clients see the subtasks' removal through sync. In a collection the user can only read, it answers 403 with `DAV:need-privileges`.

#### Scenario: Delete a parent in a client
- **WHEN** a client deletes "Mow lawn", which has the subtask "Buy fuel"
- **THEN** both no longer exist in Boardly, and the next sync reports both resources as removed

### Requirement: Moving todos over CalDAV
UIDs SHALL be unique among the todos of one project owner. A `PUT` of a new resource name whose UID belongs to a todo of the same owner in another collection that the user can edit SHALL move that todo, with its subtasks, to this collection under the new resource name, keeping its ID, and then apply the body. `MOVE` of a todo resource to a new resource name in another collection of the same owner that the user can edit SHALL do the same without changing the content. Afterwards the old resource no longer exists. A `DELETE` of it answers 404. A `MOVE` into a collection of another owner, or with `Overwrite: F` onto an existing resource, SHALL answer 403 or 412 as WebDAV requires. A `DELETE` followed by a `PUT` with the same UID creates a new todo.

#### Scenario: Move by PUT
- **WHEN** a client moves "Call plumber" from "Home" to "Work" by sending `PUT` to "Work" first and `DELETE` to "Home" afterwards
- **THEN** "Call plumber" is in "Work" with the same ID in Boardly, and the `DELETE` answers 404

#### Scenario: WebDAV MOVE
- **WHEN** a client sends `MOVE` for "Mow lawn" from "Home" to "Garden", and "Mow lawn" has the subtask "Buy fuel"
- **THEN** "Mow lawn" and "Buy fuel" are in "Garden", and both keep their IDs

### Requirement: Read-only collections
A collection of a project the user has only the level `read` on SHALL answer `DAV:current-user-privilege-set` with `DAV:read` only, and every `PUT`, `DELETE`, `MOVE` into or out of it with 403 and `DAV:need-privileges`. Collections the user owns or has the level `edit` on answer `DAV:read`, `DAV:write`, `DAV:write-content`, `DAV:write-properties`, `DAV:bind` and `DAV:unbind`.

#### Scenario: Read share in DAVx⁵
- **WHEN** Ann shared "Home" with Bob at the level `read`, and Bob's token includes shared projects
- **THEN** DAVx⁵ shows "Home (Ann)" as read-only, and a `PUT` into it answers 403
