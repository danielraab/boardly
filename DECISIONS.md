# Decisions

The important decisions behind Boardly, collected from the archived OpenSpec changes
(`openspec/changes/archive/`). Each entry gives the decision, the reason, and the change whose
`design.md` has the details and the alternatives that were rejected.

This file covers decisions that shape more than one feature or that later changes must keep
following. Decisions that only matter inside one feature stay in that change's design.

## Architecture and stack

- **One binary.** Vite builds straight into `backend/internal/web/dist`, which Go embeds with
  `//go:embed all:dist` and serves with SPA fallback. `go build` and `go test` work without a
  frontend build. In dev, Vite (`:3000`) proxies `/api` to Go (`:8080`), so the browser sees one
  origin for cookies and WebAuthn. *(project-foundation)*
- **Standard library HTTP.** `net/http` with Go 1.22+ method patterns, routes registered in one
  place in `httpapi`, no router framework. Handlers return errors through a small adapter.
  *(project-foundation)*
- **One error format.** `{"error": {"code": "<snake_case>", "message": "..."}}` for every `/api`
  error, including 404 and 405, which are rewritten from Go's plain-text defaults.
  *(project-foundation)*
- **SQLite through `modernc.org/sqlite`.** Pure Go, no cgo, works in minimal images. WAL,
  foreign keys on, `busy_timeout=5000`, `_txlock=immediate`. Migrations are hand-rolled numbered
  SQL files (`backend/internal/db/migrations/NNNN_name.sql`) in an `embed.FS`, each in its own
  transaction; no goose or golang-migrate. *(project-foundation)*
- **Configuration only through `BOARDLY_*` environment variables** with documented defaults.
  Runtime settings (like the app title) are env vars read at start, not Docker build args.
  *(project-foundation, custom-app-title)*
- **Frontend stack.** React 19, TanStack Router (file routes) and TanStack Query for server state,
  Tailwind CSS 4, Base UI (`@base-ui/react`) for interactive primitives, lucide-react icons,
  dnd-kit for drag and drop, Biome, pnpm. *(project-foundation, magic-link-auth, favourites-tree)*
- **Every user-visible string is translated** (en + de) with i18next; keys are namespaced by
  area, and a parity test keeps the catalogs in step. *(project-foundation)*
- **Clean break on the rename from Famodash to Boardly.** No fallbacks for old names; a README
  note covers existing installs. *(rename-project-to-boardly)*

## Security

- **Passwordless only.** Magic links (plus a 6-character one-time code from the same email) and
  passkeys. No passwords. *(magic-link-auth, magic-link-code, passkeys)*
- **Secrets are stored as SHA-256.** Tokens, session IDs and app tokens are high-entropy random
  values, so a plain hash is enough and lookup is by hash. *(magic-link-auth, app-tokens)*
- **Scanner-safe magic links.** The token is in the URL fragment, so it never reaches the server,
  proxies or logs; a different browser has to confirm explicitly. *(magic-link-auth)*
- **CSRF through SameSite=Lax, content type and Origin.** Non-GET `/api` requests must be
  `application/json` (or `application/octet-stream` for uploads, which is why uploads are a raw
  body and not multipart) and a present `Origin` must match the base URL. No CSRF tokens.
  *(magic-link-auth, image-store)*
- **Passkey registration needs a fresh magic-link session** (5-minute enrollment window); ceremony
  state lives in the database, not in memory. *(passkeys)*
- **Server-side fetches go through a guarded transport.** The dialer checks the resolved IP
  against private and reserved ranges after DNS, so DNS rebinding can't bypass it. Content types
  are sniffed from bytes, never taken from headers. *(image-store, add-media-radio)*
- **Client IP behind proxies is counted from the right** of `X-Forwarded-For`, using
  `BOARDLY_TRUSTED_PROXY_COUNT`. *(fix-proxy-client-ip)*
- **CSP with hashes of the final inline scripts**, computed once at start. *(add-web-security-headers)*
- **Invitations never reveal whether an account exists**: every address takes the same path.
  *(add-sharing-groups-dashboards)*

## Data model and storage

- **One self-referencing tree per user for favourites** (folders and links in one table, the root
  created lazily). Sibling order uses dense integer positions renumbered in a transaction, not
  fractional keys. *(favourites-tree)*
- **Tags are matched by a Unicode-lower-cased key** (`name_key`), because SQLite `NOCASE` folds
  only ASCII. Unused tags are removed in the same transaction. *(favourites-tree)*
- **Only `http`/`https` URLs** are accepted for links, because dashboards render them.
  *(favourites-tree)*
- **Kinds are validated in Go, not in CHECK constraints** (widget kinds, media source kinds), so
  a new kind needs no SQLite table rebuild. *(widget-model, add-media-radio)*
- **Files on disk, metadata in SQLite.** Images, attachments and offline copies are files named by
  ID under the data directory, written via temp file and rename. Cleanup is an hourly sweep that
  removes unreferenced rows and files without rows. *(image-store, add-note-attachments, add-offline-copies)*
- **Favicons are shared per origin** and looked up when reading, not stored on each link.
  *(image-store)*
- **Upload references in widget configs use the key `imageId`**, so the image sweep finds them
  with `json_tree` without knowing any widget kind. *(image-store)*
- **One persistent `jobs` table for background work.** Jobs are enqueued in the same transaction
  as the change that needs them, deduplicated through a partial unique index, re-queued on
  restart, and dropped after 3 claims. Feeds use their own `next_fetch_at` schedule instead.
  *(favourite-description-and-preview, add-rss-feeds)*
