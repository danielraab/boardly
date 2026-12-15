-- CalDAV for notes (openspec change note-caldav).
--
-- notes get a UID, unique among the notes of their owner, and a resource
-- name, unique among the owner's notes of one category (or without one).
-- Notes inserted without them get their ID as UID and "<id>.ics" as resource
-- name from the insert trigger. ical_extra holds the iCalendar data stored as
-- received from a client, and journal_date, journal_time and journal_tz the
-- start of a journal (DTSTART), in the shape of a todo's due date.
--
-- A note collection's view depends on the viewer, because shared notes have
-- per-viewer flags. Every change of a note row takes the next value of
-- dav_revisions (from 0040) as its dav_revision, and every change of a
-- viewer's flags as note_flags.dav_revision; a note's revision for a viewer
-- is the higher of the two. A note that leaves a collection leaves a
-- tombstone in it: collection_id is a category ID, 'notes:<owner>' for the
-- owner's notes without a category, or 'shared-notes:<viewer>'. viewer_id is
-- NULL when the removal applies to every viewer, and set when only that
-- viewer lost the note (because they archived it). Tombstones have no
-- foreign key, like todo_dav_tombstones.
--
-- Changes of who may see someone else's notes (shares, group membership, an
-- owner scheduled for deletion, a category moved) raise the
-- notes_dav_share_revision of every user they may affect, which invalidates
-- older sync tokens of their shared collections.
--
-- Triggers don't fire recursively (recursive_triggers is off), and the update
-- triggers also check that dav_revision itself didn't change.

ALTER TABLE notes ADD COLUMN uid TEXT NOT NULL DEFAULT '';
ALTER TABLE notes ADD COLUMN dav_name TEXT NOT NULL DEFAULT '';
ALTER TABLE notes ADD COLUMN ical_extra TEXT;
ALTER TABLE notes ADD COLUMN dav_revision INTEGER NOT NULL DEFAULT 1;
ALTER TABLE notes ADD COLUMN journal_date TEXT;
ALTER TABLE notes ADD COLUMN journal_time TEXT;
ALTER TABLE notes ADD COLUMN journal_tz TEXT;

UPDATE notes SET uid = id, dav_name = id || '.ics';

CREATE UNIQUE INDEX notes_user_uid ON notes (user_id, uid);
CREATE UNIQUE INDEX notes_category_dav_name ON notes (user_id, COALESCE(category_id, ''), dav_name);

ALTER TABLE note_flags ADD COLUMN dav_revision INTEGER NOT NULL DEFAULT 0;
ALTER TABLE note_categories ADD COLUMN dav_revision INTEGER NOT NULL DEFAULT 1;
ALTER TABLE users ADD COLUMN notes_dav_share_revision INTEGER NOT NULL DEFAULT 0;

CREATE TABLE note_dav_tombstones (
	collection_id TEXT NOT NULL,
	viewer_id     TEXT,
	dav_name      TEXT NOT NULL,
	uid           TEXT NOT NULL,
	revision      INTEGER NOT NULL,
	deleted_at    TEXT NOT NULL
);

CREATE INDEX note_dav_tombstones_collection ON note_dav_tombstones (collection_id, revision);
CREATE INDEX note_dav_tombstones_deleted ON note_dav_tombstones (deleted_at);

-- The highest revision of each collection's tombstones that the cleanup
-- removed: sync tokens below it are no longer valid.
CREATE TABLE note_dav_pruned (
	collection_id TEXT PRIMARY KEY,
	revision      INTEGER NOT NULL
);

CREATE TRIGGER notes_dav_insert AFTER INSERT ON notes BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE notes SET dav_revision = (SELECT value FROM dav_revisions),
		uid = CASE WHEN uid = '' THEN id ELSE uid END,
		dav_name = CASE WHEN dav_name = '' THEN id || '.ics' ELSE dav_name END
	WHERE id = NEW.id;
END;

