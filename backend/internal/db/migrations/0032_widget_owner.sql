-- Widget owners (openspec change add-dashboard-editing). Every widget gets an
-- owner: content widgets the user who added them, sections always the
-- dashboard's owner. Deleting the owner's account deletes their widgets.
-- added_version is the layout version that added the widget, so a save can
-- tell widgets the saver has seen from ones added in the meantime. SQLite
-- can't add a NOT NULL column with a foreign key, hence the rebuild as in
-- 0008. Renaming the new table also renames its self-reference.

PRAGMA defer_foreign_keys = ON;

CREATE TABLE dashboard_widgets_new (
	id            TEXT PRIMARY KEY,
	dashboard_id  TEXT NOT NULL REFERENCES dashboards (id) ON DELETE CASCADE,
	parent_id     TEXT,
	kind          TEXT NOT NULL,
	position      INTEGER NOT NULL,
	width         INTEGER NOT NULL CHECK (width BETWEEN 1 AND 12),
	config        TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(config)),
	owner_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	added_version INTEGER NOT NULL DEFAULT 0,
	UNIQUE (id, dashboard_id),
	FOREIGN KEY (parent_id, dashboard_id) REFERENCES dashboard_widgets_new (id, dashboard_id) ON DELETE CASCADE
);

INSERT INTO dashboard_widgets_new (id, dashboard_id, parent_id, kind, position, width, config, owner_id, added_version)
	SELECT w.id, w.dashboard_id, w.parent_id, w.kind, w.position, w.width, w.config, d.user_id, 0
	FROM dashboard_widgets w JOIN dashboards d ON d.id = w.dashboard_id;

DROP TABLE dashboard_widgets;
ALTER TABLE dashboard_widgets_new RENAME TO dashboard_widgets;

CREATE INDEX dashboard_widgets_parent ON dashboard_widgets (dashboard_id, parent_id, position);
CREATE INDEX dashboard_widgets_owner ON dashboard_widgets (owner_id);
