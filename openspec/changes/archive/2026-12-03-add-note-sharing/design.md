## Context

See `proposal.md` for the motivation, and the `note-sharing` and `sharing` specs for the behaviour.

`shares` and `invitations` (migration `0030_sharing.sql`) already have a `note_id` column, and the generic `/api/shares/{type}/{id}` routes take a `shares.Kind`. `add-folder-sharing` set the pattern this change follows: resolve access first, then call the owner-scoped store as the owner.

The notes store is owner-scoped: `Note`, `Notes`, `SaveNote` and `DeleteNote` take `userID` and filter on `user_id`. `notes.Scope` limits connected apps to all notes or one category subtree. `pinned` and `archived` are columns of `notes`, part of the version, the kept versions and the three-way merge. Presence (`internal/presence`) is an in-memory map keyed by note ID. Attachments belong to a user, and a note's content may only refer to attachments of the note's owner.

This is the first of two changes. The second shares categories as subtrees and adds shared notes to widgets.

## Goals / Non-Goals

**Goals:**
- Share single notes at `read` and `edit` with the existing share dialog, invitations and "Shared with me" page.
- Reuse the owner-scoped store, so a handler that forgets the access check finds nothing.
- Pinned and archived per person, without changing the note's version or the merge.
- Shared notes on `/notes`, in the editor with presence and merging, and optionally in Karakeep and Memos.

**Non-Goals:**
- Sharing categories, and access through a category (second change).
- Shared notes in note widgets or note list, recent and selected notes widgets (second change).
- Creating notes for someone else, and "Added by" on notes. With single-note shares, only the owner creates notes. `created_by` comes with category sharing.
- Showing who made which change, or the note's history.
- Public notes outside public dashboards.

## Decisions

### Access is resolved first, then the owner-scoped store runs

A new `notes.Access(ctx, q, viewerID, noteID)` returns `(ownerID, level)`:

1. Load `user_id` of the note without a user filter. When it is the viewer, the level is `owner`.
2. Otherwise one query takes the highest `level` of the `shares` rows with `note_id = ?` and `user_id = viewer` or `group_id` in the viewer's groups. The owner must not be scheduled for deletion (`users.deletion_scheduled_at IS NULL`), as for dashboards and folders.
3. No row means `ErrNotFound`.

Handlers then call the store with `ownerID`:

| Operation | Needs |
|---|---|
| `GET /api/notes/{id}`, presence | `read` |
| `PATCH` with only `pinned`/`archived` | `read` (own flags) |
| `PATCH` with title, icon, colour, content | `edit` |
| `PATCH` with `categoryId` | `owner` (else 400 `invalid_note`) |
| `DELETE`, shares, invitations | `owner` |
| `POST /api/attachments?noteId=` | `edit` |

Every other refusal answers 404 `not_found`. `categoryId` answers 400, because the field is valid in itself and an editor knows the note exists. An image icon from an editor fails the existing "image of the same user" check, which now runs against the owner, so it gives 400 `invalid_note` with no extra code.

Alternatives: a second store for shared notes would copy every query. Checking `shares` inside every store method would scatter the rule and change the store's signature everywhere.

### Per-person flags in `note_flags`

```sql
CREATE TABLE note_flags (
	note_id  TEXT NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
	user_id  TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	pinned   INTEGER NOT NULL DEFAULT 0,
	archived INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (note_id, user_id)
);
```

Only people other than the owner get rows. The owner's flags stay on `notes`, so versions, merge, the Memos and Karakeep mapping, the export and the widgets stay unchanged for the owner. A `PATCH` from someone else splits the body: `pinned`/`archived` are upserted into `note_flags` and need no version, and the rest goes through `SaveNote` as the owner, when anything is left. When only flags were sent, the response carries the current note with `merge` `null`. Rows aren't removed when a share is removed. They have no effect without access and apply again when access comes back, which matches the spec and avoids cleaning up on every group change.

Alternatives: flags for everyone in `note_flags`, including the owner, would mean moving the owner's flags out of `notes`, rewriting versions, merge, export and import, and the connected apps. Flags kept on the client would be lost between devices.

### Listing: own notes plus shared notes

`GET /api/notes?include=shared` runs the existing owner query and a second query:

```
notes n
  JOIN (shares matching viewer and their groups, MAX(level)) s ON s.note_id = n.id
  JOIN users o ON o.id = n.user_id AND o.deletion_scheduled_at IS NULL
  LEFT JOIN note_flags f ON f.note_id = n.id AND f.user_id = viewer
  LEFT JOIN note_categories c ON c.id = n.category_id
```

It returns the viewer's flags, `categoryTitle` from `c.title`, `categoryId` `null`, `owner` and `level`. The two lists are merged in the existing order. Without `include=shared` the endpoint is unchanged, so widget settings, the note widget and other existing users of `GET /api/notes` keep seeing only own notes. `shared` for the owner's notes comes from `EXISTS (SELECT 1 FROM shares WHERE note_id = n.id)`.

