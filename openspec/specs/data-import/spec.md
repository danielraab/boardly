# data-import Specification

## Purpose
Lets a signed-in user import a Boardly export, as a JSON file or a ZIP archive with files, into their account: chosen parts of it are added with new IDs, references between the imported items are kept, and nothing that exists is changed or deleted.

## Requirements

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

### Requirement: Imports only add
An import SHALL only add data to the account. It SHALL NOT change or delete existing favourites, tags, dashboards, notes, categories, media sources, feed subscriptions, feed items, images or attachments, except that tags are attached to imported links and that the default folder and default note category may be set (see "Profile defaults"). Every imported item SHALL get a new ID, whatever its ID in the file. The import is all or nothing: when it fails, no data is added.

#### Scenario: Restore into an empty account
- **WHEN** a new user imports the export of their old account with all parts into their root folder and the top-level category
- **THEN** their account has the favourites, dashboards, notes and media sources of the export

#### Scenario: Import the own export again
- **WHEN** Ann imports her own export with all parts and `skipDuplicates` `true`
- **THEN** no link and no note is added, every dashboard is added once more with a new slug, no media source is added, and nothing that existed is changed

#### Scenario: Failure adds nothing
- **WHEN** an import fails with an error from the database after some notes were written
- **THEN** the response is an error, and the account has none of the file's data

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

### Requirement: References between imported items
Every reference in an imported item to another item of the file SHALL point to that item's new ID when that item was imported in the same import, or was matched to an existing item of the user: a reused folder or category, a skipped duplicate link or note, a matched tag, a feed subscription the user already has. This applies to the parent of folders and categories, the category of notes, the attachments in a note's content, the preview image of links, the icons of categories, notes, media sources and feed subscriptions, and every ID in a widget's configuration. Any other ID in a widget's configuration SHALL be kept as it is in the file. An icon whose image is not imported SHALL be removed. An attachment in a note's content that is not imported SHALL be removed from the content.

#### Scenario: Widget follows its folder
- **WHEN** an export has a link list widget showing the folder "Dev" and is imported with `parts` `favourites,dashboards`
- **THEN** the imported widget shows the imported folder "Dev"

#### Scenario: Reused folder
- **WHEN** Ann already has the folder "Dev" in the import folder and imports an export with "Dev" and a widget showing it
- **THEN** no second "Dev" is created, and the imported widget shows her existing "Dev"

#### Scenario: Reference kept for an item not imported
- **WHEN** Ann imports her own export with `parts` `dashboards`, and a widget shows her folder "Dev"
- **THEN** the imported widget still shows her existing folder "Dev"

#### Scenario: Reference to an item that doesn't exist
- **WHEN** a new user imports an export with `parts` `dashboards`, and a widget shows a folder of the old account
- **THEN** the widget is imported and shows that its folder doesn't exist, as for a deleted folder

#### Scenario: Widget follows its feed
- **WHEN** an export has a feed widget showing a feed and is imported with `parts` `feeds,dashboards`
- **THEN** the imported widget shows the imported subscription of that feed

#### Scenario: Icon without image
- **WHEN** a JSON export without files has a note whose icon is an uploaded image, and it is imported with `parts` `notes`
- **THEN** the note is imported without an icon

#### Scenario: Attachment without file
- **WHEN** a JSON export without files has a note with the attachment "invoice.pdf", and it is imported
- **THEN** the note is imported without that attachment in its content

### Requirement: Imported favourites
With `favourites`, the tree below the file's root SHALL be imported into the import folder following the bookmark import's rules for the folder structure, imported links, import order and duplicate URLs (see the `bookmark-import` capability). Each link keeps its URL, title, description, tags, creation time and, when the image is imported, its preview image. Each link also keeps its offline copy, with its capture time, title and the parts whose files are imported (see "Files from the archive"). A copy is `ready` when it has at least one imported part, and otherwise the link has no offline copy. A link skipped as a duplicate keeps the existing link's copy, and the file's copy is not imported. Imported links get the same background fetches as links of a bookmark import, so no offline copy is captured for them.

