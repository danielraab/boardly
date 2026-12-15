# app-tokens Specification

## Purpose
App tokens let external apps such as the Karakeep browser extension and mobile app and the Linkwarden mobile app and browser extension connect to Boardly with a bearer API key. Each token is bound to one app and one folder in the user's favourites tree, and it only sees that folder's subtree; Karakeep tokens also see the notes of a root category, or all notes.

## Requirements

### Requirement: App token properties
An app token SHALL belong to one user and have a name, an app, a root folder (except `memos` tokens), a note scope, a creation date, a last-used date (empty until first use), an optional expiry date and an optional revocation date. The name is 1 to 100 characters after trimming. The app is `karakeep`, `linkwarden` or `memos`; other apps are added by later changes. The root folder is any folder of the user's favourites tree, including the top-level folder; a `memos` token has no root folder, because Memos has no bookmarks. The note scope of a `karakeep` or `memos` token is either the top level (`all`: every note of the user) or a root category (`category`: one category of the user with all its subcategories); a `linkwarden` token has no note access (`none`). A token's secret starts with `bdly_`, is followed by at least 32 random characters, and is never stored in plain text. The first 12 characters of the secret are the token's public prefix, which identifies it in the list.

#### Scenario: Secret format
- **WHEN** a token is created
- **THEN** its secret starts with `bdly_` and its prefix equals the first 12 characters of the secret

#### Scenario: Linkwarden token
- **WHEN** the user creates a token for the app `linkwarden`
- **THEN** the server responds 201 and the token is listed with the app `linkwarden` and the note scope `none`

#### Scenario: Memos token
- **WHEN** the user creates a token for the app `memos` without a root category
- **THEN** the server responds 201 and the token is listed with the app `memos`, no root folder and the note scope `all`

#### Scenario: Existing Karakeep token
- **WHEN** a Karakeep token was created before tokens had a note scope
- **THEN** it has the note scope `all`

### Requirement: App token status
A token's status SHALL be `revoked` when it has a revocation date, else `expired` when its expiry date has been reached, and `active` otherwise. Only active tokens authenticate requests.

#### Scenario: Expiry reached
- **WHEN** a token's expiry date has been reached and it was never revoked
- **THEN** its status is `expired` and requests with it are rejected

#### Scenario: Revoked after expiry
- **WHEN** a token that has expired is affected by a folder delete that revokes tokens
- **THEN** it is not revoked and its status stays `expired`

### Requirement: Create an app token
`POST /api/app-tokens` with `{"name", "app", "rootId", "rootCategoryId", "expiresAt"}` SHALL create a token for the signed-in user and respond 201 with the token and its `secret`. `rootId` is required for `karakeep` and `linkwarden` tokens and SHALL be missing or `null` for `memos` tokens. `rootCategoryId` is the ID of a category of the user for the note scope `category`, or `null` or missing for the top level; it is only accepted for `karakeep` and `memos` tokens. `expiresAt` is an RFC 3339 time in the future or `null` for no expiry. The secret is returned only in this response and can never be read again. Errors respond 400 with `invalid_name` (name empty or too long after trimming), `invalid_app` (unknown app), `invalid_root` (not a folder of the user's tree, or given for a `memos` token), `invalid_root_category` (not a category of the user, or given for a `linkwarden` token) or `invalid_expiry` (not a valid time, or not in the future).

#### Scenario: Create
- **WHEN** the user creates a token named "Phone" for `karakeep` with their folder "Reading" and no expiry
- **THEN** the server responds 201 with the token, status `active`, `expiresAt` `null`, note scope `all` and a `secret`

#### Scenario: Create with a root category
- **WHEN** the user creates a `karakeep` token with their category "Inbox" as `rootCategoryId`
- **THEN** the token has the note scope `category` and `rootCategoryId` the ID of "Inbox"

#### Scenario: Root is a link
- **WHEN** `rootId` is the ID of a link node
- **THEN** the server responds 400 with `invalid_root` and no token is created

#### Scenario: Root of another user
- **WHEN** `rootId` is a folder of another user
- **THEN** the server responds 400 with `invalid_root`

#### Scenario: Root category of another user
- **WHEN** `rootCategoryId` is a category of another user
- **THEN** the server responds 400 with `invalid_root_category` and no token is created

#### Scenario: Root category for Linkwarden
- **WHEN** the user creates a `linkwarden` token with a `rootCategoryId`
- **THEN** the server responds 400 with `invalid_root_category`

#### Scenario: Memos token with a root category
- **WHEN** the user creates a `memos` token with their category "Inbox" as `rootCategoryId`
- **THEN** the token has the note scope `category` and `rootCategoryId` the ID of "Inbox"

#### Scenario: Root folder for Memos
- **WHEN** the user creates a `memos` token with a `rootId`
- **THEN** the server responds 400 with `invalid_root` and no token is created

#### Scenario: Expiry in the past
- **WHEN** `expiresAt` is yesterday
- **THEN** the server responds 400 with `invalid_expiry`

### Requirement: List app tokens
`GET /api/app-tokens` SHALL return all of the signed-in user's tokens, newest first, each with `id`, `name`, `app`, `prefix`, `rootId` (`null` if the root folder was deleted, and always `null` for `memos` tokens), `noteScope` (`all`, `category` or `none`), `rootCategoryId` (the root category's ID for the note scope `category`, `null` if that category was deleted, and `null` for the other scopes), `createdAt`, `lastUsedAt`, `expiresAt`, `revokedAt` and `status`. It SHALL never return secrets or their hashes.

