## MODIFIED Requirements

### Requirement: Import endpoint
`POST /api/import` SHALL import a Boardly export (see the `data-export` capability) into the signed-in user's account. The request body is the file itself, sent as `application/octet-stream`: the export document as JSON, or the export archive as ZIP, told apart by the content of the body. The query parameters are:

- `parts`: the parts to import, comma-separated, each one of `favourites`, `dashboards`, `notes`, `todos`, `media` and `feeds`, at least one,
- `folderId`: the ID of the import folder, required when `parts` contains `favourites`,
- `categoryId`: the ID of the import category, optional, used only when `parts` contains `notes`. Missing or empty means the top level,
- `skipDuplicates`: `true` or `false`, optional. Missing means `true`.

The file SHALL be at most 10 MB, and a larger body fails with `413` and code `file_too_large`. A missing or empty `parts`, an unknown part, a `skipDuplicates` other than `true` or `false`, or an empty body fails with `400` and code `invalid_request`. A body that isn't JSON or ZIP, a ZIP without `boardly.json`, or a document whose `format` isn't `"boardly"` or whose `version` isn't `1`, `2`, `3`, `4` or `5`, fails with `400` and code `invalid_import_file`. A `folderId` that isn't a folder of the user fails with `400` and code `invalid_folder`, and a `categoryId` that isn't a category of the user with `400` and code `invalid_category`. Form posts are rejected with `403` like for every API endpoint. The endpoint requires a signed-in user, and app tokens can't use it.

#### Scenario: Import a JSON export
- **WHEN** a signed-in user posts a Boardly JSON export with `parts` `favourites,dashboards,notes,media` and the ID of their root folder
- **THEN** the response is `200` with the import report, and the favourites, dashboards, notes and media sources of the file are added to the account

#### Scenario: Import a ZIP export
- **WHEN** the user posts a Boardly ZIP export with `parts` `notes`
- **THEN** the notes are added with their attachments from the archive

#### Scenario: Unknown version
- **WHEN** the user posts a document with `format` `"boardly"` and `version` `6`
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


### Requirement: Import parts
Only the parts in `parts` SHALL be imported:

- `favourites`: the favourites tree below its root, and the tags of the file, including unused ones, matched by name to the user's tags,
- `dashboards`: the dashboards with their widgets,
- `notes`: the note categories, the notes, and the attachments the notes use,
- `todos`: the todo projects with their sections and todos,
- `media`: the media sources,
- `feeds`: the feed subscriptions, and the feed items with flags or a listen record.

An image of the file SHALL be imported only when an imported link uses it as preview, or an imported category, note, media source, feed subscription or widget uses it as icon or image. An attachment SHALL be imported only when an imported note uses it. An image or attachment whose ID is already one of the user's own images or attachments SHALL NOT be imported again: the existing one is used, so importing an export into the account it came from doesn't copy its files.

#### Scenario: Dashboards only
- **WHEN** Ann imports an export with `parts` `dashboards`
- **THEN** the dashboards are added, and no favourites, tags, notes, categories, todo projects, todos, media sources or attachments are added

#### Scenario: Own files reused
- **WHEN** Ann imports her own ZIP export with `parts` `notes`, and her note "Plan" with the attachment "invoice.pdf" still exists
- **THEN** no attachment is added, and "Plan" is skipped as a duplicate

#### Scenario: Only used images
- **WHEN** an export with an uploaded note icon and a link preview image is imported with `parts` `favourites`
- **THEN** the link preview image is imported and the note icon is not


### Requirement: Data import report
A successful import SHALL return a report with, for each imported part:

- `favourites`: the bookmark import's counts of links, folders, duplicates, invalid URLs and shortened descriptions, and the number of created tags,
- `dashboards`: the number of added dashboards and of skipped widgets,
- `notes`: the number of imported notes and created categories, and of duplicate notes,
- `todos`: the number of added projects, sections and todos,
- `media`: the number of added media sources, of duplicates and of invalid ones,
- `feeds`: the number of added subscriptions, of duplicates and of invalid ones, and the number of restored and of skipped items with flags or a listen record,