#### Scenario: Duplicate link
- **WHEN** Ann has `https://go.dev/` and imports an export with `https://go.dev` and `skipDuplicates` `true`
- **THEN** the link is skipped and counted as a duplicate, and references to it point to Ann's existing link

#### Scenario: Description and preview kept
- **WHEN** a ZIP export has a link with a description and a preview image
- **THEN** the imported link has that description and preview image

#### Scenario: Offline copy restored
- **WHEN** a ZIP export has the link "Go tour" with an offline copy with an article and a screenshot, captured on 2026-10-01
- **THEN** the imported link's offline copy is `ready`, captured on 2026-10-01, with that article and screenshot, and no capture is queued

#### Scenario: JSON export with offline copies
- **WHEN** a JSON export has links whose `offlineCopy` has `capturedAt` and no files
- **THEN** the imported links have no offline copy

#### Scenario: Export from before offline copies
- **WHEN** a version 1 export without `offlineCopy` on its links is imported
- **THEN** the links are imported without offline copies

### Requirement: Imported notes
With `notes`, the categories of the file SHALL be imported below the import category, keeping their tree, following the bookmark import's rules for categories, and the notes into their imported categories, or into the import category when they have none. Duplicate notes are skipped by the bookmark import's rules for duplicate notes. Each note keeps its title, icon, colour, content, pinned and archived flags, creation and change time, and journal start. A note with `calendar` keeps its stored calendar data, its UID unless the user already has a note with that UID, and its resource name. Otherwise it gets its new ID as UID or `<new id>.ics` as resource name. A note without `calendar` gets its new ID as UID and `<new id>.ics` as resource name. A journal start the server would reject is imported as none. Each category keeps its title, icon and colour.

#### Scenario: Category tree kept
- **WHEN** an export has the category "Work" with the subcategory "Projects" holding the note "Plan", imported into the top level
- **THEN** "Work/Projects" exists and holds "Plan"

#### Scenario: Pinned and archived kept
- **WHEN** an export has a pinned note and an archived note
- **THEN** the imported notes are pinned and archived

#### Scenario: Calendar data kept
- **WHEN** an export has the note "Standup" with the journal start 2026-12-15 and `calendar` with the UID `abc`, and Bob imports it with `parts` `notes`
- **THEN** Bob's "Standup" has the journal start 2026-12-15, the UID `abc` and the stored calendar data

#### Scenario: UID already used
- **WHEN** Ann imports her own export, which has "Standup" with the UID `abc`, into her account
- **THEN** the imported "Standup" gets its new ID as UID and keeps the stored calendar data

### Requirement: Imported dashboards
With `dashboards`, every dashboard of the file SHALL be added with its title, layout settings and widgets in their order. An imported dashboard SHALL NOT be public and SHALL NOT be the default dashboard. Its slug is the slug of the file when the user has no dashboard with it, otherwise the slug followed by `-2`, `-3` and so on, the first one that is free. A widget whose configuration this server doesn't accept SHALL be left out and counted in the report. Widget heights in an older export SHALL follow the same rule as on an upgrade: a section with height `auto` whose only child is a content widget with a fixed height takes over that height, and all other widget heights are dropped.

#### Scenario: Never public
- **WHEN** an export has the public default dashboard "Home"
- **THEN** the imported "Home" is neither public nor the default dashboard

#### Scenario: Slug taken
- **WHEN** Ann has dashboards with the slugs `home` and `home-2` and imports an export with the dashboard slug `home`
- **THEN** the imported dashboard has the slug `home-3`

#### Scenario: Unknown widget kind
- **WHEN** an export has a widget of a kind this server doesn't know
- **THEN** the dashboard is imported without that widget, and the report counts one skipped widget

#### Scenario: Older export with a fixed-height only child
- **WHEN** an export has an `auto`-height section whose only child is a content widget with a height of 6 rows
- **THEN** the imported section has a height of 6 rows and the imported widget has no height

#### Scenario: Older export with several fixed-height widgets
- **WHEN** an export has a section with two content widgets with fixed heights
- **THEN** both widgets are imported without a height, and nothing is counted as left out