#### Scenario: No secret in the list
- **WHEN** the user lists their tokens after creating one
- **THEN** the token is listed with its prefix and without its secret

#### Scenario: Other users' tokens
- **WHEN** two users each have a token
- **THEN** each user's list only contains their own token

#### Scenario: Deleted root category
- **WHEN** the root category of a token was deleted
- **THEN** the token is listed with `noteScope` `category`, `rootCategoryId` `null` and status `revoked`

### Requirement: Revoke an app token
`POST /api/app-tokens/{id}/revoke` SHALL set the revocation date of an active token of the signed-in user and respond 200 with the token. Revoking is final. A token that isn't active is rejected with 409 and `token_inactive`. An unknown ID or another user's token responds 404 with `not_found`.

#### Scenario: Revoke
- **WHEN** the user revokes their active token "Phone"
- **THEN** its status becomes `revoked` and the next request with its secret is rejected with 401

#### Scenario: Revoke twice
- **WHEN** the user revokes a token that is already revoked
- **THEN** the server responds 409 with `token_inactive` and the revocation date is unchanged

### Requirement: Delete an app token
`DELETE /api/app-tokens/{id}` SHALL delete a revoked or expired token of the signed-in user and respond 204. An active token is rejected with 409 and `token_active`. An unknown ID or another user's token responds 404 with `not_found`.

#### Scenario: Delete active
- **WHEN** the user deletes an active token
- **THEN** the server responds 409 with `token_active` and the token still exists

#### Scenario: Delete revoked
- **WHEN** the user deletes a revoked token
- **THEN** the server responds 204 and the token is no longer listed

### Requirement: Connected apps tab
The "Connected apps" / "Verbundene Apps" tab of the settings page SHALL list the user's tokens with name, app, for Karakeep and Linkwarden tokens the root folder path (or "Deleted folder" / "Gelöschter Ordner"), for Karakeep and Memos tokens the root category path (or "All notes" / "Alle Notizen" for the top level, or "Deleted category" / "Gelöschte Kategorie"), prefix, creation date, last-used date (or "Never used" / "Nie verwendet"), expiry date (or "No expiry" / "Läuft nicht ab") and a status badge "Active" / "Aktiv", "Expired" / "Abgelaufen" or "Revoked" / "Widerrufen". Each token SHALL show the official logo of its app, in its original colors, in front of the token's details. The logo is decorative: the app name stays in the text, and the logo has no text alternative of its own. The logos SHALL be served by Boardly itself, not loaded from a third-party site. Where an app's logo comes in a light and a dark variant, the variant follows the theme mode (see "Images follow the theme mode" in `theming`). Active tokens have an "Edit" / "Bearbeiten" action, which opens the edit dialog, and a "Revoke" / "Widerrufen" action; expired and revoked tokens have a "Delete" / "Löschen" action. Revoke and delete ask for confirmation. With no tokens, the tab explains what connected apps are. A "Connect app" / "App verbinden" action opens the create dialog.

#### Scenario: Empty
- **WHEN** a user without tokens opens the tab
- **THEN** it explains connected apps and shows "Connect app"

#### Scenario: Actions by status
- **WHEN** the list has one active and one revoked token
- **THEN** the active one offers only "Edit" and "Revoke", and the revoked one offers only "Delete"

#### Scenario: Cancel revoke
- **WHEN** the user clicks "Revoke" and cancels the confirmation
- **THEN** the token stays active

#### Scenario: Root category shown
- **WHEN** the list has a Karakeep token with the root category "Inbox" and one with the top level
- **THEN** the first shows the category "Inbox" and the second "All notes", and a Linkwarden token shows no category

#### Scenario: Logo per app
- **WHEN** the list has a Karakeep token and a Linkwarden token
- **THEN** the Karakeep token shows the Karakeep logo and the Linkwarden token shows the Linkwarden logo, and both still show their app name as text

