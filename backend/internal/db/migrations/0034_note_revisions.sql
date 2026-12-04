-- Earlier versions of notes, kept as the base for merging a save made from an
-- earlier version (openspec change merge-note-edits). sent = 0 rows are the
-- versions a change replaced; sent = 1 rows are the content a merged save sent,
-- for the version that save produced. Only the newest 50 versions per note are
-- kept. category_id has no foreign key, so deleting a category leaves them be.

CREATE TABLE note_revisions (
	note_id       TEXT NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
	version       INTEGER NOT NULL,
	sent          INTEGER NOT NULL DEFAULT 0,
	title         TEXT,
	icon_symbol   TEXT,
	icon_image_id TEXT,
	color         TEXT,
	category_id   TEXT,
	content       TEXT NOT NULL,
	pinned        INTEGER NOT NULL DEFAULT 0,
	archived      INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (note_id, version, sent)
);