#### Scenario: Export without widget heights
- **WHEN** an export's content widgets have no height
- **THEN** the dashboards are imported as usual

### Requirement: Imported media sources
With `media`, every media source of the file SHALL be added after the user's media sources, in the order of the file, with its kind, title, URL and icon. A media source whose URL equals the URL of one of the user's media sources, or of one imported before it, SHALL be skipped and counted as a duplicate. A media source of a kind this server doesn't know is skipped and counted as invalid. A media source of the kind `embed` whose URL no provider accepts (see "Embed links" in the `media-library` capability) is skipped and counted as invalid. The import SHALL NOT contact the provider, and it SHALL NOT take a player address from the file.

#### Scenario: Duplicate station
- **WHEN** Ann has the station `https://radio.example.org/stream` and imports an export with the same URL
- **THEN** no second station is added, and the report counts one duplicate media source

#### Scenario: Embed source
- **WHEN** an export has an `embed` source with the URL `https://open.spotify.com/album/4aawyAB9vmqN3uQ7FjRGTy` and the title "Global Warming"
- **THEN** the source is added with its title and icon, and its player address is built by this server

#### Scenario: Embed with a link no provider accepts
- **WHEN** an export has an `embed` source with the URL `https://example.org/player`
- **THEN** the source isn't added, and the report counts one invalid media source

### Requirement: Files from the archive
An image, attachment or offline copy part of a ZIP export SHALL be imported from the file named in its `file`, or in the `article` or `screenshot` of an `offlineCopy`. Images and attachments SHALL meet this server's rules for uploaded images and attachments (allowed types and maximum size). An article SHALL be HTML of at most `BOARDLY_OFFLINE_MAX_SIZE_MB` megabytes, and it SHALL be sanitized again like a captured article before it is stored (see "Readable article" in the `offline-copies` capability). A screenshot SHALL be a JPEG, PNG or WebP within the preview image limits, and it is converted like a captured screenshot. A file that doesn't meet these rules, that is missing from the archive, or, for images and attachments, whose `file` is `null`, SHALL be skipped and counted in the report. The items that use it are imported without it (see "References between imported items"). An offline copy part whose path is `null` is not imported and not counted, because the copy may simply not have that part. A JSON export has no files, so no image, attachment or offline copy part is imported from it.

#### Scenario: Attachment type not allowed here
- **WHEN** a ZIP export has a note with a `.docx` attachment and this server doesn't allow that type
- **THEN** the note is imported without the attachment, and the report counts one skipped file

#### Scenario: Missing file
- **WHEN** a ZIP export lists an image whose file isn't in the archive
- **THEN** the image is skipped and counted in the report

#### Scenario: Article with a script
- **WHEN** a ZIP export's offline copy article was edited to contain `<script>`
- **THEN** the imported article contains no script

#### Scenario: Screenshot that isn't an image
- **WHEN** an offline copy's `screenshot` file is a text file
- **THEN** the screenshot is skipped and counted in the report, and the copy is imported with its article only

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

### Requirement: Imported feeds
With `feeds`, every subscribed feed of the file SHALL be added after the user's subscriptions, in the order of the file, with its custom title, its icon and whether it is paused. A feed without `paused`, as in exports before version 4, is added as not paused. A feed the user already subscribes to, by URL, SHALL be skipped and counted as a duplicate, its subscription keeps whether it is paused, and references to it point to the existing subscription. A feed whose URL isn't an absolute `http` or `https` URL is skipped and counted as invalid. An import SHALL NOT fetch anything: a feed the server doesn't have yet is created from its URL alone, with the title in the file ignored, and is checked and filled by its first refresh, under the fetch rules of the `feeds` capability. Until then, its title is the host of its URL.

