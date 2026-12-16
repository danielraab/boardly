package todos

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"boardly/internal/db"
)

// ListedProject is a project of OpenTodos or AllTodos, with the viewer's
// level on it.
type ListedProject struct {
	ID       string
	ParentID *string
	Title    string
	Position int
	Level    Level
}

// ListedTodo is a todo of OpenTodos or AllTodos, with the position of its
// section, -1 for a todo without a section (for ordering across sections). AllTodos also sets the number of
// its direct subtasks and of the done ones among them.
type ListedTodo struct {
	Todo
	SectionPosition  int `json:"sectionPosition"`
	SubtaskCount     int `json:"subtaskCount"`
	SubtaskDoneCount int `json:"subtaskDoneCount"`
}

// extraScan scans a row's leading columns into the destinations its caller
// gives and the remaining ones into extra.
type extraScan struct {
	row   interface{ Scan(...any) error }
	extra []any
}

func (e extraScan) Scan(dest ...any) error {
	return e.row.Scan(append(dest, e.extra...)...)
}

// OpenTodos returns the project id and, with subprojects, every project
// below it, parents before their subprojects and siblings by position, each
// with the viewer's level on it, and the open todos of those projects. It
// returns ErrNotFound when the project doesn't exist or the viewer has no
// access to it. Done todos are filtered out in SQL.
func (s *Store) OpenTodos(ctx context.Context, viewerID, id string, subprojects bool) ([]ListedProject, []ListedTodo, error) {
	a, err := projectAccess(ctx, s.DB, viewerID, id)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.DB.QueryContext(ctx,
		`WITH RECURSIVE down (id, depth) AS (
			SELECT id, 0 FROM todo_projects WHERE id = ?
			UNION ALL
			SELECT p.id, down.depth + 1 FROM todo_projects p JOIN down ON p.parent_id = down.id WHERE ?
		 )
		 SELECT p.id, p.parent_id, p.title, p.position,
		   (SELECT MAX(s.level = 'edit') FROM shares s WHERE s.todo_project_id = p.id AND `+viewerShare+`)
		 FROM down JOIN todo_projects p ON p.id = down.id
		 ORDER BY down.depth, p.position, p.id`, id, subprojects, viewerID, viewerID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var found []ListedProject
	levels := map[string]Level{}
	for rows.Next() {
		var p ListedProject
		var edit sql.NullBool
		if err := rows.Scan(&p.ID, &p.ParentID, &p.Title, &p.Position, &edit); err != nil {
			return nil, nil, err
		}
		// A subproject has at least its parent's level, and more with a
		// share of its own at the level edit.
		switch {
		case p.ID == id:
			p.Level = a.Level
		case a.Level == LevelOwner:
			p.Level = LevelOwner
		default:
			p.Level = levels[*p.ParentID]
			if edit.Valid {
				p.Level = maxLevel(p.Level, editLevel(edit.Bool))
			}
		}
		if p.ID == id && a.Parent == "" {
			// The topmost project shared with the viewer shows no parent.
			p.ParentID = nil
		}
		levels[p.ID] = p.Level
		found = append(found, p)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	rows.Close()
	projects := orderProjects(found, id)

	args := make([]any, len(projects))
	for i, p := range projects {
		args[i] = p.ID
	}
	todoRows, err := s.DB.QueryContext(ctx,
		`SELECT `+todoColumns+`, COALESCE(s.position, -1) FROM todos t `+todoJoins+
			` LEFT JOIN todo_sections s ON s.id = t.section_id
		 WHERE t.done = 0 AND t.project_id IN (?`+strings.Repeat(", ?", len(args)-1)+`)`, args...)
	if err != nil {
		return nil, nil, err
	}
	defer todoRows.Close()
	todos := []ListedTodo{}
	for todoRows.Next() {
		var t ListedTodo
		if t.Todo, err = scanTodo(extraScan{todoRows, []any{&t.SectionPosition}}); err != nil {
			return nil, nil, err
		}
		todos = append(todos, t)
	}
	return projects, todos, todoRows.Err()
}

// orderProjects puts projects, which come parents first and siblings by
// position, into depth-first order from the project root.
func orderProjects(projects []ListedProject, root string) []ListedProject {
	children := map[string][]ListedProject{}
	var top ListedProject
	for _, p := range projects {
		if p.ID == root {
			top = p
		} else if p.ParentID != nil {
			children[*p.ParentID] = append(children[*p.ParentID], p)
		}
	}
	out := make([]ListedProject, 0, len(projects))
	var walk func(p ListedProject)
	walk = func(p ListedProject) {
		out = append(out, p)
		for _, c := range children[p.ID] {
			walk(c)
		}
	}
	walk(top)
	return out
}

// RecentlyCompleted is how long done todos stay in the all-todos list with
// recent.
const RecentlyCompleted = 7 * 24 * time.Hour

// AllTodos returns the projects the viewer owns and, with shared, the
// projects shared with them, in depth-first order with the own projects
// first, each with the viewer's level, and the todos of those projects: the
// open ones, and with recent also those completed within RecentlyCompleted
// before now, each with its subtask counts.
func (s *Store) AllTodos(ctx context.Context, viewerID string, shared, recent bool) ([]ListedProject, []ListedTodo, error) {
	found, err := s.Projects(ctx, viewerID, shared)
	if err != nil {
		return nil, nil, err
	}
	listed := make([]ListedProject, len(found))
	for i, p := range found {
		listed[i] = ListedProject{ID: p.ID, ParentID: p.ParentID, Title: p.Title, Position: p.Position, Level: p.Level}
	}
	projects := orderForest(listed)
	todos := []ListedTodo{}
	if len(projects) == 0 {
		return projects, todos, nil
	}
	args := make([]any, len(projects))
	for i, p := range projects {
		args[i] = p.ID
	}
	query := `SELECT ` + todoColumns + `, COALESCE(s.position, -1),
		  (SELECT COUNT(*) FROM todos c WHERE c.parent_id = t.id),
		  (SELECT COUNT(*) FROM todos c WHERE c.parent_id = t.id AND c.done = 1)
		 FROM todos t ` + todoJoins + ` LEFT JOIN todo_sections s ON s.id = t.section_id
		 WHERE t.project_id IN (?` + strings.Repeat(", ?", len(args)-1) + `)`
	if recent {
		// completed_at is always stored in db.TimeFormat, so comparing the
		// text compares the times.
		query += ` AND (t.done = 0 OR t.completed_at >= ?)`
		args = append(args, db.FormatTime(s.Now().Add(-RecentlyCompleted)))
	} else {
		query += ` AND t.done = 0`
	}
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t ListedTodo
		if t.Todo, err = scanTodo(extraScan{rows, []any{&t.SectionPosition, &t.SubtaskCount, &t.SubtaskDoneCount}}); err != nil {
			return nil, nil, err
		}
		todos = append(todos, t)
	}
	return projects, todos, rows.Err()
}

// orderForest puts projects, which come with every project after its parent
// and siblings by position, into depth-first order. Projects without a parent
// in the list are roots, in the order they come.
func orderForest(projects []ListedProject) []ListedProject {
	in := make(map[string]bool, len(projects))
	for _, p := range projects {
		in[p.ID] = true
	}
	children := map[string][]ListedProject{}
	var roots []ListedProject
	for _, p := range projects {
		if p.ParentID != nil && in[*p.ParentID] {
			children[*p.ParentID] = append(children[*p.ParentID], p)
		} else {
			roots = append(roots, p)
		}
	}
	out := make([]ListedProject, 0, len(projects))
	var walk func(p ListedProject)
	walk = func(p ListedProject) {
		out = append(out, p)
		for _, c := range children[p.ID] {
			walk(c)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return out
}
