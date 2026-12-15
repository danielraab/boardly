-- Todos (openspec change todo-projects). Projects nest up to 3 levels and
-- todos up to 5; the store enforces both. Every todo, subtasks included,
-- carries its project and section, so that queries by project or section need
-- no recursive query; the store keeps them equal to the top-level ancestor's.
-- position is a dense index among siblings: projects with the same parent,
-- sections of a project, and todos with the same project, parent and, at the
-- top level, section. Deleting a section deletes its todos in the store, so
-- section_id needs no cascade of its own. todo_project_prefs holds each user's
-- preferences for a project.

CREATE TABLE todo_projects (
	id         TEXT PRIMARY KEY,
	user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	parent_id  TEXT REFERENCES todo_projects (id) ON DELETE CASCADE,
	title      TEXT NOT NULL,
	color      TEXT,
	position   INTEGER NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX todo_projects_user_parent ON todo_projects (user_id, parent_id, position);
CREATE INDEX todo_projects_parent ON todo_projects (parent_id);

CREATE TABLE todo_sections (
	id         TEXT PRIMARY KEY,
	project_id TEXT NOT NULL REFERENCES todo_projects (id) ON DELETE CASCADE,
	title      TEXT NOT NULL,
	position   INTEGER NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX todo_sections_project ON todo_sections (project_id, position);

CREATE TABLE todos (
	id           TEXT PRIMARY KEY,
	project_id   TEXT NOT NULL REFERENCES todo_projects (id) ON DELETE CASCADE,
	section_id   TEXT REFERENCES todo_sections (id),
	parent_id    TEXT REFERENCES todos (id) ON DELETE CASCADE,
	title        TEXT NOT NULL,
	description  TEXT,
	priority     TEXT NOT NULL DEFAULT 'normal',
	due_date     TEXT,
	due_time     TEXT,
	due_tz       TEXT,
	done         INTEGER NOT NULL DEFAULT 0,
	completed_at TEXT,
	position     INTEGER NOT NULL,
	version      INTEGER NOT NULL DEFAULT 1,
	created_at   TEXT NOT NULL,
	updated_at   TEXT NOT NULL,
	CHECK (priority IN ('urgent', 'high', 'normal', 'low')),
	CHECK (due_time IS NOT NULL OR due_tz IS NULL),
	CHECK (due_date IS NOT NULL OR due_time IS NULL)
);

CREATE INDEX todos_project_section ON todos (project_id, section_id, parent_id, position);
CREATE INDEX todos_parent ON todos (parent_id);
CREATE INDEX todos_section ON todos (section_id) WHERE section_id IS NOT NULL;

CREATE TABLE todo_project_prefs (
	user_id        TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
	project_id     TEXT NOT NULL REFERENCES todo_projects (id) ON DELETE CASCADE,
	show_completed INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, project_id)
);

CREATE INDEX todo_project_prefs_project ON todo_project_prefs (project_id);
