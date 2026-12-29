# Changelog

All notable changes to this project are documented in this file.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.8.2] - 2026-12-29

### Changed

- Updated dependencies, among them chromedp 0.25.0 and `cdproto` v0.162.7 for offline copies of
  links, and the Schibsted Grotesk font 6.0.0, MapLibre GL 6.23.1, TanStack Router 1.172.1 and
  Vite 8.4.6 in the web app.

## [1.8.1] - 2026-12-28

### Changed

- The landing page presents everything Boardly does today: its tagline names todos, and the
  feature overview has nine entries instead of five, adding todos, news and podcast feeds, sharing
  with people and groups, and "Your data stays yours" (own server, no passwords, export). The
  connected apps entry names CalDAV apps, and the radio entry podcasts and Spotify playlists. The
  dashboard sketch shows a todo list between the note and the radio widget.
- Updated dependencies, among them chromedp's `cdproto` v0.162.3 for offline copies of links,
  goldmark 1.8.8, and Base UI 1.10.0, MapLibre GL 6.23.0, TanStack Query 5.108.9 and Vite 8.4.4
  in the web app.

### Security

- The web app's lockfile resolves `ws` to 8.23.4 and `seroval` to 1.9.10, which fix a memory
  exhaustion through unbounded pong responses in `ws` and two injection issues in `seroval`.

## [1.8.0] - 2026-12-16

### Added

- Todos: **All todos** at the top of the `/todos` side panel lists the todos of every project in one
  flat list, sorted by due date and grouped into **Overdue**, **Today**, **Tomorrow**, **Upcoming**
  and **No date** (done todos from past days under **Earlier**). Switches for shared projects,
  subtasks and **Recently completed** (todos completed in the last 7 days) are saved per user
  (`todoPrefs` on `/api/me`). Todos can be ticked off, opened (`/todos?todo=<id>`), moved to
  another project and added from there. New route `GET /api/todos`.
- Todos: one of your own projects can be the **inbox** (**Set as inbox** in its menu). New todos
  from **All todos**, from a todo list of all projects and from the share page go there by default.
  `/api/me` has `inboxProjectId`, and the data export (now format version 6) includes it.
- Share page: a **Todo** option next to **Link** and **Note** saves what another app shared as a
  todo, with a project, due date and priority.
- Dashboard: the **Todo list** widget can show **All projects**, optionally with shared ones, can
  hide subtasks, and can group todos by due date like **All todos**. Its owner can add todos from
  the widget, to any project.

## [1.7.0] - 2026-12-16

### Added

- Todos: todo projects on the new `/todos` page, linked as **Todos** in the user menu after
  **Notes**. Projects nest up to 3 levels and have a colour and sections. Todos have a title, a
  description, a priority (urgent, high, normal, low), an optional due date with time and time zone,
  and up to 4 levels of subtasks. Completing a todo completes its subtasks, and reopening a subtask
  reopens its parents. The list view groups todos by section, with quick add, drag and drop and
  keyboard alternatives, and a todo dialog linked in the URL. New routes under
  `/api/todo-projects`, `/api/todo-sections` and `/api/todos`. The data export format is version 5
  with `todoProjects`, `todoSections` and `todos`, and the import has the new part `todos`.
- Todos: a board view for every project, with a column per section and a "No section" column,
  cards with a "done/all" badge for their subtasks, and drag and drop of cards and columns. The
  **List / Board** switch is saved per user and project.
- Sharing: share a todo project, with its subprojects, sections and todos, with **Can view** or
  **Can edit**, by invitation or with a group. Shared projects are under **Shared with me** in the
  `/todos` side panel and on the **Shared with me** page. Todos added by someone other than the
  project's owner show **Added by**. The projects API has `owner`, `level` and `shared`
  (`include=shared`), and todos `createdBy`, which isn't exported.
- Dashboard: a **Todo list** widget in the new **Todos** group, with the open todos of a project
  (optionally with its subprojects), sorted manually, by due date, priority or when added. Its owner
  ticks todos off in the widget and opens them in their dialog on top of the dashboard.
