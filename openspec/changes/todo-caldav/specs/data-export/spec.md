## MODIFIED Requirements

### Requirement: Export document
The export document SHALL be a JSON object with:

- `format`: `"boardly"`,
- `version`: `5`,
- `exportedAt`: the time of the export,
- `withFiles`: whether the export contains the files,
- `profile`: the email address, display name, slug, creation time, the ID of the default folder for new links and the ID of the default category for new notes,
- `favourites`: the user's favourites tree, starting at the root folder, with every folder's children in their order. A folder has its ID, title, creation and change time and children. A link has its ID, URL, title, description, tag names, preview image ID, creation and change time, and `offlineCopy`. `offlineCopy` is `null` when the link has no offline copy with an article or a screenshot. Otherwise it is an object with `capturedAt`, `title`, `article` and `screenshot`. `article` and `screenshot` are the paths of these files inside the export archive, or `null` when the copy doesn't have that part, the export has no files, or the file couldn't be read,
- `tags`: all of the user's tags with ID, name and creation time, including tags no link uses,
- `dashboards`: every dashboard with its ID, slug, title, whether it is the default and whether it is public, its layout settings, creation and change time, and its widgets as a tree in their order, each with ID, kind, width and configuration as stored,
- `noteCategories`: every note category with ID, parent ID, title, icon, colour, and creation and change time,
- `notes`: every note, archived ones included, with ID, category ID, title, icon, colour, content document as stored, pinned and archived flags, the IDs of its attachments in their order, and creation and change time,
- `todoProjects`: every todo project with ID, parent ID, title, colour, position, and creation and change time,
- `todoSections`: every section of these projects with ID, project ID, title, position, and creation and change time,
- `todos`: every todo of these projects, done ones included, with ID, project ID, section ID, parent ID, position, title, description document as stored, priority, due date (`{ "date", "time", "timeZone" }` or `null`), done flag, completion time, creation and change time, and `calendar`: `{ "uid", "resourceName", "data" }` with the todo's UID, its resource name and its stored calendar data as iCalendar text, or `null` when it has none,
- `mediaSources`: every media source with ID, kind, title, URL, icon and position,
- `feeds`: every feed the user subscribes to or has a flagged or listened item in, with `id` (the subscription's ID, or the feed's ID without a subscription), `url`, `title` (the feed's title), `customTitle`, `icon`, `position`, `subscribed` and `paused` (`false` without a subscription),
- `feedItems`: every item the user flagged or has a listen record of, with `feedId` (the `id` in `feeds`), `guid` (the item's identity), `title`, `link`, `summary`, `publishedAt`, `audio`, `readLaterAt`, `likedAt` and `listen` (`{ "positionSeconds", "durationSeconds", "startedAt", "updatedAt", "finishedAt" }`, or `null` without a record),
- `images`: every image the user uploaded or that was fetched as a link preview for them, with ID, source (`upload` or `preview`), content type, size, creation time, and `file`,
- `attachments`: every attachment of the user that isn't deleted, with ID, file name, content type, size, creation time, and `file`.

IDs SHALL be the IDs the Boardly API uses for the same items, so that references inside the document (default folder and category, tag names, icon and preview image IDs, widget configurations, note content, attachments, the feed of a feed item, and the project, section and parent of todo projects, sections and todos) point to items in the same document. Icons have the same shape as in the API. Times are RFC 3339 timestamps in UTC. `file` is the path of the file inside the export archive, or `null` when the export has no files or the file couldn't be read. The records of images and attachments SHALL be included also when the export has no files. The state of offline copies (pending or failed) and their pending captures SHALL NOT be exported.

#### Scenario: Version and format
- **WHEN** Ann exports her data
- **THEN** the document has `format` `"boardly"`, `version` `5` and `exportedAt` set to the time of the export

#### Scenario: Favourites tree with tags
- **WHEN** Ann's tree has a folder "Dev" with the link `https://go.dev` tagged "go"
- **THEN** the document's `favourites` contains "Dev" with that link, its tag "go", and "go" is listed in `tags`

#### Scenario: References stay intact
- **WHEN** Ann's link widget on her dashboard shows the folder "Dev"
- **THEN** the folder ID in the widget's configuration is the ID of "Dev" in `favourites`

#### Scenario: Archived note
- **WHEN** Ann has an archived note
- **THEN** the note is in `notes` with `archived` `true`

#### Scenario: Records without files
- **WHEN** Ann has an attachment "invoice.pdf" and exports without files
- **THEN** `attachments` lists "invoice.pdf" with its content type and size, and `file` is `null`

#### Scenario: Deleted attachment
- **WHEN** Ann removed an attachment from her note and it is marked as deleted
- **THEN** it is not in `attachments`

#### Scenario: Only own data
- **WHEN** Ann and Bob both have notes and Ann exports her data
- **THEN** the document contains none of Bob's data

#### Scenario: Offline copy without files
- **WHEN** Ann's link "Go tour" has an offline copy with an article and a screenshot, and she exports without files
- **THEN** the link's `offlineCopy` has its `capturedAt` and `title`, and `article` and `screenshot` are `null`

#### Scenario: Flagged items only
- **WHEN** Ann subscribes to a feed with 100 items, has liked 2 of them and has listened to none
- **THEN** `feeds` lists the feed and `feedItems` lists only those 2 items

#### Scenario: Saved item of a removed feed
- **WHEN** Ann liked an item and no longer subscribes to its feed
- **THEN** `feeds` lists the feed with `subscribed` `false`, and `feedItems` lists the item

#### Scenario: Link without offline copy
- **WHEN** Ann's link was imported and never captured
- **THEN** its `offlineCopy` is `null`

#### Scenario: Listened episode
- **WHEN** Ann stopped an episode at 12:30 that she didn't flag
- **THEN** `feedItems` lists it with `readLaterAt` and `likedAt` `null` and `listen.positionSeconds` 750

#### Scenario: Flagged item without a record
- **WHEN** Ann liked an article
- **THEN** its entry in `feedItems` has `listen` `null`

#### Scenario: Paused feed
- **WHEN** Ann has paused her subscription of "Heise"
- **THEN** `feeds` lists "Heise" with `subscribed` `true` and `paused` `true`

#### Scenario: Todos with subtasks
- **WHEN** Ann has the project "Home" with the section "Garden", the todo "Mow lawn" in it and its done subtask "Buy fuel"
- **THEN** `todoProjects` lists "Home", `todoSections` lists "Garden" with the ID of "Home", and `todos` lists "Mow lawn" with the ID of "Garden" and "Buy fuel" with the parent ID of "Mow lawn", `done` `true` and its completion time

#### Scenario: Todo from a CalDAV client
- **WHEN** Ann's todo "Water plants" came from Tasks.org with the UID `a1b2`, the resource name `a1b2.ics`, an `RRULE` and a `VALARM`
- **THEN** its entry in `todos` has `calendar` with `uid` `a1b2`, `resourceName` `a1b2.ics`, and `data` with the `RRULE` and the `VALARM`

### Requirement: Data left out of the export
The export SHALL NOT contain passkeys, app tokens (neither their secrets nor their names), sessions, sign-in links or codes, favicons, background jobs, the state of a scheduled account deletion, feed items without a flag or a listen record of the user, the refresh state of feeds, groups, group memberships, shares, invitations, widgets that other users added to the user's dashboards, widgets the user added to other users' dashboards, earlier versions of notes, who created a note, the user's own pinned and archived flags on notes shared with them, who created a todo, the todos and projects of other users that are shared with the user, the CalDAV sync state (revisions, sync tokens and removed resources), the user's preferences for todo projects (such as "Show completed"), or any data of other users. A dashboard's `isPublic` value is exported as before.

#### Scenario: Passkeys and app tokens
- **WHEN** Ann has two passkeys and a Karakeep app token and exports her data
- **THEN** the document contains nothing about her passkeys or app tokens

#### Scenario: Favicons
- **WHEN** Ann's links show favicons and she exports with files
- **THEN** the archive contains no favicon files and the document lists no favicons

#### Scenario: Shares and groups
- **WHEN** Ann shared "Work" with Bob, belongs to the group "Family" and exports her data
- **THEN** the document contains nothing about the share or the group, and "Work" is exported with its `isPublic` value

#### Scenario: Widgets added by others
- **WHEN** Bob added a widget to Ann's dashboard "Work" and Ann exports her data
- **THEN** "Work" is exported with its sections and Ann's own widgets, and without Bob's widget

#### Scenario: Widgets on others' dashboards
- **WHEN** Bob exports his data
- **THEN** the document contains nothing about the widget Bob added to Ann's dashboard

#### Scenario: Earlier versions of notes
- **WHEN** Ann changed "Groceries" ten times and exports her data
- **THEN** the document contains "Groceries" once, as it is now, and none of its earlier versions

#### Scenario: Shared notes
- **WHEN** Ann shared "Groceries" with Bob, Bob added "bread" to it and pinned it for himself, and both export their data
- **THEN** Ann's document contains "Groceries" with "bread" and her own flags, and Bob's contains nothing about "Groceries"

#### Scenario: Note added by someone else
- **WHEN** Bob created "Hardware" in Ann's shared category "Errands", and both export their data
- **THEN** Ann's document contains "Hardware" in "Errands" without saying who created it, and Bob's contains nothing about "Hardware" or "Errands"

#### Scenario: Project preferences
- **WHEN** Ann turned on "Show completed" for "Home" and exports her data
- **THEN** the document contains "Home" and its todos, and nothing about her preferences for it

#### Scenario: Todo added by someone else
- **WHEN** Bob created "Fix fence" in Ann's shared project "Home", and both export their data
- **THEN** Ann's document contains "Fix fence" in "Home" without saying who created it, and Bob's contains nothing about "Fix fence" or "Home"
