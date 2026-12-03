-- Note sharing (openspec change add-note-sharing). shares and invitations
-- already have note_id; this adds the indexes that allow one share per user
-- and group and one open invitation per address. note_flags holds the pinned
-- and archived flags of people a note is shared with; the owner's flags stay on
-- notes. Rows are kept when access ends, so they apply again when it returns.
-- include_shared lets a Karakeep or Memos token also reach shared notes.

CREATE UNIQUE INDEX shares_note_user ON shares (note_id, user_id) WHERE note_id IS NOT NULL AND user_id IS NOT NULL;
CREATE UNIQUE INDEX shares_note_group ON shares (note_id, group_id) WHERE note_id IS NOT NULL AND group_id IS NOT NULL;
CREATE INDEX shares_note ON shares (note_id) WHERE note_id IS NOT NULL;
CREATE UNIQUE INDEX invitations_note_email ON invitations (note_id, email) WHERE note_id IS NOT NULL;

CREATE TABLE note_flags (
	note_id  TEXT NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
	user_id  TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	pinned   INTEGER NOT NULL DEFAULT 0,
	archived INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (note_id, user_id)
);

CREATE INDEX note_flags_user ON note_flags (user_id);

ALTER TABLE app_tokens ADD COLUMN include_shared INTEGER NOT NULL DEFAULT 0;