- CalDAV: a CalDAV server under `/dav/`, with discovery through `/.well-known/caldav`, and a new
  app token app **CalDAV**, scoped to all projects or one root project, optionally with those shared
  with you. Every todo project is a VTODO collection, and every note category, your notes without a
  category, and categories and notes shared with you are VJOURNAL collections (notes are off by
  default for a token). Sections sync as jtx Board columns (`X-STATUS`). Properties Boardly doesn't
  use, such as recurrence and alarms, are kept as received; recurring todos show a **Repeats** icon
  and can't be ticked off in Boardly. Todos and notes in the data export carry their `calendar`
  data, and notes their `journalStart`, which the import restores.

### Changed

- Updated dependencies, among them chromedp 0.24.8, gofeed 1.7.0 and `golang.org/x/net` 0.65.0,
  and MapLibre GL 6.22.0, TanStack Router 1.171.0 and Vite 8.4.2 in the web app.

## [1.6.0] - 2026-12-09

### Added

- Sharing: notes shared with you, on their own or through a category, work in the note widget, note
  list, recent notes and selected notes. The widget settings offer them with a share icon and their
  owner, and the note list's category setting has the shared categories under **Shared with me**.
  "All notes" and recent notes include every note shared with you, with your own pinned and archived
  flags; "Uncategorized" stays your own. Ticking todos in a note widget needs **Can edit**. Other
  viewers get a shared note only with their own access to it, and visitors who aren't signed in
  never. Widgets on a note or category no longer shared with you say it is no longer available.
  Saving a layout with someone else's note or category needs it to be shared with you. Widget data
  has `owner` on shared notes, `level` on a shared note in a note widget, and `missing: "access"`.
  The data export format is unchanged.
- Sharing: people who can edit a shared note category add subcategories to it with **New
  subcategory**, which belong to the category's owner, and rename, recolour, move and delete the
  subcategories below a category they can edit, within the shared category. The shared category
  itself stays fixed. They can't delete a category that is shared on its own or the root category
  of a connected app of its owner: `DELETE /api/note-categories/{id}` answers 409
  `category_in_use`. `POST`, `PATCH` and `DELETE /api/note-categories` accept people with access,
  and answer with `owner` and `level` for a category of someone else. The data export format is
  unchanged.
- Sharing: share a note category, with its subcategories and every note in them, with **Can view**
  or **Can edit**, by invitation or with a group, from **Share** in the category's menu on the
  Notes page. Categories shared with you are on **Shared with me** and in the Notes side panel below
  the person who shares them, as trees with icons, colours and counts (`/notes?category=<id>`).
  People who can edit add notes there, which belong to the category's owner and show **Added by**,
  and delete and move notes within the shared category. Connected Karakeep and Memos apps with
  **Include notes shared with me** reach these notes too. New routes
  `POST /api/shares/category/{id}/invitations` and
  `DELETE /api/shares/category/{id}/invitations/{invitationId}`, the share type `category`,
  `include=shared` on `GET /api/note-categories` with `owner`, `level` and `shared`, `createdBy`
  on notes and `categories` in `GET /api/shared-with-me`. The data export format is unchanged;
  who created a note isn't exported.
- Sharing: share a single note with **Can view** or **Can edit**, by invitation or with a group,
  from **Share note** in the note's menu. Shared notes are on **Shared with me** and on the Notes
  page, in "All notes", "Archived" and a **Shared with me** side panel entry with one entry per
  owner (`/notes?category=shared&owner=<slug>`). Their cards show a share icon naming the owner,
  and of the owner's category only its title. Pinning and archiving are per person. People who can
  edit change title, symbol icon, colour and content and add attachments, which belong to the
  owner; presence and merging work across people. Connected Karakeep and Memos apps reach notes
  shared with you when **Include notes shared with me** is on. New routes
  `POST /api/shares/note/{id}/invitations` and `DELETE /api/shares/note/{id}/invitations/{invitationId}`,
  `include=shared` on `GET /api/notes`, `owner`, `level`, `shared` and `categoryTitle` on notes,
  `noteId` on `POST /api/attachments`, `includeShared` on app tokens and `notes` in
  `GET /api/shared-with-me`. The data export format is unchanged.
- Sharing: share a dashboard with **Can edit** as well as **Can view**, for an invitation or a
  group, and change the level of a share in the share dialog. People who can edit get **Edit
  layout**: they add their own widgets and move and resize all of them. Every widget belongs to
  whoever added it and shows that person's data. Only its owner changes its settings, an editor's
  widget is never shown on the public dashboard, and the dashboard's owner can remove any widget.
  Widgets of someone without edit access show as not available. `PATCH
  /api/shares/dashboard/{id}/{shareId}` changes a share's level, and the dashboard lookup returns
  `access` and, per widget, `mine`, `state` and `owner`.
