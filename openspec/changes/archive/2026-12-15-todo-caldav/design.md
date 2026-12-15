## Context

After `todo-projects`, `todo-board`, `todo-sharing` and `todo-widget`, Boardly has nested projects with sections, nested todos (title, reduced note-document description, priority, due date with optional time and zone, done, position, version), project sharing with `read` and `edit`, and app tokens for Karakeep, Linkwarden and Memos with Bearer auth. This change opens the todos to CalDAV clients. Target clients for testing: DAVx⁵ with Tasks.org and jtx Board (Android), Thunderbird, GNOME Evolution and Errands, and Apple Reminders (iOS and macOS).

## Goals / Non-Goals

**Goals:**
- A standards-conformant CalDAV server for VTODO that the target clients can discover, sync and edit through.
- No data loss for clients: everything Boardly doesn't model goes back to them unchanged.
- A todo edited in Boardly and in a client stays one todo with one ID, including moves between projects.

**Non-Goals:**
- VEVENT and VJOURNAL, free-busy, scheduling (RFC 6638 inbox and outbox, iTIP), WebDAV ACL editing, locking (class 2), and CardDAV.
- Computing recurrences, alarms or notifications in Boardly.
- Nested calendar collections. Clients don't support them.
- Changing a project's name, colour or place from a client (`PROPPATCH` on collections), and deleting projects from a client.

## Decisions

### URL layout and discovery

```
 /.well-known/caldav                 301 → /dav/
 /dav/                               DAV root: current-user-principal
 /dav/principals/<userId>/           principal: calendar-home-set, displayname
 /dav/calendars/<userId>/            calendar home: one child collection per project in scope
 /dav/calendars/<userId>/<projectId>/            VTODO collection
 /dav/calendars/<userId>/<projectId>/<name>      one todo (resource name chosen by the client)
```

The project ID in the path is the project's real ID, also for shared projects. The home path belongs to the authenticated user, so the same shared project appears in each recipient's own home. Requests for another user's home answer 404.

### Library: spike first

`github.com/emersion/go-ical` parses and writes iCalendar, and it is used in any case. For the protocol layer, `github.com/emersion/go-webdav/caldav` offers a server with a backend interface. A 1–2 day spike (task 1) checks it against what this design needs: `sync-collection`, `MOVE`, `MKCALENDAR`, `current-user-privilege-set`, precondition error bodies, `getctag`, custom properties and our auth middleware. If it misses more than a little, Boardly writes its own handler on `encoding/xml`, with the filter evaluation of `calendar-query` taken from or modelled on go-webdav's. The spec is written against the RFCs, not against a library.

**Decision (task 1.2): own handler, own iCalendar codec.** The spike compared go-webdav v0.8.1's `caldav` server with this design by reading its code. The spike didn't test against DAVx⁵ or Thunderbird. The library has no `sync-collection`, no `MOVE` for calendar objects, no `getctag`, `current-user-privilege-set` or `calendar-color`, and only a fixed set of precondition errors. Its backend interface has no room for collection properties of our own. Adding all of that would mean forking most of the server. Boardly therefore has its own handler on `encoding/xml` in `backend/internal/caldav`. go-ical is dropped too: its encoder doesn't fold lines longer than 75 octets, sorts properties alphabetically, rejects parameter values with quotes, and checks components more strictly than the clients' data needs. It also has no tagged release. The package has its own small codec instead: content lines, folding, escaping and ordered properties, about 300 lines. The filter evaluation of `calendar-query` is written against RFC 4791 9.7 to 9.9, with go-webdav's `match.go` as a reference.

**Revisions by triggers.** Every write to `todos` gets its revision from SQLite triggers (`AFTER INSERT`, `AFTER UPDATE`, `AFTER DELETE`), not from the store code. That covers the web app, the API, the widget, the import, CalDAV and every cascade, including deletes through `ON DELETE CASCADE` (SQLite fires triggers for those). The triggers also write the tombstones. Tombstones have no foreign key on the project, because a cascade from a project delete would otherwise fail or remove them. The daily cleanup removes tombstones of projects that no longer exist. A collection's `getctag` also takes the revisions of the project's ancestors, because their titles are part of its `displayname`. `todos.owner_id` (the project owner, which a todo never changes) carries the unique index on (owner, UID). `todos.recurring` is derived from the stored data on every write, so lists and cascades don't parse iCalendar.

**Leniency.** A `PROPFIND` without a `Depth` header is treated as `Depth: 0` instead of infinity (which RFC 4918 implies), because infinity is refused anyway and some clients leave the header out on single resources. A `PUT` response never carries an `ETag`, not only when the stored todo differs from the body: Boardly nearly always fills in or normalises properties, and clients then fetch the todo again, which is always correct.