An item of the file with flags or a listen record SHALL set the user's flags and listen record on the stored item of the same feed and identity. A flag the user already has stays as it is, and a listen record the user already has on the item stays as it is. A listen record of the file whose values "Listen API" of the `feeds` capability wouldn't accept, or on an item without audio, is left out, and the item's flags are still restored. An item with neither flags nor a listen record is skipped and counted as skipped. An import SHALL NOT change the content of a stored item that another source already provided. An item the server doesn't have yet SHALL be created visible only to the importing user, until a refresh of the feed returns the same identity and replaces its content, after which it is an ordinary item. An item that exists visible only to another user SHALL be skipped and counted as skipped. An item whose feed isn't in the file is skipped and counted as skipped.

#### Scenario: Restore feeds
- **WHEN** a new user imports an export with two subscribed feeds and one liked item
- **THEN** they subscribe to both feeds, and the item is in their "Liked" view

#### Scenario: Feed already subscribed
- **WHEN** Ann imports her own export with `parts` `feeds`
- **THEN** no subscription is added, duplicates are counted, and her flags are unchanged

#### Scenario: A file can't change what others see
- **WHEN** Mallory imports a crafted file that gives an item of Ann's feed a new title
- **THEN** the item's title is unchanged for Ann and for Mallory, and Mallory has a flag on it

#### Scenario: A file can't add items for others
- **WHEN** Mallory imports a crafted file with a flagged item, of a feed Ann subscribes to, that the server doesn't have
- **THEN** Mallory sees the item in her view and Ann doesn't see it

#### Scenario: Imported item confirmed by the feed
- **WHEN** a user imported a flagged item the server didn't have, and a refresh returns an entry with the same identity
- **THEN** the item shows the feed's content, is visible to all subscribers and keeps the user's flag

#### Scenario: No outbound request during import
- **WHEN** a file with a feed the server doesn't have is imported
- **THEN** the import makes no request to the feed's host

#### Scenario: Restore the listen history
- **WHEN** a new user imports an export with an episode stopped at 12:30 and a finished episode
- **THEN** the first episode is in their "In progress" view at 12:30, and the second in "Finished"

#### Scenario: Existing record stays
- **WHEN** Ann has an episode at 40:00 and imports her older export with the same episode at 10:00
- **THEN** her record stays at 40:00

#### Scenario: Restore a paused feed
- **WHEN** a new user imports an export in which "Heise" is subscribed and paused
- **THEN** they subscribe to "Heise", it is paused, and its items are not in their "Latest" view

#### Scenario: Export before pausing existed
- **WHEN** a user imports an export with `version` `3`, whose feeds have no `paused`
- **THEN** the feeds are added and none of them is paused

#### Scenario: Duplicate keeps its state
- **WHEN** Ann has paused "Heise" and imports an export in which "Heise" is not paused
- **THEN** "Heise" is counted as a duplicate and stays paused

### Requirement: Imported todos
With `todos`, the todo projects of the file SHALL be added with their tree below the user's top-level projects, after the existing ones, with their sections and todos. Projects are always added as new projects, also when the user already has one with the same title, and todos are never skipped as duplicates. Each project keeps its title, colour and order, each section its title and order, and each todo its title, description, priority, due date, done flag, completion time, section, parent, order, and creation and change time. Every imported todo starts with version 1. A todo with `calendar` keeps its stored calendar data, its UID unless the user already has a todo with that UID, and its resource name unless its project already has a resource with that name. Otherwise it gets its new ID as UID or `<new id>.ics` as resource name. A todo without `calendar` gets its new ID as UID and `<new id>.ics` as resource name. A todo whose parent or section isn't in the file is imported at the top level of its project or in no section. A project that would be deeper than 3 levels, or a todo that would be deeper than 5 levels, is imported at the deepest allowed level instead. A description the server would reject is imported as no description, and a due date it would reject as no due date. Widgets of imported dashboards that refer to an imported project refer to the new project, as described in "References between imported items".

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

#### Scenario: Calendar data kept
- **WHEN** an export has "Water plants" with `calendar` holding the UID `a1b2` and an `RRULE`, and Ann has no todo with that UID
- **THEN** the imported "Water plants" has the UID `a1b2`, is recurring, and returns the `RRULE` over CalDAV

#### Scenario: UID already used
- **WHEN** Ann imports her own export into the same account
- **THEN** the imported todos get new UIDs, and her existing todos keep theirs