- Dashboards: when the layout was saved elsewhere while you edited it, **Save anyway** saves your
  version without removing widgets added in the meantime.
- Sharing: share a favourite folder, with everything in it, with **Can view** or **Can edit**, by
  invitation or with a group. Folders shared with you are listed on **Shared with me** and open in
  their own view of the favourites page (`/favourites?shared=<id>`). People who can edit add,
  change, move and delete what is inside; the folder itself stays with its owner. Links someone
  else added show **Added by**. Favourite explorer, link list and recent favourites widgets can
  show a folder shared with you; other viewers only see them when they have access to the folder
  too. New routes `POST /api/shares/folder/{id}/invitations` and `DELETE
  /api/shares/folder/{id}/invitations/{invitationId}`, `?shared=<id>` on `GET /api/favourites` and
  `GET /api/tags`, `folders` in `GET /api/shared-with-me`, and `createdBy`, `level` and `shared` on
  favourite nodes.

### Changed

- Notes: deleting a category moves its notes to its parent category, as its subcategories already
  were; only the notes of a top-level category become uncategorized. The confirmation names the
  category they move to.
- `PUT /api/dashboards/{id}/layout` merges with the stored layout: new widgets are sent without an
  `id`, an unknown widget `id` is no longer turned into a new widget, and `override` skips the
  version check. Deleting a widget you may not delete answers 403 `layout_forbidden`.
- The data export only contains the widgets a dashboard's owner added. Its format version is
  unchanged.
- Saving a layout refuses a favourites widget on someone else's folder that isn't shared with you
  (400 `invalid_layout`). The data export leaves out who added a favourite; imported favourites
  count as added by the importer.
- Updated dependencies, among them `modernc.org/sqlite` 1.64.0, chromedp 0.24.3 and gofeed 1.6.0,
  and Lexical 0.54.0, MapLibre GL 6.21.0 and Vite 8.4.1 in the web app.

## [1.5.1] - 2026-12-01

### Changed

- Updated dependencies, among them `modernc.org/sqlite` 1.63.0, chromedp's `cdproto` v0.160.12
  for offline copies of links, and MapLibre GL 6.20.0, Vite 8.4.0 and i18next 27.2.10 in the
  web app.

## [1.5.0] - 2026-11-24

### Added

- Feeds: pause a feed from its menu in **Manage feeds**, and resume it later. A paused feed keeps
  its place, title and icon, but its items are left out of **Latest**, of the feed filter and of
  Feed widgets that show **Latest**. Items you marked or listened to stay in their views. The feed
  is still refreshed, so it is current when you resume it. Pausing is your own: other users of the
  same feed aren't affected. `GET /api/feeds` returns `paused`, and `PATCH /api/feeds/{id}` takes
  it.

### Changed

- The data export is now format version 4, which adds `paused` to each feed. Imports still read
  versions 1 to 3, and their feeds come in as not paused.

## [1.4.0] - 2026-11-18

### Added

- Feed widget: with **Show summary** off, rows of items with a summary get an info button that
  shows the whole summary in the row, and hides it again. Visitors of public dashboards still see
  no summaries.

### Security

- Behind a reverse proxy (`BOARDLY_TRUST_PROXY_HEADERS=true`), the client IP is now the
  `X-Forwarded-For` entry that the proxy added, counted from the right, instead of the leftmost
  entry, which clients could fake to get around the per-IP limit on sign-in emails. With more than
  one proxy in front of Boardly (for example a CDN and nginx), set the new
  `BOARDLY_TRUSTED_PROXY_COUNT` to their number; otherwise the outer proxy's address is used.
- Passkey sign-in is limited to 120 attempts an hour (30 at once) per client IP, because each one
  stores a challenge without needing an account. The login page says how long to wait, and
  passkey autofill stops quietly instead of retrying.
- The web app is sent with a Content-Security-Policy that only lets Boardly's own scripts and
  the analytics snippet run, and with `X-Frame-Options`, `X-Content-Type-Options` and
  `Referrer-Policy`. Other sites can no longer frame it. New `BOARDLY_CSP_SCRIPT_SRC` for analytics
  tools that load scripts from further origins. API responses carry `nosniff` and a policy that
  loads nothing.