### Authentication

`/dav/` and `/.well-known/caldav` accept `Authorization: Basic` with any username and an active `caldav` token as the password, or `Authorization: Bearer <token>`. Most CalDAV clients only do Basic, and asking for a username they then ignore matches what Nextcloud and Fastmail do with app passwords. A failed or missing credential answers 401 with `WWW-Authenticate: Basic realm="Boardly", charset="UTF-8"`. Session cookies don't count. The token's scope (all projects or a root project, with or without shared projects) defines which projects are collections.

### Storage

```
 todos            + uid TEXT NOT NULL           unique per project owner (index on owner, uid)
                  + dav_name TEXT NOT NULL      unique per project; "<id>.ics" for todos made in Boardly
                  + ical_extra TEXT NULL        the stored iCalendar data (see below)
                  + ical_priority INTEGER NULL  the client's raw PRIORITY while it matches the level
                  + dav_revision INTEGER NOT NULL
 todo_projects    + dav_revision INTEGER NOT NULL
 todo_dav_tombstones (project_id, dav_name, uid, revision, deleted_at)
 dav_revisions    a single-row counter
 app_tokens       + root_project_id NULL (ON DELETE SET NULL, and the store revokes caldav tokens)
```

`uid` is filled with the todo's ID for existing todos. Every write to a todo, in Boardly or through CalDAV, including the server-side cascades, takes the next value of the counter as its `dav_revision`. Every todo that leaves a project, by being deleted or moved out, leaves a tombstone with a new revision in that project. A project's `dav_revision` changes when its title, colour or place changes, or when it gains or loses a todo. `getctag` and the `sync-token` of a collection are derived from the highest revision among the project, its todos and its tombstones. Tombstones are kept for 30 days. A `sync-token` older than the oldest kept tombstone of the collection gets `403 DAV:valid-sync-token`, and the client does a full sync.

### What is stored, and how a todo is written

```
 PUT body ──► parse VCALENDAR ──► master VTODO ──► mapped properties ──► todo columns
                    │                    └──► all other properties ──┐
                    ├──► VTODO overrides (RECURRENCE-ID) ────────────┤──► ical_extra
                    └──► VTIMEZONEs referenced by stored props ──────┘
                         (other X- components of the calendar too)

 GET ──► VCALENDAR{ PRODID, VERSION, VTIMEZONEs, VTODO{ generated mapped props ∪ stored props },
                    stored overrides }
```

`ical_extra` holds one iCalendar object with the master VTODO's unmapped properties and sub-components (VALARM), the override VTODOs, and the VTIMEZONEs that stored properties need. Writing a todo merges the generated properties into the stored master. Boardly never edits stored properties, except for the few that would contradict a field Boardly changed (see the spec's "Properties kept as received"). This keeps the round trip lossless without modelling 40 properties.

### Mapping decisions

| Boardly | iCalendar | Notes |
|---|---|---|
| title | `SUMMARY` | Line breaks become spaces. Empty, missing or over 500 characters is rejected |
| description | `DESCRIPTION` (Markdown) | Through "Content as Markdown" and "Content from Markdown". Task items become bullet items, and images become links |
| priority | `PRIORITY` | write urgent 1, high 3, normal 5, low 9. Read 1–2 urgent, 3–4 high, 0 and 5 normal, 6–9 low. The raw value is kept while the level doesn't change |
| due | `DUE` | `VALUE=DATE` is a date. `Z` is the zone `UTC`. A `TZID` that is an IANA name, or whose VTIMEZONE matches one, keeps it, and others are converted to UTC. No TZID is floating |
| done, completedAt | `STATUS`, `COMPLETED` | See the spec for `IN-PROCESS` and `CANCELLED` |
| parent | `RELATED-TO;RELTYPE=PARENT` | `RELTYPE` defaults to `PARENT` (RFC 5545 3.2.15). Other `RELATED-TO` are stored |
| section | `X-BOARDLY-SECTION` | the section's ID. An unknown or foreign ID means no section |
| section (title) | `X-STATUS` | jtx Board's extended status. Written as the section's title. On `PUT` it decides when it differs from the current section's title, see "Sections in jtx Board" |
| position | `X-APPLE-SORT-ORDER` | written only. See "Order" below |
| created, updated, version | `CREATED`, `LAST-MODIFIED`, `DTSTAMP`, `SEQUENCE` | generated, and incoming values ignored |

### Sections in jtx Board

jtx Board can build its kanban columns from an extended status, which it writes as `X-STATUS` next to the standard `STATUS`. Each extended status maps to one standard status, and dragging a card into a column sets both. Boardly writes the todo's section title as `X-STATUS`, so a jtx kanban based on extended statuses shows Boardly's sections.