#### Scenario: Memos token in the list
- **WHEN** the list has a Memos token with the root category "Inbox"
- **THEN** it shows the Memos logo, the app name "Memos", the category "Inbox" and no root folder

#### Scenario: Logo in a dark theme
- **WHEN** the theme `black` is active and the list has a Karakeep token
- **THEN** the token shows the dark variant of the Karakeep logo

#### Scenario: Logo without a dark variant
- **WHEN** the theme `black` is active and the list has a Linkwarden token
- **THEN** the token shows the Linkwarden logo, which has only one variant

### Requirement: Create dialog
The create dialog SHALL ask for a name, the app ("Karakeep", preselected, "Linkwarden" or "Memos", with the hint "for apps like MoeMemos" / "für Apps wie MoeMemos"), for Karakeep and Linkwarden the root folder (picked from the favourites tree, folders only, including the top-level folder), for Karakeep and Memos the root category (picked from the user's categories as a tree, or "All notes" / "Alle Notizen", preselected, with a hint that text bookmarks from Karakeep, or new memos from Memos, are saved there as notes) and the expiry: "30 days", "90 days" (default), "1 year", "No expiry" or a custom date. A custom date must be in the future. After creating, the dialog SHALL show the secret once, with a copy button, the server address (also with a copy button) to enter in the app (`<BOARDLY_BASE_URL>/api/karakeep` for Karakeep, `<BOARDLY_BASE_URL>/api/linkwarden` for Linkwarden, `<BOARDLY_BASE_URL>/api/memos` for Memos) and a clearly highlighted warning that the secret won't be shown again. After the dialog is closed, the secret can't be shown again.

#### Scenario: Show secret once
- **WHEN** the user creates a token and closes the dialog
- **THEN** the list shows the new token, and neither the list nor reopening anything shows its secret

#### Scenario: Copy
- **WHEN** the user clicks the copy button in the secret view
- **THEN** the secret is copied to the clipboard and the button shows a check mark, which turns back into the copy icon after 3 seconds

#### Scenario: Default expiry
- **WHEN** the user opens the create dialog
- **THEN** "90 days" is selected as the expiry

#### Scenario: Server address for Linkwarden
- **WHEN** the user creates a token for "Linkwarden"
- **THEN** the dialog shows the server address `<BOARDLY_BASE_URL>/api/linkwarden`

#### Scenario: Memos without a folder
- **WHEN** the user switches the app to "Memos"
- **THEN** the root folder is no longer shown and the root category is, the token is created without `rootId`, and after creating the dialog shows the server address `<BOARDLY_BASE_URL>/api/memos`

#### Scenario: Root category only for Karakeep
- **WHEN** the user switches the app to "Linkwarden"
- **THEN** the root category is no longer shown, the root folder is, and the token is created without `rootCategoryId`

### Requirement: Karakeep tRPC transport
The Karakeep browser extension and mobile app talk tRPC (version 11, `httpBatchLink`, `superjson` transformer) to `<server address>/api/trpc`. Boardly SHALL answer these calls at `/api/karakeep/api/trpc/<procedures>?batch=1`, where `<procedures>` is a comma-separated list of procedure names such as `apiKeys.validate`. Queries are sent with `GET` and their inputs in the `input` query parameter; mutations are sent with `POST` and their inputs in the JSON body. In both cases the inputs are a JSON object keyed by the call's index (`"0"`, `"1"`, …), each value a superjson envelope `{"json": <value>, "meta"?: …}`; a missing key means no input. Dates in an input arrive as ISO 8601 strings in `json`, and Boardly SHALL accept them as such; `meta` is not needed to read an input. The response SHALL be a JSON array with one entry per procedure, in the request's order: `{"result": {"data": {"json": <output>}}}` on success, or `{"error": {"json": {"message", "code", "data": {"code", "httpStatus", "path"}}}}` on failure, where `code` is the JSON-RPC number of the tRPC error code (for example `-32001` for `UNAUTHORIZED`, `-32004` for `NOT_FOUND`). When an output contains dates or maps, the result SHALL also carry superjson's `meta` (`{"json": …, "meta": {"values": {<path>: ["Date"] | ["map"]}}}`), with dates as ISO 8601 strings and maps as arrays of `[key, value]` pairs in `json`, so the clients get real `Date` and `Map` values. The HTTP status SHALL be the common status of all entries, or 207 when they differ. Only the procedures named in this and later changes are implemented; any other procedure answers with a `NOT_FOUND` error entry. A query sent with `POST`, or a mutation sent with `GET`, answers with a `METHOD_NOT_SUPPORTED` error entry. A request without `batch=1`, or whose `input` isn't valid JSON, answers 400 with a single `BAD_REQUEST` error entry.

#### Scenario: Batched call
- **WHEN** a client sends `GET /api/karakeep/api/trpc/users.whoami,config.clientConfig?batch=1&input={}` with a valid token
- **THEN** the server responds 200 with an array of two `result` entries, the user first and the configuration second

#### Scenario: Unknown procedure
- **WHEN** a client calls `bookmarks.summarizeBookmark`
- **THEN** its entry is an error with `data.code` `NOT_FOUND`, `code` `-32004` and `data.path` `bookmarks.summarizeBookmark`

#### Scenario: Mixed results
- **WHEN** one call of a batch succeeds and another fails with `NOT_FOUND`
- **THEN** the server responds 207 and each entry carries its own result or error

#### Scenario: Date in an output
- **WHEN** a client calls `bookmarks.getBookmark` for a link created on 1 March 2026 at 12:00 UTC
- **THEN** the result's `json.createdAt` is `"2026-03-01T12:00:00.000Z"` and `meta.values` maps `createdAt` to `["Date"]`

### Requirement: Bearer authentication for app endpoints
Requests to `/api/karakeep/`, `/api/linkwarden/` and `/api/memos/` SHALL be authenticated only by the header `Authorization: Bearer <secret>`. The session cookie SHALL NOT authenticate these requests and is ignored. The cross-site request check of the web app's API does not apply to these paths. Procedures and endpoints marked as public in this spec or in the app's spec work without a token; every other procedure or endpoint requires an active token for the app of its path: `karakeep` under `/api/karakeep/`, `linkwarden` under `/api/linkwarden/`, `memos` under `/api/memos/`. A missing, malformed, unknown, revoked or expired token, or a token for another app, SHALL fail such a procedure with an `UNAUTHORIZED` error entry (HTTP status 401), such a Linkwarden endpoint with 401 and `{"response": "You must be logged in."}`, and such a Memos endpoint with 401 and the Memos error `{"code": 16, "message": "Unauthenticated.", "details": []}`, with the same message in every case. A request authenticated by a token records the token's last use, at most once per minute.

#### Scenario: Valid token
- **WHEN** a client calls `users.whoami` with an active Karakeep token
- **THEN** the call succeeds

#### Scenario: Cookie only
- **WHEN** a signed-in browser calls `users.whoami` with its session cookie and no `Authorization` header
- **THEN** the call fails with `UNAUTHORIZED` and HTTP status 401

#### Scenario: Revoked token
- **WHEN** a client calls `users.whoami` with a revoked token
- **THEN** the call fails with the same error entry as for an unknown token

#### Scenario: Public procedure without a token
- **WHEN** a client calls `config.clientConfig` without an `Authorization` header
- **THEN** the call succeeds

#### Scenario: Last used
- **WHEN** a client makes its first request with a new token
- **THEN** the token's last-used date in the list is set to about that time

#### Scenario: Linkwarden endpoint with a Linkwarden token
- **WHEN** the Linkwarden app calls `GET /api/linkwarden/api/v1/users/me` with an active Linkwarden token
- **THEN** the call succeeds

#### Scenario: Memos endpoint with a Karakeep token
- **WHEN** MoeMemos calls `GET /api/memos/api/v1/auth/me` with an active Karakeep token
- **THEN** the server responds 401 with the Memos error code `16`

#### Scenario: Token for another app
- **WHEN** a client calls `GET /api/linkwarden/api/v1/users/me` with an active Karakeep token
- **THEN** the server responds 401 with `{"response": "You must be logged in."}`

### Requirement: CORS for app endpoints
Responses on `/api/karakeep/`, `/api/linkwarden/` and `/api/memos/` SHALL allow cross-origin requests from any origin, including browser-extension origins, without credentials: `Access-Control-Allow-Origin: *`. Preflight `OPTIONS` requests SHALL be answered with 204 before authentication, with the allowed methods `GET, POST, PUT, PATCH, DELETE` and the request headers the preflight asks for (`Access-Control-Request-Headers`), because the extensions can add user-configured headers. The web app's other `/api/` endpoints are unchanged.

#### Scenario: Preflight from an extension
- **WHEN** a request `OPTIONS /api/karakeep/api/trpc/users.whoami?batch=1` arrives with `Origin: chrome-extension://abc` and `Access-Control-Request-Headers: authorization,content-type`
- **THEN** the server responds 204 with `Access-Control-Allow-Origin: *` and allows the headers `authorization,content-type`

#### Scenario: Preflight for an update
- **WHEN** a request `OPTIONS /api/linkwarden/api/v1/links/7` arrives with `Access-Control-Request-Method: PUT`
- **THEN** the server responds 204 and allows the methods `GET, POST, PUT, PATCH, DELETE`

### Requirement: Karakeep login procedures
Boardly SHALL implement the procedures the extension and the mobile app need to log in:

- `apiKeys.validate` (public mutation, input `{"apiKey"}`): succeeds with `{"success": true}` when the API key is an active Karakeep token, and fails with `UNAUTHORIZED` otherwise. A successful call records the token's last use.
- `apiKeys.exchange` (public mutation, email and password login): always fails with `UNAUTHORIZED` and the message "Boardly has no passwords. Log in with an API key from Settings → Connected apps.", because Boardly has no passwords.
- `users.whoami` (query): the token owner's `id`, `name` (the display name, or `null`), `email`, `image` `null` and `localUser` `true`.
- `config.clientConfig` (public query): a fixed configuration that tells the clients that signups and password login are disabled and that AI features, chat, semantic search, payments, video download and Turnstile are not available, with `publicUrl` and `publicApiUrl` built from `BOARDLY_BASE_URL` and `disableNewReleaseCheck` `true`.

#### Scenario: Log in with an API key
- **WHEN** the extension calls `apiKeys.validate` with an active Karakeep token as `apiKey` and without an `Authorization` header
- **THEN** the call succeeds with `{"success": true}`

#### Scenario: Log in with a revoked key
- **WHEN** `apiKeys.validate` is called with a revoked token
- **THEN** the call fails with `UNAUTHORIZED`

#### Scenario: Log in with a password
- **WHEN** a client calls `apiKeys.exchange` with any email and password
- **THEN** the call fails with `UNAUTHORIZED` and the message explains to use an API key

#### Scenario: Who am I
- **WHEN** Ann's client calls `users.whoami`
- **THEN** the result contains Ann's ID, name and email

### Requirement: Karakeep status endpoints
`GET /api/karakeep/api/health` SHALL respond 200 with `{"status": "ok", "message": …}` and `GET /api/karakeep/api/version` SHALL respond 200 with `{"version": "Boardly"}`. Both are public. The mobile app uses them for its connection indicator and its settings page. Any other path under `/api/karakeep/` outside `api/trpc` responds 404 in the API's JSON error format.

#### Scenario: Health
- **WHEN** the mobile app calls `GET /api/karakeep/api/health` without a token
- **THEN** the server responds 200 with `status` `ok`

#### Scenario: Former REST path
- **WHEN** a client calls `GET /api/karakeep/api/v1/users/me`
- **THEN** the server responds 404

### Requirement: Token subtree scope
A request authenticated with an app token SHALL only read and change nodes in the subtree of the token's root folder: the root and everything below it, and notes in the token's note scope: every note of the user for `all`, the notes in the root category and in all its subcategories at every depth for `category`, and none for `none`. A `karakeep` or `memos` token with "Include notes shared with me" (see "Notes shared with the token's owner") also reaches the notes shared with its owner. Nodes and notes outside all this are treated as if they didn't exist. A node can't be created in, moved to, or moved from a folder outside the subtree, and the root folder itself can't be deleted, moved or renamed through the token. Notes created through the token go into the root category, or are uncategorized for `all`. A `memos` token reaches no nodes at all. This applies to every procedure and endpoint under `/api/karakeep/`, `/api/linkwarden/` and `/api/memos/`.

#### Scenario: Node outside the subtree
- **WHEN** a token rooted at "Reading" asks for a link in "Work"
- **THEN** the request is answered as if the link didn't exist

#### Scenario: Whole tree
- **WHEN** a token is rooted at the top-level folder
- **THEN** it can reach every node of the user's tree

#### Scenario: Note outside the root category
- **WHEN** a token with the root category "Inbox" asks for a note in "Work"
- **THEN** the request is answered as if the note didn't exist

#### Scenario: Note in a subcategory
- **WHEN** a token has the root category "Home" and a note is in "Home/Garden"
- **THEN** the token can read and change that note

#### Scenario: Uncategorized notes
- **WHEN** a token has the root category "Inbox" and the user has an uncategorized note
- **THEN** the token can't see that note, while a token with the note scope `all` can

### Requirement: Edit an app token
`PATCH /api/app-tokens/{id}` with `rootId`, `rootCategoryId` and/or `includeShared` SHALL change the root folder of an active `karakeep` or `linkwarden` token, and the note scope and `includeShared` of an active `karakeep` or `memos` token of the signed-in user, and respond 200 with the token. `includeShared` must be a boolean, and is only accepted for `karakeep` and `memos` tokens; otherwise the server responds 400 with `invalid_request`. `rootCategoryId` `null` sets the note scope `all`, and a category ID sets `category`. The same validation as on create applies (`invalid_root`, also for any `rootId` other than `null` on a `memos` token, and `invalid_root_category`). Any other field, including `name`, `app`, `expiresAt` and `secret`, responds 400 with `invalid_request` and changes nothing. A token that isn't active is rejected with 409 and `token_inactive`. An unknown ID or another user's token responds 404 with `not_found`. The token's secret, prefix, dates and status stay the same, and the next request with it uses the new scope.

#### Scenario: Move to another folder
- **WHEN** the user changes the root folder of their active token "Phone" from "Reading" to "Work"
- **THEN** the server responds 200, and the next `bookmarks.getBookmarks` with that token returns the links of "Work"

#### Scenario: Change the root category
- **WHEN** the user changes the root category of a Karakeep token from the top level to "Inbox"
- **THEN** the token has the note scope `category`, and new text bookmarks from the app go into "Inbox"

#### Scenario: Change the category of a Memos token
- **WHEN** the user changes the root category of a Memos token from "Inbox" to the top level
- **THEN** the token has the note scope `all`, and the next memo list with it contains every note of the user

#### Scenario: Revoked token
- **WHEN** the user edits a revoked token
- **THEN** the server responds 409 with `token_inactive`, and the token is unchanged

#### Scenario: Rename
- **WHEN** a client sends `PATCH /api/app-tokens/{id}` with a `name`
- **THEN** the server responds 400 with `invalid_request`, and the token is unchanged

#### Scenario: Include shared notes
- **WHEN** the user sends `PATCH /api/app-tokens/{id}` with `{"includeShared": true}` for an active Memos token
- **THEN** the server responds 200 with `includeShared` `true`, and the next memo list with it also contains the notes shared with the user

### Requirement: Edit dialog
The edit dialog SHALL show the token's name and app as text, and ask, for Karakeep and Linkwarden tokens, for the root folder (picked like in the create dialog, the current one preselected) and, for Karakeep and Memos tokens, for the root category (picked like in the create dialog, the current one preselected). Saving sends only the changed values and closes the dialog; the list then shows the new folder and category. A failed save shows a translated error and keeps the dialog open. All text SHALL be translated (English and German).

#### Scenario: Change the folder
- **WHEN** the user opens "Edit" on the token "Phone", picks the folder "Work" and saves
- **THEN** the dialog closes and the list shows "Work" as the root folder of "Phone"

#### Scenario: Linkwarden token
- **WHEN** the user opens "Edit" on a Linkwarden token
- **THEN** the dialog shows only the root folder choice

#### Scenario: Memos token
- **WHEN** the user opens "Edit" on a Memos token
- **THEN** the dialog shows only the root category choice

### Requirement: Notes shared with the token's owner
A `karakeep` or `memos` token SHALL have the setting `includeShared`, `false` unless it is set. `POST /api/app-tokens` SHALL accept `includeShared` as a boolean for these apps; for a `linkwarden` token, or when it isn't a boolean, the server responds 400 with `invalid_request`. `GET /api/app-tokens` and every token response SHALL contain `includeShared`, always `false` for `linkwarden` tokens and for tokens created before this setting.

With `includeShared`, the token SHALL also reach every note shared with its owner (see the `note-sharing` capability), whatever the token's note scope, with the owner's level on it:
- the note is listed and found with the token owner's own pinned and archived flags as its pinned and archived state; changing that state through the app changes only these flags, at either level;
- changing its title or content needs the level `edit`; otherwise the app's not-found error is returned and nothing changes;
- deleting it returns the app's not-found error and changes nothing, and attaching a file that isn't the note owner's fails as for any unknown attachment;
- new notes are never created among the shared notes.

In the Memos API, such a memo has the `creator` `users/<token owner id>`, because MoeMemos only knows its own user. The create dialog and the edit dialog SHALL show, for Karakeep and Memos tokens, a checkbox "Include notes shared with me" / "Mit mir geteilte Notizen einbeziehen", off by default, with the hint that the app can change them as far as the shares allow. The list of tokens SHALL show "Shared notes included" / "Inkl. geteilter Notizen" for a token with the setting on.

#### Scenario: Off by default
- **WHEN** Ann shared "Groceries" with Bob and Bob's Memos token was created without the setting
- **THEN** MoeMemos doesn't list "Groceries"

#### Scenario: Shared notes in Memos
- **WHEN** Bob turns on "Include notes shared with me" for that token
- **THEN** MoeMemos lists "Groceries" with Bob's own pinned state

#### Scenario: Read level in the app
- **WHEN** Bob has the level `read` on "Groceries" and changes its content in MoeMemos
- **THEN** the server responds 404 with code `5`, and the note is unchanged

#### Scenario: Pin in the app
- **WHEN** Bob pins "Groceries" in MoeMemos
- **THEN** it is pinned for Bob, and Ann's note keeps its version

#### Scenario: Delete in the app
- **WHEN** Bob deletes the memo "Groceries" with the level `edit`
- **THEN** the server responds 404 with code `5`, and the note still exists

#### Scenario: Karakeep favourite
- **WHEN** Bob's Karakeep token has the setting on and the app sets `favourited: true` on the text bookmark "Groceries"
- **THEN** "Groceries" is pinned for Bob only

#### Scenario: Linkwarden
- **WHEN** a client creates a `linkwarden` token with `includeShared` `true`
- **THEN** the server responds 400 with `invalid_request`

### Requirement: Notes shared through categories in apps
With "Include notes shared with me", a `karakeep` or `memos` token SHALL also reach the notes in categories shared with its owner, with the owner's level on each note and their own pinned and archived flags, as for notes shared on their own (see "Notes shared with the token's owner"). Through a token, such notes can't be deleted, and new notes are never created in a shared category. The root category of a token SHALL be one of the user's own categories; the ID of a category shared with them responds 400 with `invalid_root_category`.

#### Scenario: Notes of a shared category
- **WHEN** Ann shared "Errands" with Bob, and Bob's Memos token has "Include notes shared with me"
- **THEN** MoeMemos lists the notes of "Errands" with Bob's own pinned state

#### Scenario: Delete through the app
- **WHEN** Bob has the level `edit` on "Errands" and deletes the memo "Groceries" in MoeMemos
- **THEN** the server responds 404 with code `5`, and the note still exists

#### Scenario: Shared category as root
- **WHEN** Bob creates a Karakeep token with `rootCategoryId` of Ann's shared "Errands"
- **THEN** the server responds 400 with `invalid_root_category`

### Requirement: CalDAV app tokens
The app of a token SHALL also be `caldav`. A `caldav` token has no root folder. It has a note scope (`none`, `all` or `category`, `none` unless it is set; see "CalDAV token note scope") and a project scope: either all of the user's projects (`rootProjectId` `null`) or one of the user's own projects with all its subprojects at every depth (`rootProjectId`), and `includeShared`, `false` unless it is set. `POST /api/app-tokens` SHALL accept `rootProjectId` (optional) and `includeShared` for `caldav` tokens. A `rootProjectId` that isn't one of the user's own projects, or that is given for another app, responds 400 with `invalid_root_project`. For `caldav` tokens, `POST` and `PATCH` SHALL also accept `noteScope` (`none`, `all` or `category`) and, for `category`, `rootCategoryId`. Another `noteScope` value, or `noteScope` for another app, responds 400 with `invalid_request`; the scope `category` without a category of the user responds 400 with `invalid_root_category`. A `rootId` for a `caldav` token responds 400 with `invalid_root`. `PATCH /api/app-tokens/{id}` SHALL accept `rootProjectId` and `includeShared` for active `caldav` tokens, with the same validation. `GET /api/app-tokens` and every token response SHALL contain `rootProjectId`: the root project's ID, `null` for the scope "all projects" or when the root project was deleted, and always `null` for other apps. Deleting a project SHALL revoke the active `caldav` tokens whose root project it is or was below.

#### Scenario: Token for all projects
- **WHEN** Ann creates a `caldav` token named "Phone" without `rootProjectId`
- **THEN** the server responds 201 with the app `caldav`, `rootProjectId` `null`, `rootId` `null`, note scope `none` and a secret

#### Scenario: Token with notes
- **WHEN** Ann creates a `caldav` token with `noteScope` `category` and her category "Home" as `rootCategoryId`
- **THEN** the token is listed with the note scope `category` and `rootCategoryId` the ID of "Home"

#### Scenario: Root category deleted
- **WHEN** Ann deletes "Home", the root category of her active `caldav` token
- **THEN** the token is listed with `rootCategoryId` `null` and status `revoked`, as for other tokens with a root category

#### Scenario: Shared project as root
- **WHEN** Bob creates a `caldav` token with the `rootProjectId` of Ann's project "Home", which she shared with him
- **THEN** the server responds 400 with `invalid_root_project`

#### Scenario: Root project deleted
- **WHEN** Ann deletes "Home", the root project of her active `caldav` token
- **THEN** the token is listed with `rootProjectId` `null` and status `revoked`

### Requirement: CalDAV token project scope
A request authenticated with a `caldav` token SHALL only reach the projects in its project scope: every project of the user, or the root project and its subprojects, and, with `includeShared`, every project shared with the user and its subprojects, with the user's level on them. Projects outside the scope, and their todos, are treated as if they didn't exist. A `caldav` token reaches no favourites, and notes only as "CalDAV token note scope" describes. `karakeep`, `linkwarden` and `memos` tokens reach no todos.

#### Scenario: Project outside the root
- **WHEN** Ann's token has the root project "Home" and a client requests the collection of "Work"
- **THEN** the server responds 404

#### Scenario: Shared projects off
- **WHEN** Ann shared "Home" with Bob and Bob's token has `includeShared` `false`
- **THEN** Bob's calendar home doesn't list "Home"

### Requirement: Basic authentication for CalDAV
Requests to `/dav/` and `/.well-known/caldav` SHALL be authenticated by `Authorization: Basic` with any username and the secret of an active `caldav` token as the password, or by `Authorization: Bearer <secret>`. The session cookie SHALL NOT authenticate these requests, and the cross-site request check of the web app's API doesn't apply to them. A missing, malformed, unknown, revoked or expired token, or a token for another app, SHALL be answered with 401 and `WWW-Authenticate: Basic realm="Boardly", charset="UTF-8"`, the same in every case. A request authenticated by a token records the token's last use, at most once per minute.

#### Scenario: Basic credentials
- **WHEN** DAVx⁵ sends `PROPFIND /dav/` with the username `ann@example.org` and a `caldav` token as the password
- **THEN** the request succeeds

#### Scenario: Memos token
- **WHEN** a client sends a `caldav` request with an active Memos token as the password
- **THEN** the server responds 401 with the `WWW-Authenticate` header

### Requirement: CalDAV in the connected apps settings
The create dialog SHALL offer the app "CalDAV" with the hint "for task and note apps like Tasks.org, jtx Board, Thunderbird or Apple Reminders" / "für Aufgaben- und Notiz-Apps wie Tasks.org, jtx Board, Thunderbird oder Apple Erinnerungen". For it, the dialog SHALL show, instead of the root folder and the root category, the root project (picked from the user's own projects as a tree, or "All projects" / "Alle Projekte", preselected) and a checkbox "Include projects shared with me" / "Mit mir geteilte Projekte einbeziehen", off by default. After creating, the dialog SHALL show the server address `<BOARDLY_BASE_URL>/dav/` and the username to enter (the user's email address, with a hint that any username works), each with a copy button, besides the secret. Below the project scope, the dialog SHALL show the note scope "Notes" / "Notizen": "No notes" / "Keine Notizen" (preselected), "All notes" / "Alle Notizen", or one of the user's own categories picked as a tree. The checkbox for shared projects SHALL read "Include projects and notes shared with me" / "Mit mir geteilte Projekte und Notizen einbeziehen". The edit dialog SHALL offer the same project scope, note scope and checkbox for active `caldav` tokens. In the list of tokens, a `caldav` token SHALL show a generic calendar icon in place of an app logo, the app name "CalDAV", its root project's path, "All projects" / "Alle Projekte", or "Deleted project" / "Gelöschtes Projekt", its note scope ("No notes" / "Keine Notizen", "All notes" / "Alle Notizen", the root category's path, or "Deleted category" / "Gelöschte Kategorie"), and "Shared items included" / "Inkl. geteilter Inhalte" when `includeShared` is on.

#### Scenario: Create a CalDAV token
- **WHEN** Ann switches the app to "CalDAV" in the create dialog
- **THEN** the root folder and root category are no longer shown, the root project and the shared projects checkbox are, and after creating, the dialog shows `<BOARDLY_BASE_URL>/dav/` and her email address

#### Scenario: CalDAV token in the list
- **WHEN** Ann has a `caldav` token for "Home" with shared projects included
- **THEN** the list shows the calendar icon, "CalDAV", "Home", "No notes" and "Shared items included"

#### Scenario: Note scope in the create dialog
- **WHEN** Ann picks "CalDAV" in the create dialog
- **THEN** the note scope "No notes" is preselected, and she can pick "All notes" or one of her categories

### Requirement: CalDAV token note scope
A request authenticated with a `caldav` token SHALL reach no notes with the note scope `none`. With `all` it reaches every note and category of the user, and with `category` the root category with its subcategories and their notes. With `includeShared`, it also reaches the categories and notes shared with the user, with the user's level on them. Notes and categories outside the scope are treated as if they didn't exist.

#### Scenario: Existing CalDAV token
- **WHEN** Ann created a `caldav` token before tokens had a note scope for CalDAV
- **THEN** the token has the note scope `none`, and her calendar home lists no note collections

#### Scenario: Category outside the root
- **WHEN** Ann's token has the root category "Home" and a client requests the collection of her category "Work"
- **THEN** the server responds 404

#### Scenario: Shared notes need includeShared
- **WHEN** Ann shared the category "Errands" with Bob, and Bob's token has the note scope `all` without `includeShared`
- **THEN** Bob's calendar home doesn't list "Errands (Ann)"
