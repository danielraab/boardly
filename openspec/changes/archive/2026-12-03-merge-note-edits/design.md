## Context

A note has a `version`. `PATCH /api/notes/{id}` must name the current version, or it gets `version_conflict`. The web editor (`useAutosave`) then stops saving and turns read-only. Cards and the note widget send a full `content` with the version they show when a checkbox is ticked, so a tick on a card while the note is open in the editor locks the editor. Memos and Karakeep read the current note and update it at the current version, so their changes always win.

All note changes go through `notes.Store.UpdateNote` (one `UPDATE … WHERE version = ?`). The content is a validated JSON document of top-level blocks (`notes.Doc`, `notes.Block`). Only task items have stable IDs. The server runs as a single process with SQLite.

The next roadmap step, sharing notes and categories, brings several editors per note. The options considered were atomic task toggles, a three-way merge, and a CRDT (Yjs). A CRDT needs websockets and either a Yjs implementation in Go or a sidecar, and it competes with the canonical JSON document that the title, Markdown, attachment references and the connected apps rely on. This change does the three-way merge and presence by polling, for a single user. Sharing builds on it.

## Goals / Non-Goals

**Goals:**
- A save from an earlier version merges instead of failing, and typed text is never lost.
- Ticks, edits of different blocks and edits of different list items merge cleanly.
- An editor learns within about 15 seconds that the note is open or was changed elsewhere, and takes the change over when it has nothing pending.
- Old clients and connected apps keep working unchanged.

**Non-Goals:**
- Real-time collaboration, cursors of others, or websockets.
- Merging text inside the same paragraph or list item.
- A version history in the app. The kept versions could become one later.
- Sharing notes. That comes in the next change, which uses the presence names.

## Decisions

### `version` becomes the base, no new field

`PATCH` already sends "the version the change is based on". Base equal to current behaves as before, so Memos, Karakeep and old tabs are unaffected. A base that is kept triggers the merge. Anything else, older than kept or newer than current, stays 409.

Alternative: a separate `baseVersion`. That gives two fields with the same meaning and needs a rule for when they disagree.

### Kept versions: `note_revisions`, the last 50, written in `UpdateNote`

A migration adds `note_revisions(note_id REFERENCES notes ON DELETE CASCADE, version, sent, title, icon_symbol, icon_image_id, color, category_id, content, pinned, archived, PRIMARY KEY(note_id, version, sent))`. `sent = 1` rows hold the content a merged save sent (see below). `UpdateNote` inserts the row it is about to replace and deletes rows with `version <= new_version - 51` in the same transaction. Because every writer goes through `UpdateNote`, the web app, Memos, Karakeep and later sharing are all covered. Creating a note keeps nothing, because the current version lives in `notes`. `category_id` in a revision is plain text without a foreign key, so deleting a category doesn't need to touch revisions. Only `content` is read from a revision, since fields aren't merged against a base (see below).

Why 50: the editor moves its base forward every time it is idle (see below), so a base is normally only a few versions old. 50 also covers a tab left with pending changes while other tabs save many times. Storage is bounded per note.

Alternative: the client sends the base content. That needs no table, but it doubles the request size, and the server would have to trust a base it can't check.

### Fields: the sent value wins

`useAutosave`, cards and the widget send only fields that changed. A sent field is therefore a change by mine. Fields not sent keep their current value. This is a correct 3-way result for every field except "both changed the same field", where the latest save wins. For a title or colour that is acceptable, and it needs no base for fields. Pinned and archived behave the same way.

Alternative: a 3-way merge per field, marking conflicts. There is no good way to keep two titles side by side, so the result would be the same.

### Content: diff3 over blocks, then over list items

A new file `notes/merge.go` holds pure functions `MergeDoc(base, theirs, mine Doc, marker []Inline) (Doc, bool)`.

1. Canonicalise each block, using its JSON from the `Doc` types, which is deterministic, to compare blocks for equality.
2. Compute LCS matchings base→mine and base→theirs (Myers or plain DP, since documents are small), and walk them like `diff3` into stable chunks and changed chunks.
3. For each changed chunk:
   - only one side changed it → take that side;
   - both changed it the same way → take it once;
   - one side removed it and the other changed it → keep the changed blocks;
   - both inserted at the same place (base empty) → theirs, then mine;
   - base, theirs and mine are one `list` block each, with the same style → `mergeItems`;
   - otherwise → theirs, then the marker paragraph, then mine, and report a conflict.