CREATE TRIGGER notes_dav_update AFTER UPDATE ON notes WHEN NEW.dav_revision = OLD.dav_revision BEGIN
	UPDATE dav_revisions SET value = value + 1;
	-- Left its collection, or renamed in it.
	INSERT INTO note_dav_tombstones (collection_id, viewer_id, dav_name, uid, revision, deleted_at)
		SELECT COALESCE(OLD.category_id, 'notes:' || OLD.user_id), NULL, OLD.dav_name, OLD.uid,
			(SELECT value FROM dav_revisions), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE OLD.category_id IS NOT NEW.category_id OR OLD.dav_name <> NEW.dav_name;
	-- In another category, a note shared on its own may leave "Shared notes".
	INSERT INTO note_dav_tombstones (collection_id, viewer_id, dav_name, uid, revision, deleted_at)
		SELECT 'shared-notes:' || v.user_id, v.user_id, OLD.id || '.ics', OLD.uid,
			(SELECT value FROM dav_revisions), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		FROM (SELECT s.user_id FROM shares s WHERE s.note_id = OLD.id AND s.user_id IS NOT NULL
			UNION SELECT m.user_id FROM shares s JOIN user_group_members m ON m.group_id = s.group_id WHERE s.note_id = OLD.id) v
		WHERE OLD.category_id IS NOT NEW.category_id;
	-- Archived by its owner: gone for the owner only.
	INSERT INTO note_dav_tombstones (collection_id, viewer_id, dav_name, uid, revision, deleted_at)
		SELECT COALESCE(NEW.category_id, 'notes:' || NEW.user_id), NEW.user_id, NEW.dav_name, NEW.uid,
			(SELECT value FROM dav_revisions), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE NEW.archived AND NOT OLD.archived;
	UPDATE notes SET dav_revision = (SELECT value FROM dav_revisions) WHERE id = NEW.id;
END;

-- BEFORE, so that the note's shares still exist.
CREATE TRIGGER notes_dav_delete BEFORE DELETE ON notes BEGIN
	UPDATE dav_revisions SET value = value + 1;
	INSERT INTO note_dav_tombstones (collection_id, viewer_id, dav_name, uid, revision, deleted_at)
		VALUES (COALESCE(OLD.category_id, 'notes:' || OLD.user_id), NULL, OLD.dav_name, OLD.uid,
			(SELECT value FROM dav_revisions), strftime('%Y-%m-%dT%H:%M:%fZ', 'now'));
	INSERT INTO note_dav_tombstones (collection_id, viewer_id, dav_name, uid, revision, deleted_at)
		SELECT 'shared-notes:' || v.user_id, v.user_id, OLD.id || '.ics', OLD.uid,
			(SELECT value FROM dav_revisions), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		FROM (SELECT s.user_id FROM shares s WHERE s.note_id = OLD.id AND s.user_id IS NOT NULL
			UNION SELECT m.user_id FROM shares s JOIN user_group_members m ON m.group_id = s.group_id WHERE s.note_id = OLD.id) v;
END;

CREATE TRIGGER note_flags_dav_insert AFTER INSERT ON note_flags BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE note_flags SET dav_revision = (SELECT value FROM dav_revisions)
	WHERE note_id = NEW.note_id AND user_id = NEW.user_id;
	INSERT INTO note_dav_tombstones (collection_id, viewer_id, dav_name, uid, revision, deleted_at)
		SELECT n.category_id, NEW.user_id, n.dav_name, n.uid, (SELECT value FROM dav_revisions), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		FROM notes n WHERE n.id = NEW.note_id AND n.category_id IS NOT NULL AND NEW.archived;
	INSERT INTO note_dav_tombstones (collection_id, viewer_id, dav_name, uid, revision, deleted_at)
		SELECT 'shared-notes:' || NEW.user_id, NEW.user_id, n.id || '.ics', n.uid, (SELECT value FROM dav_revisions), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		FROM notes n WHERE n.id = NEW.note_id AND NEW.archived;
END;

CREATE TRIGGER note_flags_dav_update AFTER UPDATE ON note_flags
WHEN NEW.dav_revision = OLD.dav_revision AND (NEW.pinned <> OLD.pinned OR NEW.archived <> OLD.archived) BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE note_flags SET dav_revision = (SELECT value FROM dav_revisions)
	WHERE note_id = NEW.note_id AND user_id = NEW.user_id;
	INSERT INTO note_dav_tombstones (collection_id, viewer_id, dav_name, uid, revision, deleted_at)
		SELECT n.category_id, NEW.user_id, n.dav_name, n.uid, (SELECT value FROM dav_revisions), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		FROM notes n WHERE n.id = NEW.note_id AND n.category_id IS NOT NULL AND NEW.archived AND NOT OLD.archived;
	INSERT INTO note_dav_tombstones (collection_id, viewer_id, dav_name, uid, revision, deleted_at)
		SELECT 'shared-notes:' || NEW.user_id, NEW.user_id, n.id || '.ics', n.uid, (SELECT value FROM dav_revisions), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		FROM notes n WHERE n.id = NEW.note_id AND NEW.archived AND NOT OLD.archived;
