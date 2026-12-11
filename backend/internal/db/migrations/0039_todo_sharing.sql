-- Todo sharing (openspec change todo-sharing). shares and invitations get
-- todo_project_id. SQLite can't change a CHECK constraint, so both tables are
-- rebuilt: create the new table, copy the rows with explicit column lists,
-- drop the old one, rename, and recreate every index. No table, trigger or
-- view refers to shares or invitations, so the rebuild needs no change to
-- foreign key enforcement, and the rows it copies keep their references.
--
-- todos.created_by records who created a todo: the project's owner, or someone
-- the project is shared with at the level edit. It becomes NULL when that
-- account is deleted; the todo stays the owner's. Existing todos were all
-- created by their project's owner.

CREATE TABLE shares_new (
	id                  TEXT PRIMARY KEY,
	owner_id            TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	dashboard_id        TEXT REFERENCES dashboards (id) ON DELETE CASCADE,
	note_id             TEXT REFERENCES notes (id) ON DELETE CASCADE,
	note_category_id    TEXT REFERENCES note_categories (id) ON DELETE CASCADE,
	favourite_folder_id TEXT REFERENCES favourite_nodes (id) ON DELETE CASCADE,
	todo_project_id     TEXT REFERENCES todo_projects (id) ON DELETE CASCADE,
	user_id             TEXT REFERENCES users (id) ON DELETE CASCADE,
	group_id            TEXT REFERENCES user_groups (id) ON DELETE CASCADE,
	level               TEXT NOT NULL CHECK (level IN ('read', 'edit')),
	created_at          TEXT NOT NULL,
	CHECK ((dashboard_id IS NOT NULL) + (note_id IS NOT NULL) + (note_category_id IS NOT NULL) + (favourite_folder_id IS NOT NULL) + (todo_project_id IS NOT NULL) = 1),
	CHECK ((user_id IS NOT NULL) + (group_id IS NOT NULL) = 1)
);

INSERT INTO shares_new (id, owner_id, dashboard_id, note_id, note_category_id, favourite_folder_id, user_id, group_id, level, created_at)
SELECT id, owner_id, dashboard_id, note_id, note_category_id, favourite_folder_id, user_id, group_id, level, created_at FROM shares;

DROP TABLE shares;
ALTER TABLE shares_new RENAME TO shares;

CREATE UNIQUE INDEX shares_dashboard_user ON shares (dashboard_id, user_id) WHERE dashboard_id IS NOT NULL AND user_id IS NOT NULL;
CREATE UNIQUE INDEX shares_dashboard_group ON shares (dashboard_id, group_id) WHERE dashboard_id IS NOT NULL AND group_id IS NOT NULL;
CREATE INDEX shares_user ON shares (user_id) WHERE user_id IS NOT NULL;
CREATE INDEX shares_group ON shares (group_id) WHERE group_id IS NOT NULL;
CREATE INDEX shares_owner ON shares (owner_id);
CREATE UNIQUE INDEX shares_folder_user ON shares (favourite_folder_id, user_id) WHERE favourite_folder_id IS NOT NULL AND user_id IS NOT NULL;
CREATE UNIQUE INDEX shares_folder_group ON shares (favourite_folder_id, group_id) WHERE favourite_folder_id IS NOT NULL AND group_id IS NOT NULL;
CREATE UNIQUE INDEX shares_note_user ON shares (note_id, user_id) WHERE note_id IS NOT NULL AND user_id IS NOT NULL;
CREATE UNIQUE INDEX shares_note_group ON shares (note_id, group_id) WHERE note_id IS NOT NULL AND group_id IS NOT NULL;
CREATE INDEX shares_note ON shares (note_id) WHERE note_id IS NOT NULL;
CREATE UNIQUE INDEX shares_category_user ON shares (note_category_id, user_id) WHERE note_category_id IS NOT NULL AND user_id IS NOT NULL;
CREATE UNIQUE INDEX shares_category_group ON shares (note_category_id, group_id) WHERE note_category_id IS NOT NULL AND group_id IS NOT NULL;
CREATE INDEX shares_category ON shares (note_category_id) WHERE note_category_id IS NOT NULL;
CREATE UNIQUE INDEX shares_project_user ON shares (todo_project_id, user_id) WHERE todo_project_id IS NOT NULL AND user_id IS NOT NULL;
CREATE UNIQUE INDEX shares_project_group ON shares (todo_project_id, group_id) WHERE todo_project_id IS NOT NULL AND group_id IS NOT NULL;
CREATE INDEX shares_project ON shares (todo_project_id) WHERE todo_project_id IS NOT NULL;

