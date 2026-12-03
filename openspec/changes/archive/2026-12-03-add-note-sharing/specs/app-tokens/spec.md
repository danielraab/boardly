# Spec Delta

## ADDED Requirements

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

## MODIFIED Requirements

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