END;

CREATE TRIGGER note_categories_dav_insert AFTER INSERT ON note_categories BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE note_categories SET dav_revision = (SELECT value FROM dav_revisions) WHERE id = NEW.id;
END;

CREATE TRIGGER note_categories_dav_update AFTER UPDATE OF title, color, parent_id ON note_categories
WHEN NEW.dav_revision = OLD.dav_revision BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE note_categories SET dav_revision = (SELECT value FROM dav_revisions) WHERE id = NEW.id;
	-- A category moved below or out of a shared one changes what others see.
	UPDATE users SET notes_dav_share_revision = (SELECT value FROM dav_revisions)
	WHERE OLD.parent_id IS NOT NEW.parent_id AND id IN (
		SELECT s.user_id FROM shares s
			LEFT JOIN notes n ON n.id = s.note_id LEFT JOIN note_categories c ON c.id = s.note_category_id
			WHERE COALESCE(n.user_id, c.user_id) = NEW.user_id AND s.user_id IS NOT NULL
		UNION SELECT m.user_id FROM shares s JOIN user_group_members m ON m.group_id = s.group_id
			LEFT JOIN notes n ON n.id = s.note_id LEFT JOIN note_categories c ON c.id = s.note_category_id
			WHERE COALESCE(n.user_id, c.user_id) = NEW.user_id);
END;

CREATE TRIGGER shares_notes_dav_insert AFTER INSERT ON shares
WHEN NEW.note_id IS NOT NULL OR NEW.note_category_id IS NOT NULL BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE users SET notes_dav_share_revision = (SELECT value FROM dav_revisions)
	WHERE id = NEW.user_id OR id IN (SELECT m.user_id FROM user_group_members m WHERE m.group_id = NEW.group_id);
END;

CREATE TRIGGER shares_notes_dav_update AFTER UPDATE ON shares
WHEN NEW.note_id IS NOT NULL OR NEW.note_category_id IS NOT NULL BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE users SET notes_dav_share_revision = (SELECT value FROM dav_revisions)
	WHERE id IN (NEW.user_id, OLD.user_id)
		OR id IN (SELECT m.user_id FROM user_group_members m WHERE m.group_id IN (NEW.group_id, OLD.group_id));
END;

CREATE TRIGGER shares_notes_dav_delete AFTER DELETE ON shares
WHEN OLD.note_id IS NOT NULL OR OLD.note_category_id IS NOT NULL BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE users SET notes_dav_share_revision = (SELECT value FROM dav_revisions)
	WHERE id = OLD.user_id OR id IN (SELECT m.user_id FROM user_group_members m WHERE m.group_id = OLD.group_id);
END;

CREATE TRIGGER user_group_members_notes_dav_insert AFTER INSERT ON user_group_members BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE users SET notes_dav_share_revision = (SELECT value FROM dav_revisions) WHERE id = NEW.user_id;
END;

CREATE TRIGGER user_group_members_notes_dav_delete AFTER DELETE ON user_group_members BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE users SET notes_dav_share_revision = (SELECT value FROM dav_revisions) WHERE id = OLD.user_id;
END;

-- While an owner is scheduled for deletion, others can't see their notes.
CREATE TRIGGER users_notes_dav_deletion AFTER UPDATE OF delete_after ON users
WHEN OLD.delete_after IS NOT NEW.delete_after BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE users SET notes_dav_share_revision = (SELECT value FROM dav_revisions)
	WHERE id IN (
		SELECT s.user_id FROM shares s
			LEFT JOIN notes n ON n.id = s.note_id LEFT JOIN note_categories c ON c.id = s.note_category_id
			WHERE COALESCE(n.user_id, c.user_id) = NEW.id AND s.user_id IS NOT NULL
		UNION SELECT m.user_id FROM shares s JOIN user_group_members m ON m.group_id = s.group_id
			LEFT JOIN notes n ON n.id = s.note_id LEFT JOIN note_categories c ON c.id = s.note_category_id
			WHERE COALESCE(n.user_id, c.user_id) = NEW.id);
END;