- **Optimistic concurrency with a `version`.** Dashboard layouts have a `layout_version`; notes and
  todos send the version their change is based on and get 409 on conflict. *(dashboard-sections-editor, add-notes, todo-projects)*

## Dashboards and widgets

- **A dashboard is a column grid of nested sections and content widgets** (default 6 desktop and 2
  mobile columns, sections nested at most 5 levels). *(dashboard-sections-editor)*
- **One renderer, edit mode as a layer**, with edit mode in the URL (`?edit=true`) and an
  unsaved-changes guard. *(dashboard-sections-editor)*
- **Widget shape: shared fields plus `config` and `data`.** `data` is response-only, resolved on
  the server and never saved. Each kind registers `Normalize` (validate config for the owner) and
  `Resolve` (data for a viewer) on the store. *(widget-model)*
- **Visitors get a redacted view.** Data widgets show only what `showIfPublic` allows; the stored
  key keeps that name even after sharing was added. *(widget-model, add-sharing-groups-dashboards)*
- **Each content widget has an owner and resolves as that owner**; sections belong to the
  dashboard's owner. A layout save by an editor is a merge. *(add-dashboard-editing)*
- **Only sections have a height**; content widgets have none, so scroll areas never nest.
  *(remove-widget-height)*

## Notes and todos

- **Notes use their own JSON document format** (`{"v": 1, "blocks": [...]}`), validated strictly
  in Go, with Lexical as the editor and a mapper in between, plus Markdown conversion for the
  connected apps. Task items have stable IDs. *(add-notes)*
- **Autosave with a 1 s debounce**, one request in flight. *(add-notes)*
- **Concurrent note edits are merged**: the last 50 revisions are kept, fields take the sent
  value, content is merged with diff3 over blocks and list items. Presence is polled and kept in
  memory. *(merge-note-edits)*
- **Todo descriptions reuse the note document** with a reduced block set. Projects nest at most
  3 levels, todos 5. Priority is `urgent`/`high`/`normal`/`low`. Ticking a parent ticks its open
  descendants. *(todo-projects)*
- **The inbox is a column on `users`**, not a project flag. *(all-todos-and-inbox)*

## Sharing

- **One `shares` table with a foreign key per resource type**, a generic route
  `/api/shares/{type}/{id}`, and groups as shared objects managed by their admins.
  *(add-sharing-groups-dashboards, add-folder-sharing, add-category-sharing, add-note-sharing, todo-sharing)*
- **Access is resolved first, stores stay owner-scoped.** A handler resolves the viewer's level and
  the real owner, then calls the store with the owner's ID. A handler that forgets this only sees
  the viewer's own data, so it fails closed. *(add-sharing-groups-dashboards)*
- **Public stays `dashboards.is_public`**; only dashboards can be public. *(add-sharing-groups-dashboards)*
- **Per-viewer state lives in separate tables** (for example `note_flags` for pinned and archived).
  *(add-note-sharing)*
- **Content created in someone else's shared item belongs to that item's owner**, with
  `created_by` recording who made it. *(add-folder-sharing, add-category-sharing, add-note-sharing)*

## Connected apps and sync

- **Boardly speaks other apps' APIs** (Karakeep tRPC and REST, Linkwarden, Memos, CalDAV) so their
  existing clients work. Each has its own mux, base URL, auth and error format, and keeps the
  upstream path names. *(karakeep-api, linkwarden-api, memos-api, floccus-sync, todo-caldav)*
- **App tokens are per app** (prefix `bdly_`, stored as a hash) and see only a root folder of the
  favourites tree and, for Karakeep and Memos, all notes or one root category. *(app-tokens, rename-project-to-boardly)*
- **Rules of the favourites tree win over app behaviour**, for example Karakeep's `tags.create` is
  refused because unused tags are removed. *(karakeep-api)*
- **Memos writes are last-write-wins** because its PATCH has no version. *(memos-api)*
- **CalDAV authenticates with a `caldav` app token** as the Basic password (any username) or as a
  Bearer token. Recurring todos stay owned by the client: Boardly blocks done changes on them.
  *(todo-caldav, note-caldav)*

## Export, import and API docs

- **The export is its own versioned document**, defined by separate structs in
  `backend/internal/export`, not by API types, so API changes can't silently change the format.
  The version is raised when older imports couldn't read the new document; the importer reads all
  older versions. *(export-all-data, add-rss-feeds, all-todos-and-inbox)*
- **The import rewrites references through an ID map**, walking JSON and replacing every string
  that is a known source ID, in one transaction (files are written first and left to the orphan
  cleanup on failure). Imported dashboards are never public or default. *(import-boardly-export)*
- **Imported feed items stay private until the feed confirms them**, so a crafted file can't
  inject content other subscribers see. *(add-rss-feeds)*
- **OpenAPI documents are hand-written YAML**, one per API (`boardly`, `karakeep`, `linkwarden`,
  `memos`), checked against the registered routes by a drift test. *(openapi-docs)*

## Frontend and design

- **Themes are `[data-theme]` blocks that redefine CSS variables**, applied before first paint by
  an inline script; colours are checked for contrast by a test. Future colour choices are stored
  as names, not hex values. *(add-theme-switcher, add-notes)*
- **The media player lives in the root layout** with one long-lived `<audio>`, so playback
  continues while navigating. *(add-media-radio)*
- **PWA through a manifest without a service worker**; share target and shortcuts lead to one
  "Save link" page. *(pwa-install, pwa-share-and-shortcuts)*