DAVx⁵ keeps properties it doesn't know, so a todo moved in jtx comes back with the old `X-BOARDLY-SECTION` and the new `X-STATUS`. Boardly knows the current section, so it can tell which of the two the client changed: a non-empty `X-STATUS` that differs from the current section's title (or any `X-STATUS` on a todo without a section) decides, otherwise `X-BOARDLY-SECTION` does, as before. A title that matches no section of the project creates the section at the end, so a new column in jtx becomes a section. Titles are matched after trimming, exactly; with several sections of the same title, the first by position wins. A missing `X-STATUS` never removes a section: jtx drops it when a card goes into a column of a standard status, and that shouldn't take the todo out of its section.

Subtasks keep their parent's section, so an `X-STATUS` on a subtask is ignored. Renaming a section changes the `X-STATUS` of all its todos, so they get new revisions and clients fetch them again. The extended statuses saved in jtx keep the old name until the user renames them there too. That is accepted.

### VTIMEZONE

Clients need a VTIMEZONE for every `TZID` used. When the client sent one for a zone, Boardly writes that one back. Otherwise it generates one from Go's zone database, with `STANDARD` and `DAYLIGHT` observances (without RRULE) for the transitions of the year before, the year of and the year after the date that uses it. RFC 5545 allows observances without RRULE, and the target clients accept them. The `TZID` is the IANA name, which every target client resolves.

### Order

VTODO has no standard order. `X-APPLE-SORT-ORDER` is the closest de-facto one, but clients use different scales (indexes, timestamps). Boardly writes `X-APPLE-SORT-ORDER` as the position among siblings, and ignores incoming values, which it doesn't store. New todos from clients go to the end of their siblings. Reordering in a client therefore doesn't reach Boardly. That's accepted: Boardly's order is the reference, and the alternative (mapping arbitrary scales) would make positions jump.

### Moves

UIDs are unique per project owner. A `PUT` of a new resource name whose UID belongs to a todo of the same owner in another collection the user can edit is a move: the todo keeps its ID, gets the new project and resource name, and goes to no section and the end of the top level, unless the body says otherwise. Its subtasks move with it. A later `DELETE` of the old resource answers 404, which clients treat as done. WebDAV `MOVE` of a resource to another collection of the same owner is the same move. A `DELETE` followed by a `PUT` with the same UID simply creates a new todo, because the delete already removed the subtasks. Only the `PUT`-first order keeps the ID. Clients that move by `DELETE` and `PUT` lose nothing visible.

### Structure checks

Parents, depth and cycles are checked on every `PUT`, `MOVE` and `MKCALENDAR` against the rules of the `todos` capability, and broken structure is rejected with `403` and a `DAV:error` body with `<boardly:valid-parent/>` in the namespace `https://boardly.app/ns/` (CalDAV allows server-specific preconditions). As discussed, a parent that doesn't exist yet is rejected too. The real-client test in the tasks checks whether DAVx⁵ ever uploads a child before its parent. If it does, a follow-up change adds pending parents.

### Recurring todos (option c)

A todo whose stored data has `RRULE` or `RDATE` is recurring. Boardly shows it with a "Repeats" icon and blocks done changes from the web app and the API (`409 recurring_todo`), because completing one in Boardly would end the series for the client. Clients still change it as they like, and they compute the next occurrence themselves. The done cascade skips recurring subtasks, so the invariant "a done todo has no open subtasks" gets this one exception.

## Risks / Trade-offs

- [Clients differ in what they send and expect] → A conformance test suite with recorded requests from DAVx⁵, Thunderbird and Apple Reminders (task 10), plus a manual test against each target client before archiving.
- [Large `ical_extra` blobs (inline `ATTACH`)] → `max-resource-size` of 1 MiB per resource, announced on the collection and enforced on `PUT`.
- [Revision counter contention] → One row updated inside the writes' transactions. SQLite serialises writers anyway.
- [Rejected parents may surface as sync errors in some clients] → Documented as a known limitation, with the follow-up described above.
- [Shared projects change scope when shares change] → Collections appear and disappear in the home, and clients pick that up on their next home `PROPFIND`. Todos in a project that left the scope aren't tombstoned, and the whole collection goes away.
- [Basic auth with a token in every request] → TLS is required in production, as for the other app APIs, and tokens can be scoped, expired and revoked.

## Migration Plan

The migration adds the columns with defaults (`uid` = `id`, `dav_name` = `id || '.ics'`, revisions from the counter) and the tombstones table. No data is lost when rolling back, apart from stored calendar data.

## Open Questions

- Does Apple Reminders accept collections whose `supported-calendar-component-set` is VTODO only, with `calendar-color`? Expected yes, verified in the client test.