### Side panel and address

"Shared with me" and its owners are built on the client from the listing's `owner` field. The address uses `?category=shared` and `&owner=<slug>`, because slugs are stable and readable, and an owner's ID isn't needed anywhere else on the page. Counts follow the same filter as the grid, with the viewer's archived flag.

### Editor and cards

The editor page reads `level` from the note. `read` makes the title, icon, colour and content editors read-only, using the read-only mode the `version_conflict` state already has. `edit` hides the "Own image" tab and the category picker. The header row gets a "Shared by <name> · Can edit" line. Cards get a share icon, using the same lucide icon as shared folders, with a tooltip. Read-only cards don't start inline editing, and their checkboxes are disabled.

Presence needs only the access check: each record already stores the display name of the session that sent it, and the registry is keyed by note ID, so records of several people meet in one list.

### Shares and invitations get the type `note`

`shares.KindNote` maps to `note_id`. Its resolver checks that the caller owns the note and supplies the display title for invitations and the email. Migration `0035_note_sharing.sql` adds:

```sql
CREATE UNIQUE INDEX shares_note_user  ON shares (note_id, user_id)  WHERE note_id IS NOT NULL AND user_id IS NOT NULL;
CREATE UNIQUE INDEX shares_note_group ON shares (note_id, group_id) WHERE note_id IS NOT NULL AND group_id IS NOT NULL;
CREATE UNIQUE INDEX invitations_note_email ON invitations (note_id, email) WHERE note_id IS NOT NULL;
CREATE INDEX shares_note ON shares (note_id) WHERE note_id IS NOT NULL;
```

and `note_flags`. Accepting answers with `noteId`, and the invitation page redirects to `/notes/<id>`. The mail templates get a note variant in en and de.

### Attachments uploaded for a shared note

`POST /api/attachments?noteId=` runs `Access` and stores the file with `user_id = ownerID`. The content validation already requires attachments of the note's owner, so nothing else changes. The attachment counts against the owner and is cleaned up by the owner's rules. Keeping the uploader as owner would need validation, references and cleanup across users, for no benefit to the note.

### Connected apps

`app_tokens` gets `include_shared INTEGER NOT NULL DEFAULT 0`. `notes.Scope` gets `IncludeShared bool` and `ViewerID`. `ScopedNotes` and `ScopedNote` add the shared query with the viewer's flags, and the apps' write paths route through `Access`:

- Karakeep `updateBookmark` and Memos `PATCH memo`: flags (`favourited`/`archived`, `pinned`/`state`) go to `note_flags`, and text or title needs `edit`.
- Delete, and attaching an attachment of the token owner to a shared note: not found.
- Create: unchanged, always the token owner's note.

Memos `creator` stays `users/<token owner>`, because MoeMemos fetches the creator and Boardly answers `users/{id}` only for the token owner.

### Export and import

The export reads the user's own notes from `notes`, which already holds changes and attachments from editors. `note_flags` is listed as left out on purpose in the export's table coverage test, together with `app_tokens.include_shared`, which is already covered by app tokens being left out. The format version stays. The import creates own notes and is unaffected.

### API documentation

`boardly.yaml` gets the type `note` in the share and invitation paths and schemas, `include=shared`, `owner`, `level`, `shared`, `categoryTitle`, `noteId` on attachment upload, `includeShared` on app tokens, and `notes` in shared-with-me. The Memos and Karakeep documents describe the apps' wire format, which doesn't change.

## Risks / Trade-offs

- [An editor fills the owner's storage with attachments] → The level is the owner's choice, the per-file limit applies, and the owner can lower or remove the share and delete unused attachments.
- [The share icon's tooltip and `owner` show a person's name and slug to people they shared with] → This matches shared dashboards and folders. Email addresses are never shown.
- [The category title can reveal something about the owner's organisation] → Only the title of the note's own category is shown, never its path, which the user chose.
- [Memos shows shared memos as written by the token's owner] → MoeMemos can't resolve other users. The web app shows the real owner.
- [Adding a photo in MoeMemos to a shared memo fails, because MoeMemos uploads the attachment for the token owner first] → Documented as a limit. Photos can be added to shared notes in the web app.
- [Concurrent edits by several people in one paragraph keep both versions] → This is the existing conflict behaviour, now more likely. The editor's message names it.
- [`GET /api/notes?include=shared` runs a second query] → It is indexed by `shares_user`, `shares_group` and `shares_note`, and the result is small.

## Migration Plan

1. `0035_note_sharing.sql` adds indexes, `note_flags` and `app_tokens.include_shared`. No note is shared until someone shares it, and existing tokens keep their behaviour.
2. Rollback: deploy the previous version. It rejects the share type `note` with 404 and ignores `note_flags` and `include_shared`. Existing note shares stay in the table without effect.