## [1.3.0] - 2026-11-12

### Added

- Feeds: search the items of every view on `/feeds`, and filter them by feed. Every word must
  appear in an item's title or summary, ignoring case. `GET /api/feed-items` takes the search as
  `q`.
- Podcast listen history: when you're signed in, the position in an episode is saved on the
  server, so it continues where you stopped, also on another device. An episode that plays to its
  end counts as played. The new **Listened** view on `/feeds` lists episodes you started or
  finished, with **In progress** and **Finished** filters, and an episode's menu marks it as played
  or unplayed or removes it from the history. Rows show how much is left with a thin progress bar.
  The **Feed** widget can show **Continue listening**.
- Long feed summaries get a **Show more** toggle.

### Changed

- Feed item rows on phones and in narrow widget columns put the feed and time first, the title over
  the full width and the buttons below the text.
- Feed summaries are kept with up to 1000 characters instead of 500; items get the longer summary
  on the next refresh of their feed.
- Exports have format version 3 and include your listen history. Older Boardly versions can't
  import them; versions 1 and 2 still import.
- **Breaking:** episode positions are no longer stored in the browser. Positions stored there by
  earlier versions are deleted, not uploaded, and visitors of public dashboards start each episode
  at the beginning after a reload.

## [1.2.0] - 2026-11-10

### Added

- Sharing: share a dashboard read-only with people by inviting their email address, or with a
  group. Inviting looks the same for every address, so it doesn't reveal who has an account. An
  address with an account gets a link to accept; one without gets a notice and finds the invitation
  after signing up within 14 days. Each user can create 30 invitations per hour. Operators should
  mention in their privacy policy that invited addresses are stored for up to 15 days.
- Groups: create groups on the new **Groups** page (`/groups`), with group admins and members.
- **Shared with me** page (`/shared`) with the dashboards shared with you and your open invitations.
- Feeds: subscribe to RSS, Atom and JSON feeds of news and podcasts on the new **Feeds** page
  (`/feeds`), by the address of a feed or of a website that offers one. A new **Feed** dashboard
  widget shows the latest items of your feeds, or those you marked **Read later** or **Liked**,
  which stay until you remove the mark. Each feed and item is stored once per server and fetched
  in the background; `BOARDLY_FEED_LATEST_ITEMS` (100) sets how many items are kept per feed and
  `BOARDLY_FEED_REFRESH_MINUTES` (60) how often feeds are refreshed.
- Podcast episodes play in the media player, with a position slider, and continue where they
  stopped.
- Spotify playlists and albums in the media library and the **Media** widget: paste a link in the
  new **Embed** tab of **Add media**. They open in Spotify's own player, in a plain iframe that is
  only loaded after you confirm a notice (for the page, or always in this browser), and keep playing
  between pages. No Spotify library or script is used. Embeds are never shown on public dashboards. Full tracks need a Spotify
  login in the same browser; otherwise Spotify plays previews.
- Task lists in notes can be reordered: drag the handle to the left of a task, with a mouse or by
  touch, or press Alt+↑ or Alt+↓ in a task. A task keeps its sublist and moves within its own list.

### Changed

- "Public" moved from the dashboard dialog into the new share dialog. The widget setting "Show on
  public dashboard" is now called "Show to other viewers" and also applies to people a dashboard is
  shared with.
- `shared`, `groups` and `invitation` can no longer be chosen as user slugs. Accounts that already
  have one of them keep it, and their dashboard addresses keep working.
- Height is now set on sections only: widgets no longer have a height of their own. A widget that is
  the only child of a fixed-height section fills it, and the section scrolls when its content needs
  more room. On upgrade, a fixed height moves to the section when the widget is alone in an
  auto-height section; other widget heights are dropped.
- New widgets start at "Full width" and follow their section when it gets wider.
- The save status of the note editor moved into the sticky toolbar row, so it stays visible on long
  notes, also for failed saves and when a note was changed elsewhere. On phones, "Saving…" and
  "Saved" are icons, and the toolbar stays on one row that scrolls sideways. "Saved" is now green and disappears as soon as the note is changed again.
- The export format is now version 2 and contains your feeds and marked items. Imports still read
  version 1 exports, but older versions of Boardly can't import version 2.

### Fixed

- Text no longer shows through the note editor's sticky toolbar.
- On Android, the on-screen keyboard resizes the page instead of pushing the toolbar out of view.

