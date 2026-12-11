package todos

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"boardly/internal/db"
)

// Project is a todo project as the API exposes it.
type Project struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parentId"`
	Title    string  `json:"title"`
	Color    *string `json:"color"`
	Position int     `json:"position"`
	// OpenCount is the number of open todos in the project itself, subtasks
	// included, and TodoCount the number of all its todos.
	OpenCount int       `json:"openCount"`
	TodoCount int       `json:"todoCount"`
	Prefs     Prefs     `json:"prefs"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Prefs are a user's preferences for a project.
type Prefs struct {
	ShowCompleted bool   `json:"showCompleted"`
	View          string `json:"view"`
}

// Views of a project.
const (
	ViewList  = "list"
	ViewBoard = "board"
)

// PrefsPatch lists the preferences to change; nil fields stay as they are.
type PrefsPatch struct {
	ShowCompleted *bool
	View          *string
}

// NewProject is the input of CreateProject.
type NewProject struct {
	Title    string
	Color    *string
	ParentID *string
}

// ProjectPatch lists the fields to change; nil fields stay as they are, and a
// nil inner pointer clears the field. Position is the index among the
// siblings after the move; past the end means last.
type ProjectPatch struct {
	Title    *string
	Color    **string
	ParentID **string
	Position *int
}

// projectSelect reads a project of the user given as the first argument,
// with its counts and that user's preferences.
const projectSelect = `SELECT p.id, p.parent_id, p.title, p.color, p.position,
	(SELECT COUNT(*) FROM todos t WHERE t.project_id = p.id AND t.done = 0),
	(SELECT COUNT(*) FROM todos t WHERE t.project_id = p.id),
	COALESCE(pr.show_completed, 0), COALESCE(pr.view, 'list'), p.created_at, p.updated_at
	FROM todo_projects p
	LEFT JOIN todo_project_prefs pr ON pr.project_id = p.id AND pr.user_id = ?`

func scanProject(row interface{ Scan(...any) error }) (Project, error) {
	var p Project
	var created, updated string
	if err := row.Scan(&p.ID, &p.ParentID, &p.Title, &p.Color, &p.Position, &p.OpenCount, &p.TodoCount,
		&p.Prefs.ShowCompleted, &p.Prefs.View, &created, &updated); err != nil {
		return Project{}, err
	}
	var err error
	if p.CreatedAt, err = parseTime(created); err != nil {
		return Project{}, err
	}
	if p.UpdatedAt, err = parseTime(updated); err != nil {
		return Project{}, err
	}
	return p, nil
}

// Projects returns all of the user's projects, ordered by parent and
// position, top-level projects first.
func (s *Store) Projects(ctx context.Context, userID string) ([]Project, error) {
	rows, err := s.DB.QueryContext(ctx,
		projectSelect+` WHERE p.user_id = ? ORDER BY p.parent_id IS NOT NULL, p.parent_id, p.position, p.id`,
		userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Project returns one of the user's projects, or ErrNotFound.
func (s *Store) Project(ctx context.Context, userID, id string) (Project, error) {
	return project(ctx, s.DB, userID, id)
}

func project(ctx context.Context, q db.Querier, userID, id string) (Project, error) {
	p, err := scanProject(q.QueryRowContext(ctx, projectSelect+` WHERE p.id = ? AND p.user_id = ?`, userID, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	return p, err
}

// projectDepth returns the depth of a project: 1 for a top-level project.
func projectDepth(ctx context.Context, q db.Querier, id string) (int, error) {
	var depth int
	err := q.QueryRowContext(ctx,
		`WITH RECURSIVE up(id, parent_id) AS (
			SELECT id, parent_id FROM todo_projects WHERE id = ?
			UNION ALL
			SELECT p.id, p.parent_id FROM todo_projects p JOIN up ON p.id = up.parent_id
		) SELECT COUNT(*) FROM up`, id).Scan(&depth)
	return depth, err
}

// projectSubtree returns the IDs of a project and its subprojects at every
// depth, and how many levels the subtree has (1 without subprojects).
func projectSubtree(ctx context.Context, q db.Querier, id string) (map[string]bool, int, error) {
	rows, err := q.QueryContext(ctx,
		`WITH RECURSIVE down(id, depth) AS (
			SELECT id, 1 FROM todo_projects WHERE id = ?
			UNION ALL
			SELECT p.id, down.depth + 1 FROM todo_projects p JOIN down ON p.parent_id = down.id
		) SELECT id, depth FROM down`, id)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	ids := map[string]bool{}
	height := 0
	for rows.Next() {
		var sub string
		var depth int
		if err := rows.Scan(&sub, &depth); err != nil {
			return nil, 0, err
		}
		ids[sub] = true
		height = max(height, depth)
	}
	return ids, height, rows.Err()
}

// projectSiblings returns the IDs of the user's projects with the parent, in
// order.
func projectSiblings(ctx context.Context, q db.Querier, userID string, parentID *string) ([]string, error) {
	return queryIDs(ctx, q,
		`SELECT id FROM todo_projects WHERE user_id = ? AND parent_id IS ? ORDER BY position, id`, userID, parentID)
}

func checkColor(color *string) error {
	if color != nil && !Colors[*color] {
		return ErrInvalidProject
	}
	return nil
}

// CreateProject adds a project at the last position among its siblings.
// Errors are ErrInvalidProject.
func (s *Store) CreateProject(ctx context.Context, userID string, n NewProject) (Project, error) {
	title, err := normalizeTitle(n.Title, MaxProjectTitle, false, ErrInvalidProject)
	if err != nil {
		return Project{}, err
	}
	if err := checkColor(n.Color); err != nil {
		return Project{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if n.ParentID != nil {
		if _, err := project(ctx, tx, userID, *n.ParentID); err != nil {
			return Project{}, asInvalid(err, ErrInvalidProject)
		}
		depth, err := projectDepth(ctx, tx, *n.ParentID)
		if err != nil {
			return Project{}, err
		}
		if depth+1 > MaxProjectDepth {
			return Project{}, ErrInvalidProject
		}
	}
	siblings, err := projectSiblings(ctx, tx, userID, n.ParentID)
	if err != nil {
		return Project{}, err
	}
	id := uuid.NewString()
	now := s.now()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO todo_projects (id, user_id, parent_id, title, color, position, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, userID, n.ParentID, title, n.Color, len(siblings), now, now,
	); err != nil {
		return Project{}, err
	}
	p, err := project(ctx, tx, userID, id)
	if err != nil {
		return Project{}, err
	}
	return p, tx.Commit()
}

// UpdateProject changes a project. Moving it takes its subprojects, sections
// and todos with it. Errors are ErrNotFound and ErrInvalidProject.
func (s *Store) UpdateProject(ctx context.Context, userID, id string, patch ProjectPatch) (Project, error) {
	if err := checkPosition(patch.Position); err != nil {
		return Project{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, err
	}
	defer func() { _ = tx.Rollback() }()
	p, err := project(ctx, tx, userID, id)
	if err != nil {
		return Project{}, err
	}
	if patch.Title != nil {
		if p.Title, err = normalizeTitle(*patch.Title, MaxProjectTitle, false, ErrInvalidProject); err != nil {
			return Project{}, err
		}
	}
	if patch.Color != nil {
		if err := checkColor(*patch.Color); err != nil {
			return Project{}, err
		}
		p.Color = *patch.Color
	}
	if patch.ParentID != nil || patch.Position != nil {
		parent := p.ParentID
		if patch.ParentID != nil {
			parent = *patch.ParentID
		}
		if err := s.moveProject(ctx, tx, userID, p, parent, patch.Position); err != nil {
			return Project{}, err
		}
		p.ParentID = parent
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE todo_projects SET title = ?, color = ?, updated_at = ? WHERE id = ?`,
		p.Title, p.Color, s.now(), id,
	); err != nil {
		return Project{}, err
	}
	if p, err = project(ctx, tx, userID, id); err != nil {
		return Project{}, err
	}
	return p, tx.Commit()
}

