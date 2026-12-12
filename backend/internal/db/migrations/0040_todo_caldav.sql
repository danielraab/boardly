-- CalDAV for todos (openspec change todo-caldav).
--
-- todos get a UID, unique among the todos of the project's owner (owner_id,
-- which never changes: todos only move between projects of one owner), and a
-- resource name, unique in the project. ical_extra holds the iCalendar data
-- stored as received from a client, ical_priority the client's raw PRIORITY,
-- and recurring whether ical_extra has an RRULE or RDATE.
--
-- Every change to a todo takes the next value of dav_revisions as its
-- dav_revision, through the triggers below, so that the web app, the API,
-- imports and every cascade count alike. A todo that leaves a project (deleted,
-- moved out or renamed) leaves a tombstone in it. Tombstones have no foreign
-- key: a cascade from a deleted project would remove them or fail, and the
-- daily cleanup removes those of projects that are gone. Triggers don't fire
-- recursively (recursive_triggers is off), and the update trigger also checks
-- that dav_revision itself didn't change.
--
-- app_tokens get the app caldav and root_project_id. SQLite can't change a
-- CHECK constraint, so the table is rebuilt like in 0021. No other table
-- references app_tokens.

CREATE TABLE dav_revisions (
	id    INTEGER PRIMARY KEY CHECK (id = 1),
	value INTEGER NOT NULL
);

INSERT INTO dav_revisions (id, value) VALUES (1, 1);

ALTER TABLE todos ADD COLUMN owner_id TEXT NOT NULL DEFAULT '';
ALTER TABLE todos ADD COLUMN uid TEXT NOT NULL DEFAULT '';
ALTER TABLE todos ADD COLUMN dav_name TEXT NOT NULL DEFAULT '';
ALTER TABLE todos ADD COLUMN ical_extra TEXT;
ALTER TABLE todos ADD COLUMN ical_priority INTEGER;
ALTER TABLE todos ADD COLUMN recurring INTEGER NOT NULL DEFAULT 0;
ALTER TABLE todos ADD COLUMN dav_revision INTEGER NOT NULL DEFAULT 1;

UPDATE todos SET
	owner_id = (SELECT user_id FROM todo_projects WHERE todo_projects.id = todos.project_id),
	uid = id,
	dav_name = id || '.ics';

CREATE UNIQUE INDEX todos_owner_uid ON todos (owner_id, uid);
CREATE UNIQUE INDEX todos_project_dav_name ON todos (project_id, dav_name);
CREATE INDEX todos_project_dav_revision ON todos (project_id, dav_revision);

ALTER TABLE todo_projects ADD COLUMN dav_revision INTEGER NOT NULL DEFAULT 1;
-- dav_pruned is the highest revision of the project's tombstones that the
-- cleanup removed: sync tokens below it are no longer valid.
ALTER TABLE todo_projects ADD COLUMN dav_pruned INTEGER NOT NULL DEFAULT 0;

CREATE TABLE todo_dav_tombstones (
	project_id TEXT NOT NULL,
	dav_name   TEXT NOT NULL,
	uid        TEXT NOT NULL,
	revision   INTEGER NOT NULL,
	deleted_at TEXT NOT NULL
);

CREATE INDEX todo_dav_tombstones_project ON todo_dav_tombstones (project_id, revision);
CREATE INDEX todo_dav_tombstones_deleted ON todo_dav_tombstones (deleted_at);

CREATE TRIGGER todos_dav_insert AFTER INSERT ON todos BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE todos SET dav_revision = (SELECT value FROM dav_revisions) WHERE id = NEW.id;
END;

CREATE TRIGGER todos_dav_update AFTER UPDATE ON todos WHEN NEW.dav_revision = OLD.dav_revision BEGIN
	UPDATE dav_revisions SET value = value + 1;
	INSERT INTO todo_dav_tombstones (project_id, dav_name, uid, revision, deleted_at)
		SELECT OLD.project_id, OLD.dav_name, OLD.uid, (SELECT value FROM dav_revisions), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE OLD.project_id <> NEW.project_id OR OLD.dav_name <> NEW.dav_name;
	UPDATE todos SET dav_revision = (SELECT value FROM dav_revisions) WHERE id = NEW.id;
END;

CREATE TRIGGER todos_dav_delete AFTER DELETE ON todos BEGIN
	UPDATE dav_revisions SET value = value + 1;
	INSERT INTO todo_dav_tombstones (project_id, dav_name, uid, revision, deleted_at)
		VALUES (OLD.project_id, OLD.dav_name, OLD.uid, (SELECT value FROM dav_revisions), strftime('%Y-%m-%dT%H:%M:%fZ', 'now'));
END;

CREATE TRIGGER todo_projects_dav_update AFTER UPDATE OF title, color, parent_id, position ON todo_projects
WHEN NEW.dav_revision = OLD.dav_revision BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE todo_projects SET dav_revision = (SELECT value FROM dav_revisions) WHERE id = NEW.id;
END;

CREATE TRIGGER todo_projects_dav_insert AFTER INSERT ON todo_projects BEGIN
	UPDATE dav_revisions SET value = value + 1;
	UPDATE todo_projects SET dav_revision = (SELECT value FROM dav_revisions) WHERE id = NEW.id;
END;

CREATE TABLE app_tokens_new (
	id               TEXT PRIMARY KEY,
	user_id          TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	name             TEXT NOT NULL,
	app              TEXT NOT NULL CHECK (app IN ('karakeep', 'linkwarden', 'memos', 'caldav')),
	root_id          TEXT REFERENCES favourite_nodes (id) ON DELETE SET NULL,
	token_hash       BLOB NOT NULL UNIQUE,
	prefix           TEXT NOT NULL,
	created_at       TEXT NOT NULL,
	last_used_at     TEXT,
	expires_at       TEXT,
	revoked_at       TEXT,
	note_scope       TEXT NOT NULL DEFAULT 'none' CHECK (note_scope IN ('all', 'category', 'none')),
	root_category_id TEXT REFERENCES note_categories (id) ON DELETE SET NULL,
	include_shared   INTEGER NOT NULL DEFAULT 0,
	root_project_id  TEXT REFERENCES todo_projects (id) ON DELETE SET NULL
);

INSERT INTO app_tokens_new (id, user_id, name, app, root_id, token_hash, prefix, created_at, last_used_at, expires_at, revoked_at, note_scope, root_category_id, include_shared)
SELECT id, user_id, name, app, root_id, token_hash, prefix, created_at, last_used_at, expires_at, revoked_at, note_scope, root_category_id, include_shared FROM app_tokens ORDER BY rowid;
DROP TABLE app_tokens;
ALTER TABLE app_tokens_new RENAME TO app_tokens;

CREATE INDEX app_tokens_user ON app_tokens (user_id, created_at);
CREATE INDEX app_tokens_root ON app_tokens (root_id);
CREATE INDEX app_tokens_root_category ON app_tokens (root_category_id);
CREATE INDEX app_tokens_root_project ON app_tokens (root_project_id);
