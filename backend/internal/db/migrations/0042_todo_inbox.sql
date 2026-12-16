-- The inbox and the all-todos view (openspec change all-todos-and-inbox).
--
-- inbox_project_id is one of the user's own todo projects, where todos
-- captured without a project land; deleting the project (or a parent, whose
-- subprojects are deleted with it) clears it. The todos_* columns are the
-- user's switches of the all-todos view on /todos.

ALTER TABLE users ADD COLUMN inbox_project_id TEXT REFERENCES todo_projects (id) ON DELETE SET NULL;
ALTER TABLE users ADD COLUMN todos_include_shared INTEGER NOT NULL DEFAULT 1;
ALTER TABLE users ADD COLUMN todos_show_subtasks INTEGER NOT NULL DEFAULT 1;
ALTER TABLE users ADD COLUMN todos_show_completed INTEGER NOT NULL DEFAULT 0;
