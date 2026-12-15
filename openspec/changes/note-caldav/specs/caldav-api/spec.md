## MODIFIED Requirements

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

### Requirement: Creating projects from a client
`MKCALENDAR` on `/dav/calendars/<userId>/<name>/` SHALL create a project of the user: at the top level for a token with the scope `all`, or as the last subproject of the token's root project. Its title is the `displayname` from the request body, or `<name>`, and its colour is the note colour closest to a given `calendar-color`. A `supported-calendar-component-set` with `VJOURNAL` and without `VTODO` SHALL create a category instead (see "Creating categories from a client" in the `caldav-notes` capability). A `supported-calendar-component-set` with neither SHALL be rejected with 403 and `CALDAV:supported-calendar-component`. A title the project rules reject, or a depth beyond the limit, SHALL be rejected with 403 and `CALDAV:valid-calendar-data`. The new collection is at `/dav/calendars/<userId>/<projectId>/`, and the response carries that address in `Location`.

#### Scenario: New list in Tasks.org
- **WHEN** Ann creates the list "Errands" in Tasks.org with an `all` token
- **THEN** a top-level project "Errands" exists in Boardly, and the client finds it in the calendar home

#### Scenario: Events calendar
- **WHEN** a client sends `MKCALENDAR` with a component set of only `VEVENT`
- **THEN** the server responds 403 with `CALDAV:supported-calendar-component`, and no project is created
