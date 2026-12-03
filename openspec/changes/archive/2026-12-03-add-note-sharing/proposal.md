## Why

Dashboards and favourites folders can be shared, but notes can't. Households and teams keep lists and plans as notes (groceries, packing lists, meeting notes) and want to read and change them together. Presence and merging already let one person edit a note in several places at once, so several people can now edit the same note safely. This is the first of two note-sharing changes: it shares single notes. Sharing whole categories, and showing shared notes in widgets, follow in a second change.

## What Changes

- The owner of a note can share it with a group they belong to, or invite an email address to it, at the level `read` or `edit`. This uses the existing share dialog, invitations and `/api/shares/{type}/{id}` routes with the new type `note`.
- People with `read` can open the note, see its content, attachments and category title, and use presence. People with `edit` can also change the title, icon (symbols only), colour and content, tick tasks and add attachments. The category, the shares and deleting the note stay with the owner. Changes from several people are merged as changes from several tabs are today.
- Pinned and archived become per person for shared notes. The owner's flags stay on the note. Everyone else the note is shared with has their own flags, which don't change the note, its version or its time of last change.
- People the note is shared with see only its category's title, never the owner's category tree, icon or colour.
- Attachments added by an editor belong to the note's owner, as the content rules already require. The upload takes the note's ID for that.
- `/notes` shows shared notes: "All notes" and "Archived" include them, marked with a share icon whose tooltip names the owner. The side panel gets a "Shared with me" root entry with one entry per owner below it. New notes are always the user's own.
- The owner's own shared notes show a share icon too, and the editor menu gets "Share note" for the owner.
- The "Shared with me" page lists shared notes in a "Notes" section. Invitations, the invitation email and the invitation page support notes.
- Karakeep and Memos tokens get the setting "Include notes shared with me" (`includeShared`, off by default). With it on, the app also sees notes shared with the token's owner, with the same levels and the user's own flags. Nothing is ever created in, or deleted from, someone else's notes through a token.
- While the note owner's account is scheduled for deletion, their shared notes are hidden from others, as their dashboards and folders are.
- Note widgets, the note list, recent notes and selected notes widgets keep offering only the widget owner's own notes. Shared notes in widgets come with the second change.

## Capabilities

### New Capabilities

- `note-sharing`: access to shared notes, what each level allows, per-person pinned and archived flags, the category title, attachments added by editors, and shared notes on `/notes` and in the editor.

### Modified Capabilities

- `sharing`: note shares and their API, the share dialog for notes, notes on the "Shared with me" page, and hidden notes of accounts scheduled for deletion.
- `invitations`: invitations to notes, their email, preview, accepting and the invitation page.
- `notes`: the notes API answers people a note is shared with, `GET /api/notes?include=shared`, the share icon on cards, the shared mode of the editor page, and per-person pinning and archiving.
- `note-categories`: the "Shared with me" entries in the side panel, and the category badge of shared notes.
- `note-presence`: presence is open to everyone with access to the note and names other people.
- `note-attachments`: uploading an attachment for a shared note as its owner.
- `app-tokens`: the `includeShared` setting of Karakeep and Memos tokens and the scope it adds.
- `data-export`: the user's flags on notes shared with them are left out.

## Impact

- **Backend:** migration `0035_note_sharing.sql` adds the partial unique indexes for note shares and invitations and a table `note_flags (note_id, user_id, pinned, archived)` for the flags of people other than the owner. A `notes.Access` resolves a note's owner and the viewer's level. The notes, presence and attachment handlers call the owner-scoped store as the owner after checking it. `shares` and `invitations` accept the type `note`. `GET /api/shared-with-me` gets `notes`. The Karakeep and Memos note stores add shared notes when the token has `includeShared`.
- **API:** `/api/shares/note/{id}` and `/api/shares/note/{id}/invitations` (the generic routes with a new type), `GET /api/notes?include=shared`, `owner`, `level`, `shared` and `categoryTitle` on notes, `noteId` on `POST /api/attachments`, `includeShared` on app tokens, and `notes` in `GET /api/shared-with-me`. Invitation preview, list and accept get the type `note`. `boardly.yaml` documents all of it. `memos.yaml` and `karakeep.yaml` don't change, because the apps' request and response shapes stay the same. Existing shapes only gain fields.
- **Frontend:** shared notes on `/notes` (side panel entries, share icon, owner tooltip), the shared mode of the editor page, "Share note" in the editor menu, the share dialog and "Shared with me" page for notes, the note invitation on the invitation page, the "Include notes shared with me" checkbox in the token dialogs, and en and de translations.
- **Export and import:** the export format stays at its version. A user's export contains their own notes, as they are now, including changes others made and attachments others added. It contains nothing from notes shared with them, and not their flags on such notes. Note shares and invitations are left out, like all shares. The import is unaffected.
- **Connected apps:** unchanged for tokens without `includeShared`. With it, Memos lists shared memos with the token owner as `creator`, because MoeMemos only knows its own user.