CREATE TABLE invitations_new (
	id                  TEXT PRIMARY KEY,
	inviter_id          TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	email               TEXT NOT NULL,
	token_hash          TEXT,
	locale              TEXT NOT NULL,
	dashboard_id        TEXT REFERENCES dashboards (id) ON DELETE CASCADE,
	note_id             TEXT REFERENCES notes (id) ON DELETE CASCADE,
	note_category_id    TEXT REFERENCES note_categories (id) ON DELETE CASCADE,
	favourite_folder_id TEXT REFERENCES favourite_nodes (id) ON DELETE CASCADE,
	todo_project_id     TEXT REFERENCES todo_projects (id) ON DELETE CASCADE,
	group_id            TEXT REFERENCES user_groups (id) ON DELETE CASCADE,
	level               TEXT CHECK (level IN ('read', 'edit')),
	role                TEXT CHECK (role IN ('admin', 'member')),
	created_at          TEXT NOT NULL,
	expires_at          TEXT NOT NULL,
	CHECK ((dashboard_id IS NOT NULL) + (note_id IS NOT NULL) + (note_category_id IS NOT NULL) + (favourite_folder_id IS NOT NULL) + (todo_project_id IS NOT NULL) + (group_id IS NOT NULL) = 1),
	CHECK ((group_id IS NOT NULL) = (role IS NOT NULL)),
	CHECK ((group_id IS NULL) = (level IS NOT NULL))
);

INSERT INTO invitations_new (id, inviter_id, email, token_hash, locale, dashboard_id, note_id, note_category_id, favourite_folder_id, group_id, level, role, created_at, expires_at)
SELECT id, inviter_id, email, token_hash, locale, dashboard_id, note_id, note_category_id, favourite_folder_id, group_id, level, role, created_at, expires_at FROM invitations;

DROP TABLE invitations;
ALTER TABLE invitations_new RENAME TO invitations;

CREATE UNIQUE INDEX invitations_dashboard_email ON invitations (dashboard_id, email) WHERE dashboard_id IS NOT NULL;
CREATE UNIQUE INDEX invitations_group_email ON invitations (group_id, email) WHERE group_id IS NOT NULL;
CREATE UNIQUE INDEX invitations_token ON invitations (token_hash) WHERE token_hash IS NOT NULL;
CREATE INDEX invitations_email ON invitations (email);
CREATE INDEX invitations_expires ON invitations (expires_at);
CREATE UNIQUE INDEX invitations_folder_email ON invitations (favourite_folder_id, email) WHERE favourite_folder_id IS NOT NULL;
CREATE UNIQUE INDEX invitations_note_email ON invitations (note_id, email) WHERE note_id IS NOT NULL;
CREATE UNIQUE INDEX invitations_category_email ON invitations (note_category_id, email) WHERE note_category_id IS NOT NULL;
CREATE UNIQUE INDEX invitations_project_email ON invitations (todo_project_id, email) WHERE todo_project_id IS NOT NULL;

ALTER TABLE todos ADD COLUMN created_by TEXT REFERENCES users (id) ON DELETE SET NULL;
UPDATE todos SET created_by = (SELECT user_id FROM todo_projects WHERE todo_projects.id = todos.project_id);
CREATE INDEX todos_created_by ON todos (created_by) WHERE created_by IS NOT NULL;
