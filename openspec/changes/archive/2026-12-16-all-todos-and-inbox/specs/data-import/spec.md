## MODIFIED Requirements

### Requirement: Import endpoint
`POST /api/import` SHALL import a Boardly export (see the `data-export` capability) into the signed-in user's account. The request body is the file itself, sent as `application/octet-stream`: the export document as JSON, or the export archive as ZIP, told apart by the content of the body. The query parameters are:

- `parts`: the parts to import, comma-separated, each one of `favourites`, `dashboards`, `notes`, `todos`, `media` and `feeds`, at least one,
- `folderId`: the ID of the import folder, required when `parts` contains `favourites`,
- `categoryId`: the ID of the import category, optional, used only when `parts` contains `notes`. Missing or empty means the top level,
- `skipDuplicates`: `true` or `false`, optional. Missing means `true`.

The file SHALL be at most 10 MB, and a larger body fails with `413` and code `file_too_large`. A missing or empty `parts`, an unknown part, a `skipDuplicates` other than `true` or `false`, or an empty body fails with `400` and code `invalid_request`. A body that isn't JSON or ZIP, a ZIP without `boardly.json`, or a document whose `format` isn't `"boardly"` or whose `version` isn't `1`, `2`, `3`, `4`, `5` or `6`, fails with `400` and code `invalid_import_file`. A `folderId` that isn't a folder of the user fails with `400` and code `invalid_folder`, and a `categoryId` that isn't a category of the user with `400` and code `invalid_category`. Form posts are rejected with `403` like for every API endpoint. The endpoint requires a signed-in user, and app tokens can't use it.

#### Scenario: Import a JSON export
- **WHEN** a signed-in user posts a Boardly JSON export with `parts` `favourites,dashboards,notes,media` and the ID of their root folder
- **THEN** the response is `200` with the import report, and the favourites, dashboards, notes and media sources of the file are added to the account

#### Scenario: Import a ZIP export
- **WHEN** the user posts a Boardly ZIP export with `parts` `notes`
- **THEN** the notes are added with their attachments from the archive

#### Scenario: Unknown version
- **WHEN** the user posts a document with `format` `"boardly"` and `version` `7`
- **THEN** the response is `400` with code `invalid_import_file`, and nothing is imported

#### Scenario: Export of the earlier version
- **WHEN** the user posts a document with `format` `"boardly"` and `version` `1`, which has no `feeds`
- **THEN** the response is `200`, and no feed is imported

#### Scenario: Not a Boardly export
- **WHEN** the user posts a Karakeep JSON export to `/api/import`
- **THEN** the response is `400` with code `invalid_import_file`

#### Scenario: Unknown part
- **WHEN** the user posts a file with `parts` `favourites,passkeys`
- **THEN** the response is `400` with code `invalid_request`

#### Scenario: Favourites without folder
- **WHEN** the user posts a file with `parts` `favourites` and no `folderId`
- **THEN** the response is `400` with code `invalid_folder`

#### Scenario: Too large
- **WHEN** the user posts a ZIP of 11 MB
- **THEN** the response is `413` with code `file_too_large`, and nothing is imported

#### Scenario: Signed out
- **WHEN** a visitor without a session posts to the endpoint
- **THEN** the response is `401`

#### Scenario: Export of version 2
- **WHEN** the user posts a document with `format` `"boardly"` and `version` `2`, whose feed items have no `listen`
- **THEN** the response is `200`, and no listen record is created

### Requirement: Profile defaults
When the user has no default folder for new links and the file's default folder was imported or matched, the default folder SHALL be set to it. When the user has no default category for new notes and the file's default category was imported or matched, the default category SHALL be set to it. When the user has no inbox and the file's inbox project was imported, the inbox SHALL be set to the imported project. The display name and the slug of the user SHALL NOT be changed.

#### Scenario: Default category set
- **WHEN** a new user without a default category imports an export whose default category is "Inbox"
- **THEN** their default category is the imported "Inbox"

#### Scenario: Existing default kept
- **WHEN** Ann has a default folder and imports an export with another default folder
- **THEN** her default folder doesn't change

#### Scenario: Inbox set
- **WHEN** a new user without an inbox imports an export whose inbox is "Errands" with `parts` `todos`
- **THEN** their inbox is the imported "Errands"

#### Scenario: Existing inbox kept
- **WHEN** Ann's inbox is "Errands" and she imports an export with another inbox
- **THEN** her inbox is still "Errands"

#### Scenario: Inbox without todos
- **WHEN** a user imports an export with an inbox with `parts` `notes`
- **THEN** their inbox doesn't change