// moveProject puts p below parent at position, after checking the parent and
// the depth limit, and closes the gap among its old siblings.
func (s *Store) moveProject(ctx context.Context, tx *sql.Tx, userID string, p Project, parent *string, position *int) error {
	if parent != nil {
		subtree, height, err := projectSubtree(ctx, tx, p.ID)
		if err != nil {
			return err
		}
		if subtree[*parent] {
			return ErrInvalidProject
		}
		if _, err := project(ctx, tx, userID, *parent); err != nil {
			return asInvalid(err, ErrInvalidProject)
		}
		depth, err := projectDepth(ctx, tx, *parent)
		if err != nil {
			return err
		}
		if depth+height > MaxProjectDepth {
			return ErrInvalidProject
		}
	}
	if !sameString(parent, p.ParentID) {
		old, err := projectSiblings(ctx, tx, userID, p.ParentID)
		if err != nil {
			return err
		}
		if err := writePositions(ctx, tx, "todo_projects", without(old, p.ID)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE todo_projects SET parent_id = ? WHERE id = ?`, parent, p.ID); err != nil {
			return err
		}
	}
	siblings, err := projectSiblings(ctx, tx, userID, parent)
	if err != nil {
		return err
	}
	return placeAt(ctx, tx, "todo_projects", without(siblings, p.ID), p.ID, position)
}

// DeleteProject deletes a project with its subprojects, sections and todos.
func (s *Store) DeleteProject(ctx context.Context, userID, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	p, err := project(ctx, tx, userID, id)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM todo_projects WHERE id = ?`, id); err != nil {
		return err
	}
	siblings, err := projectSiblings(ctx, tx, userID, p.ParentID)
	if err != nil {
		return err
	}
	if err := writePositions(ctx, tx, "todo_projects", siblings); err != nil {
		return err
	}
	return tx.Commit()
}

// SetPrefs saves the given preferences of the user for one of their projects
// without changing the others or the project's time of last change, and
// returns all of them. An unknown view is ErrInvalidPrefs.
func (s *Store) SetPrefs(ctx context.Context, userID, projectID string, patch PrefsPatch) (Prefs, error) {
	if patch.View != nil && *patch.View != ViewList && *patch.View != ViewBoard {
		return Prefs{}, ErrInvalidPrefs
	}
	if _, err := project(ctx, s.DB, userID, projectID); err != nil {
		return Prefs{}, err
	}
	var prefs Prefs
	err := s.DB.QueryRowContext(ctx,
		`INSERT INTO todo_project_prefs (user_id, project_id, show_completed, view)
		 VALUES (?1, ?2, COALESCE(?3, 0), COALESCE(?4, 'list'))
		 ON CONFLICT (user_id, project_id) DO UPDATE SET
		   show_completed = COALESCE(?3, show_completed), view = COALESCE(?4, view)
		 RETURNING show_completed, view`,
		userID, projectID, patch.ShowCompleted, patch.View,
	).Scan(&prefs.ShowCompleted, &prefs.View)
	if err != nil {
		return Prefs{}, err
	}
	return prefs, nil
}

// asInvalid turns ErrNotFound into invalid; other errors pass through.
func asInvalid(err, invalid error) error {
	if errors.Is(err, ErrNotFound) {
		return invalid
	}
	return err
}
