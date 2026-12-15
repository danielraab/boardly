## ADDED Requirements

### Requirement: CalDAV outside the documents
The CalDAV endpoint (see the `caldav-api` capability) SHALL NOT be described in an OpenAPI document, because WebDAV methods and XML bodies don't fit OpenAPI. The Boardly document's description SHALL say that todos are also served over CalDAV at `/dav/`, with a link to RFC 4791 and the note that a `caldav` app token is needed.

#### Scenario: CalDAV mentioned
- **WHEN** someone reads the description of the Boardly document
- **THEN** it says that todos are served over CalDAV at `/dav/` and links to RFC 4791

## MODIFIED Requirements

### Requirement: Documents match the routes
Every route the server registers SHALL appear in its document, and every operation in a document SHALL be a registered route. A route is a method and a path pattern. Its document is chosen by the route's prefix, and the prefix is removed before comparing. Routes without a method (the 404 catch-alls), the `HEAD` requests that `GET` routes answer, the CORS preflight of the app APIs, and the CalDAV routes under `/dav/` and `/.well-known/caldav` (see "CalDAV outside the documents") are not compared. Karakeep's tRPC prefix is compared with `/api/trpc/{procedure}`, and that path's `procedure` enum SHALL equal the set of implemented procedures. Some paths are handled inside another route, such as Memos' `users/{id}:getStats` inside `users/{id}`. Such a path SHALL appear in the document as its own path, and the test maps it to the route that handles it. A Go test SHALL check all of this and name each mismatch.

#### Scenario: Undocumented route
- **WHEN** a developer registers `GET /api/widgets/{id}` without adding it to the Boardly document
- **THEN** the test fails and names `get /widgets/{id}` as missing from the Boardly document

#### Scenario: Stale document
- **WHEN** a route is removed but the Boardly document still lists it
- **THEN** the test fails and names the operation as not registered

#### Scenario: New tRPC procedure
- **WHEN** a developer adds a Karakeep tRPC procedure without adding it to the `procedure` enum
- **THEN** the test fails and names the procedure