and `files`: the number of imported images, attachments and offline copy parts, and of skipped files. A part that wasn't imported is `null`.

#### Scenario: Report of a full import
- **WHEN** an export with 10 links, 2 dashboards, 5 notes and 3 stations, one of them already saved, is imported with all parts
- **THEN** the report has 10 links, 2 dashboards, 5 notes, 2 media sources and 1 duplicate media source

#### Scenario: Offline copy files counted
- **WHEN** a ZIP export with one link whose offline copy has an article and a screenshot is imported with `favourites`
- **THEN** the report's `files` counts 2 imported files


### Requirement: Boardly format in the import form
When the format "Boardly export (JSON or ZIP)" / "Boardly-Export (JSON oder ZIP)" is chosen in the import form, the form SHALL show a checkbox for each part, all checked at first: "Favourites" / "Favoriten", "Dashboards" / "Dashboards", "Notes" / "Notizen", "Todos" / "Todos", "Media sources" / "Medienquellen" and "Feeds" / "Feeds". The import folder is shown only while "Favourites" is checked, and the import category only while "Notes" is checked, with a hint that notes without a category go into it. The "Import" button is disabled while no part is checked, and while "Favourites" is checked without an import folder. The import is sent to `/api/import` with the checked parts. After a successful import, the section SHALL show the report, and favourites, tags, dashboards, notes, categories, todo projects, media sources and feeds are reloaded wherever they are shown. A `413` SHALL show that the file can have at most 10 MB, with the hint "Export without files to get a smaller JSON file." / "Exportiere ohne Dateien, um eine kleinere JSON-Datei zu erhalten."

#### Scenario: Parts checked at first
- **WHEN** the user chooses the format "Boardly export (JSON or ZIP)"
- **THEN** all six part checkboxes are checked, and the import folder and the import category are shown

#### Scenario: No folder without favourites
- **WHEN** the user unchecks "Favourites"
- **THEN** the import folder isn't shown, the button is enabled without a folder, and `parts` doesn't contain `favourites`

#### Scenario: No part
- **WHEN** the user unchecks all six parts
- **THEN** the "Import" button is disabled

#### Scenario: Too large
- **WHEN** the import fails with `413`
- **THEN** the section shows that the file can have at most 10 MB and the hint to export without files


## ADDED Requirements

### Requirement: Imported todos
With `todos`, the todo projects of the file SHALL be added with their tree below the user's top-level projects, after the existing ones, with their sections and todos. Projects are always added as new projects, also when the user already has one with the same title, and todos are never skipped as duplicates. Each project keeps its title, colour and order, each section its title and order, and each todo its title, description, priority, due date, done flag, completion time, section, parent, order, and creation and change time. Every imported todo starts with version 1. A todo whose parent or section isn't in the file is imported at the top level of its project or in no section. A project that would be deeper than 3 levels, or a todo that would be deeper than 5 levels, is imported at the deepest allowed level instead. A description the server would reject is imported as no description, and a due date it would reject as no due date. Widgets of imported dashboards that refer to an imported project refer to the new project, as described in "References between imported items".

#### Scenario: Project tree kept
- **WHEN** an export has the project "Home" with the subproject "Garden", whose section "Spring" holds "Mow lawn" with the subtask "Buy fuel", and is imported with `parts` `todos`
- **THEN** "Home/Garden" exists after Ann's other top-level projects, with the section "Spring", "Mow lawn" in it, and "Buy fuel" as its subtask

#### Scenario: Imported twice
- **WHEN** Ann imports the same export with `parts` `todos` twice
- **THEN** she has two projects "Home", each with its own todos

#### Scenario: Done todo kept
- **WHEN** an export has a done todo completed on 2026-12-01
- **THEN** the imported todo is done with that completion time

#### Scenario: Export of version 4
- **WHEN** the user imports a version 4 document, which has no `todoProjects`, with `parts` `todos,notes`
- **THEN** the response is `200`, the notes are imported and no project is added