4. `mergeItems` repeats the procedure over items. Task items are matched by ID; others go through LCS on the canonical item. For one item changed on both sides, `checked`, `content` and the nested list each merge 3-way. A nested list changed on both sides recurses. Different `content` on both sides keeps both items, theirs first, without a marker. Mine's copy loses its ID.
5. The merged document goes through the existing validation and normalisation. Duplicate or missing task IDs get new ones by the existing rule, and attachment references follow as for any save.

The marker is a paragraph with one italic text run. Its language comes from `Accept-Language` (`de` or else `en`). The handler passes the marker to the store, so the store stays free of HTTP.

Alternatives: merging inline text by characters (brittle with marks and links, and hard to explain), or always keeping both whole documents (noisy).

### Autosave bases and `baseSent`

`useAutosave` keeps `base = {version, sent}` apart from `saved` (the last server response).

- Every save sends `version: base.version` and `baseSent: base.sent`.
- After a successful save with nothing pending, the editor takes over the saved note (it differs from the editor's content only when a merge happened), and `base = {saved.version, sent: false}`.
- With changes made during the save, the editor keeps its content, and `base = {saved.version, sent: saved.merge != null}`.

Why `baseSent`: keeping the old base while typing on looks right, but it breaks. If save 1 (based on B) was merged into M1 and the user keeps typing in the same paragraph, the next save compares B, M1 (which holds save 1's text) and save 2's text. They all differ, so the result is a false conflict. The right base for save 2 is what save 1 sent. When a save is merged, the server keeps the sent content as a row of `note_revisions` with `sent = 1` for the new version. `baseSent: true` selects that row and falls back to the version itself when no such row exists. Without a merge, the stored content equals the sent content, because the client generates task IDs itself, so no extra row is needed.

`version_conflict` now only happens when the base is more than 50 versions back. The existing read-only flow stays for that case.

Taking over into Lexical: the editor converts the new document, finds the top-level block that holds the selection by its index and canonical JSON, and restores the selection inside it when that block is unchanged. Otherwise the cursor goes to the end of the block at the same index, or to the end of the content. The existing path for loading a note is reused, so this is the only new editor logic.

### Presence: polling, in memory

`POST /api/notes/{id}/presence {clientId}` stores `(noteID, clientID) → {userID, firstSeen, lastSeen}` in a mutex-guarded map in a small `presence` package. It answers `{version, others}`, where `others` lists the client IDs seen within 30 s, other than the caller, with the user's display name. A janitor goroutine, or lazy cleanup on every call, drops entries older than 30 s. `DELETE …/presence/{clientId}` is sent with `keepalive` when the editor closes.

The editor polls every 15 s while `document.visibilityState === "visible"`. A hidden tab therefore drops out after 30 s, and it still merges correctly when it saves later. The `version` in the answer drives taking over when the editor is idle.

Alternatives: SSE or websockets. They are faster, but they add long-lived connections and proxy issues for a hint that tolerates 15 s. Polling fits the single-process deployment, and sharing can upgrade it later without changing the client contract much.

The note owner check is the same one `GET /api/notes/{id}` uses. With sharing, the next change widens it to "has access" and returns other users' names.

### Response shape

`merge` is added to the `PATCH` response only (`null | "clean" | "conflicts"`). The `Note` type and the other endpoints are unchanged. In `boardly.yaml` it is an `allOf` of `Note` and `{merge}`.

## Risks / Trade-offs

- [The editor's JSON is not byte-stable, so unchanged blocks look changed and produce false conflicts] → Compare canonical server-side JSON after validation and normalisation, and test a Lexical round trip. A false "change" on both sides with equal content still merges cleanly.
- [False conflicts or duplicated text when the user keeps typing during a merged save] → `baseSent` uses what that save sent as the base. The tests cover typing during a merged save.
- [The marker text is stored in the document in one language] → Accepted. It is ordinary text that the user deletes after resolving the conflict.
- [Same-field changes lose silently (title, colour)] → Accepted. These are rare, deliberate edits, and presence warns that the note is open elsewhere.
- [Storage: up to 50 copies per note] → Notes are small, under the document size limit. Revisions are deleted with the note and left out of the export.
- [Presence lost on restart] → It reappears within 15 s.
- [Merge cost] → LCS on documents with a few hundred blocks at most runs once per save. It is negligible.

## Migration Plan

- The migration creates `note_revisions`. Existing notes start without kept versions, so their first stale save after the deploy still gets 409 until versions accumulate. That is the same behaviour as today.
- Rollback: older binaries ignore the table and the `merge` field. Clients built for this change still work against an older server, which answers 409 as before.

## Open Questions

- None blocking. The retention of 50 versions can be tuned after real use.
