-- Todo board (openspec change todo-board). view is the user's choice between
-- the list and the board view of a project.

ALTER TABLE todo_project_prefs ADD COLUMN view TEXT NOT NULL DEFAULT 'list' CHECK (view IN ('list', 'board'));