## [1.1.0] - 2026-11-06

### Added

- Optional consent banner for the analytics snippet: `BOARDLY_CONSENT_ANALYTICS` names the service
  and `BOARDLY_CONSENT_ANALYTICS_COOKIES` its cookies. Scripts marked
  `type="text/plain" data-category="analytics"` only run after the visitor accepts. The footer gets
  "Cookie settings" to change or withdraw the choice, and the server refuses to start when the
  snippet would run without consent or no privacy policy is configured. Without consent, a small
  closable notice says that only necessary cookies are used.
- Offline copies of links, like Karakeep's: a readable article of the page, and with a headless
  browser next to Boardly (`BOARDLY_BROWSER_URL`, e.g. `chromedp/headless-shell`) a screenshot of
  it. They are saved when a link is added or its URL changes, and shown with **Offline copy** in
  a link's details on the dashboard, with **Refresh** to save them again. Only the owner sees
  them. Screenshots leave out the cookie banners of common consent tools. A page without a
  preview image gets its screenshot as preview. Exports with files
  contain the copies, and imports restore them. Pages larger than `BOARDLY_OFFLINE_MAX_SIZE_MB`
  (5 MB) get no article.
- Imprint and privacy policy for operators, without an admin area: Markdown files in
  `BOARDLY_LEGAL_DIR` (`imprint.md`, `imprint.de.md`, `privacy.md`, …, with a fallback when a
  language has no file of its own) shown at `/imprint` and `/privacy`, or links to other sites with
  `BOARDLY_IMPRINT_URL` and `BOARDLY_PRIVACY_URL`. The server checks them at startup. Templates are
  in `docs/legal-example`.
- OpenAPI documents for every endpoint: `/api/openapi.yaml` for Boardly's API, which links to
  `/api/karakeep/openapi.yaml`, `/api/linkwarden/openapi.yaml` and `/api/memos/openapi.yaml` for
  the connected apps. A test keeps them in step with the registered routes.
- Import of a Boardly export (JSON or ZIP) on **Settings → Import / Export**, into the same or
  another account: pick favourites, dashboards, notes and media sources. The import only adds,
  keeps references between imported items, makes imported dashboards private, and skips links,
  notes and stations that are already saved. The import section is now called "Import".
- Export of all your data on **Settings → Import / Export**: a JSON file with your profile,
  favourites and tags, dashboards, notes and categories, and media sources, or with "Include
  files" a ZIP file that also holds your images and attachments. Passkeys and app tokens are left
  out. Exports are limited per user, by default 3 an hour and 10 a day
  (`BOARDLY_EXPORTS_PER_HOUR`, `BOARDLY_EXPORTS_PER_DAY`).
- A domain hint under the URL field when adding or editing a link, on Save link and in the link
  widget settings: it shows how many favourites are already on that domain (e.g. "3 favourites
  on github.com") and opens them on `/favourites` in a new tab.
- A domain filter on `/favourites` (`?domain=github.com`), shown as a removable chip and cleared
  with the other filters.

- Deleting your own account on **Settings → Profile**: it needs an email sign-in within the last
  3 minutes and the typed email address. Scheduling it signs out other devices, revokes all app
  tokens and hides public dashboards right away, and a banner offers to cancel. After
  `BOARDLY_ACCOUNT_DELETION_DAYS` (7) the account is deleted with all its data and files, after a
  reminder email one day before.
- A search in the favourite explorer widget, between "Add favourite" and "Expand all": it filters
  the tree like the favourites page and shows matches expanded and highlighted, without changing
  the remembered folders. Escape or × closes it.
- "New folder" and "New category" buttons on the share page, below the folder and category
  choice. The new folder or category is chosen for that save only, without changing the defaults.

### Changed

- On narrow screens the station search shows its add buttons as icons only.
- Every page now ends with a slim footer that links the imprint and the privacy policy, when they
  are configured, and "Open source · GitHub". The landing page's own footer is gone.
- Maps of note locations ask before they load: the map provider (by default
  `tiles.openfreemap.org`) sees the viewer's IP address, so nothing is loaded from it until the
  viewer chooses "Load map", for this page or, with "Always load maps in this browser", for good.
  A link below the map withdraws that choice. Maps from Boardly's own host load without asking.
- The station search of "Add station" goes through Boardly's server: the server searches
  radio-browser.info and loads the results' logos, so the browser no longer sends the user's IP
  address to the directory or to logo hosts. Searches are limited to about 30 a minute per user.

## [1.0.0] - 2026-11-01

### Added

- Attachments in notes: files can be added with the "Add attachment" button in the editor toolbar,
  or pasted or dropped into the content. Images, audio and video are shown inline, other files as a
  file card, and the paperclip button lists the note's files. Clicking an image opens an image
  viewer, also on the note cards of `/notes`.
- An Attachments page (`/attachments`, linked from the user menu) with every attachment and the
  notes that use them, filters, Keep and Delete. Attachments that no note uses are marked for
  deletion after 24 hours and deleted after `BOARDLY_ATTACHMENT_DELETE_AFTER_DAYS` (default 30)
  days, unless they are kept or used again.
- `BOARDLY_ATTACHMENT_MAX_SIZE_MB` (default 5), `BOARDLY_ATTACHMENT_DELETE_AFTER_DAYS` and
  `BOARDLY_ATTACHMENT_TYPES` (default: images except SVG, and PDF) configure attachments.
  `.env.example` lists every known type.
- Locations in notes: the "Add location" button in the editor toolbar adds a place, set by
  coordinates, the device's position or a click on the map, with an optional label. It is shown as
  a chip that opens a map. Maps load only when one is opened, from the style at the new
  `BOARDLY_MAP_STYLE_URL` (default: OpenFreeMap).
- Attachments in the Memos API: photos and files added in MoeMemos are uploaded as attachments and
  added at the end of the note.
- Locations in the Memos API: a memo's location is the location at the end of the note, before its
  attachments.
- Attachments in the Karakeep API: the Karakeep apps can upload images and PDFs, which become notes
  with the file as their content, and a note that holds only one image or PDF is shown in the apps
  as that file.
- Floccus bookmark sync, in Linkwarden or Karakeep mode. The Linkwarden API gets
  `GET` and `PUT /api/v1/collections/{id}` (rename and move a collection), and the Karakeep API gets
  the REST endpoints under `/api/karakeep/api/v1/` that Floccus uses. See "Floccus bookmark sync"
  in the README.
- A Media page (`/media`, linked from the user menu) with a library of internet radio stations.
  Stations are found through a search of radio-browser.info, which the browser calls directly, or
  added by stream URL. Only https streams can be played; the server checks a station's URL when it
  is saved, resolves `.pls` and `.m3u` playlists, and tries `https://` for an `http://` URL. Audio
  never goes through the server.
- A player bar at the bottom of every page that keeps playing while you move around the app, with
  play/pause, volume and mute, and support for the device's media controls.
- A "Media" dashboard widget, in a new "Media" group of the widget picker, that plays stations of the
  library. It can be shown on public dashboards, where visitors can play the stations.
- A link can be deleted from its edit dialog, with the trash button next to Cancel and Save.
- The note pickers of the note and selected notes widgets show each note's category path, and mark
  archived notes. The note widget's settings search notes by title or category.

### Changed

- **Breaking:** deleting a collection through the Linkwarden API (`DELETE /api/v1/collections/{id}`,
  also used by the Linkwarden extension and app) now deletes its links and subfolders too, as
  Linkwarden does. Before, they were moved to the parent folder. Deleted bookmarks can't be
  restored, except from a backup.
- **Breaking:** the Linkwarden API lists the folders directly in the key's folder as top-level
  collections (`parentId` `null`), next to the key's own collection, as Linkwarden lists
  "Unorganized". The Linkwarden apps show them at the top level instead of inside the key's
  collection.
- **Breaking:** files at the end of a note are the memo's attachments in the Memos API and are no
  longer part of the memo's `content`. The same applies to a location at the end of a note.
- The landing page describes Boardly as an everyday helper, with a sketch of a dashboard and
  feature cards for dashboards, favourites, notes, connected apps and radio.

## [0.3.0] - 2026-10-29

### Added

- Notes on a new Notes page (`/notes`, linked from the user menu): a card grid with an optional
  title, icon and colour per note, and rich content written with Markdown shortcuts, including
  checkable todos. Notes are saved automatically and sorted into nested categories, managed in a
  side panel.
- Notes can be edited inline on their cards, and todos ticked off there. "Open note" opens the full
  editor.
- Dashboard widgets for notes, grouped under "Notes" in the widget picker: "Note" shows one note
  with its todos, "Recent notes" the newest notes, "Note list" the notes of a category and
  "Selected notes" a hand-picked list. Each can be shown on public dashboards. Rows look like note
  cards in the note's colour.
- Opening a note from a dashboard widget shows its editor in a modal and adds `?note=<id>` to the
  address, so Back closes it and the address can be reloaded or shared.
- Dashboard sections with a title can be collapsed. The state is remembered in the browser.
- GitHub links on the landing page and in the user menu.
- Notes can be pinned and archived from the note menu. Pinned notes come first and show a pin;
  archived notes are left out of the categories and shown under a new "Archived" entry. Note
  widgets still show archived notes, marked as archived.
- Memos-compatible API at `/api/memos` for the MoeMemos app, with a new "Memos" connected app whose
  key can be limited to a note category. Memos are notes in Markdown, with the title as a leading
  `# ` heading; pinned and archived map to the note's flags. Attachments aren't supported yet.
- The Karakeep apps see a note's archived flag as `archived` and its pinned flag as `favourited`,
  can set both and filter by them. The Karakeep import keeps archived text bookmarks archived.
- `BOARDLY_LOG_REQUESTS` chooses which HTTP requests are logged: `all` (default), `errors`
  (status 500 and higher) or `none`.
- The Karakeep import creates notes from text bookmarks, in a category chosen on the import form.
  Lists with text bookmarks become categories, the bookmark's tags become a `#tag` line, and notes
  that are already saved are skipped. The report counts notes and categories.
- The "Save link" page can save a note instead: shared text without a web address opens it as
  "Save note", and a switch changes between link and note.
- A default category for new notes, chosen in Settings → Profile, where notes from the share page
  start.
- `POST /api/notes` accepts `text`, plain text that the server turns into the note's content.
- Karakeep text bookmarks: the Karakeep apps save, list, search, edit and delete notes as text
  bookmarks with Markdown content. Each Karakeep key has a category for notes ("All notes" by
  default, also for existing keys); deleting that category revokes the key.
- Connected apps can be edited: the folder and the category of an active key can be changed
  without a new key (`PATCH /api/app-tokens/{id}`).

### Changed

- Karakeep text bookmarks are no longer counted as "not a link" in the import report.
- Each page now has a width that suits its content: dashboards and the notes overview use the full
  1536 px, favourites, the dashboards list and the landing page up to 1152 px, settings, a note and
  the not-found page up to 768 px. All narrower pages are centred.
- Successful health checks (`GET /api/health` answered with 200) are no longer logged.
- The settings tab bar scrolls sideways on narrow screens instead of wrapping its labels.

## [0.2.0] - 2026-10-27

### Added

- Bookmark import on Settings → Import / Export: upload a Karakeep JSON, Linkwarden JSON or browser
  (Netscape HTML) export. Folders are recreated, creation dates and order are kept, and a report
  lists what was added and skipped. Skipping links that are already saved is optional.
- Search on the Favourites page: filter the tree by title, URL, tag and folder path, with
  highlighted matches. A tag filter, expand/collapse all, folder link counts and `?folder=<id>`
  deep links to a folder.
- Bulk edit on the Favourites page: select links and folders, then add, remove or set tags, move
  them to a folder, or delete them with Undo.
- A "Manage tags" dialog to rename, merge and delete tags.
- "Recent favourites" dashboard widget, listing the newest links of a folder and its subfolders,
  limited by count and optionally by age.
- Link list widgets get an optional tag filter and a sort setting (favourites order, newest first,
  alphabetical).
- `BOARDLY_APP_TITLE` renames the instance (e.g. "Boardly Staging") in the web app, its manifest
  and the sign-in emails.
- `BOARDLY_ALLOW_REGISTRATION=false` stops sign-in from creating new accounts; unknown addresses
  get a "registration closed" email instead.
- `BOARDLY_ANALYTICS_SNIPPET` inserts an analytics script (Umami, Plausible, Matomo, …) into the
  web app's HTML without a new build.
- A default folder for new links, chosen in Settings → Profile and stored on the account. The
  "Save link" page (share target and "Add link" shortcut) starts in it on every device.

### Changed

- The "Save link" page no longer remembers the last used folder in the browser; it starts in the
  default folder, or the root folder when none is set.
- Pages are wider on large screens: the header and content now use up to 1536 px instead of
  1152 px, so dashboards get more room.
- Deeply nested folders scroll sideways in the Favourites tree and the favourite explorer widget
  instead of squeezing names.

## [0.1.0] - 2026-10-25

### Added

- Favourites: a tree of folders and links with tags, managed on the Favourites page. Links get
  their favicon fetched automatically, and an image store keeps favicons and uploaded images.
- Links have a description and a preview image, taken from the linked page (`og:description`,
  `og:image`) and shown by the Karakeep and Linkwarden apps. The apps can edit the description, and
  the Linkwarden extension's screenshot upload now becomes the link's preview.
- The edit dialog of a link shows and edits its description, shows its preview image with a
  "Remove preview" action, and has a button that loads the site's favicon again.
- A details dialog for links on dashboards shows the preview image, icon, URL, description and tags,
  with Open and Edit actions. The dashboard owner opens it from an info button on link, link list
  and favourite explorer widgets.
- Preview images are converted into JPEGs of at most 800 pixels wide. New settings:
  `BOARDLY_PREVIEW_MAX_SIZE_MB`, `BOARDLY_PREVIEW_MAX_PIXELS` and `BOARDLY_PREVIEW_WIDTH`.
- Dashboards: create, rename and delete dashboards, address them by user slug, pick one as the
  start page and make it public. An actions menu on each dashboard opens its settings.
- Dashboard editor with sections and widgets: favourite explorer (with an "Add favourite" button),
  link list for a favourites folder, and single link tiles with an icon chooser.
- App tokens, bound to one favourites folder, for connected apps. The "Connected apps" settings tab
  shows each app's logo.
- Karakeep-compatible API at `/api/karakeep` and Linkwarden-compatible API at `/api/linkwarden`, so
  their browser extensions and mobile apps can save and browse links.
- Installable web app (PWA) with an app icon, a share target, launcher shortcuts and a "Save link"
  page, also reachable from an "Add link" button in the header.
- One-time sign-in codes in the magic link email, for signing in from another browser or the
  installed app.
- Theme switcher with seven color themes.
- The browser tab shows the current page's title.
- SMTP login and sender settings: `BOARDLY_SMTP_USERNAME`, `BOARDLY_SMTP_PASSWORD` and
  `BOARDLY_SMTP_FROM`.

### Changed

- **Breaking:** the project is renamed from Famodash to Boardly. Environment variables, the database
  file name, the session cookie and the app token prefix change. See "Upgrading from Famodash" in
  the README.
- Buttons are more compact and share one style.
- Favicons are no longer refreshed after 30 days, and missing favicons are no longer fetched when
  the server starts. Use the refresh button in the link's edit dialog instead.
- Favicon fetches and other background work are kept in the database and continue after a restart.

## [0.0.1] - 2026-10-20

First release.

### Added

- Project foundation: Go backend serving a Vite frontend, app shell, landing page, home page and i18n.
- Passwordless sign-in with magic links.
- Passkey (WebAuthn) sign-in, plus registering and managing passkeys on the user profile.
- Container image with a built-in health check command.
- GitHub workflows for CI, i18n checks and publishing the image to GHCR on version tags.

[Unreleased]: https://github.com/danielraab/boardly/compare/v1.8.2...HEAD
[1.8.2]: https://github.com/danielraab/boardly/compare/v1.8.1...v1.8.2
[1.8.1]: https://github.com/danielraab/boardly/compare/v1.8.0...v1.8.1
[1.8.0]: https://github.com/danielraab/boardly/compare/v1.7.0...v1.8.0
[1.7.0]: https://github.com/danielraab/boardly/compare/v1.6.0...v1.7.0
[1.6.0]: https://github.com/danielraab/boardly/compare/v1.5.1...v1.6.0
[1.5.1]: https://github.com/danielraab/boardly/compare/v1.5.0...v1.5.1
[1.5.0]: https://github.com/danielraab/boardly/compare/v1.4.0...v1.5.0
[1.4.0]: https://github.com/danielraab/boardly/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/danielraab/boardly/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/danielraab/boardly/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/danielraab/boardly/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/danielraab/boardly/compare/v0.3.0...v1.0.0
[0.3.0]: https://github.com/danielraab/boardly/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/danielraab/boardly/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/danielraab/boardly/compare/v0.0.1...v0.1.0
[0.0.1]: https://github.com/danielraab/boardly/releases/tag/v0.0.1
