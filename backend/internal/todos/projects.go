package todos

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"boardly/internal/db"
)

// Project is a todo project as the API exposes it, as one viewer sees it.
type Project struct {
	ID string `json:"id"`
	// ParentID is nil for a top-level project, and for the topmost project
	// shared with a viewer who isn't its owner.
	ParentID *string `json:"parentId"`
	Title    string  `json:"title"`
	Color    *string `json:"color"`
	Position int     `json:"position"`
	// OpenCount is the number of open todos in the project itself, subtasks
	// included, and TodoCount the number of all its todos.
	OpenCount int    `json:"openCount"`
	TodoCount int    `json:"todoCount"`
	Prefs     Prefs  `json:"prefs"`
	Owner     Person `json:"owner"`
	// Level is the viewer's level on the project.
	Level Level `json:"level"`
	// Shared is true for the owner's project that has a share of its own or
	// through a project above it, and always false for others.
	Shared    bool      `json:"shared"`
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

// projectSelect reads a project with its owner, its counts and the
// preferences of the viewer given as the first argument.
const projectSelect = `SELECT p.id, p.parent_id, p.title, p.color, p.position,
	(SELECT COUNT(*) FROM todos t WHERE t.project_id = p.id AND t.done = 0),
	(SELECT COUNT(*) FROM todos t WHERE t.project_id = p.id),
	COALESCE(pr.show_completed, 0), COALESCE(pr.view, 'list'), p.created_at, p.updated_at,
	o.id, o.slug, o.name
	FROM todo_projects p
	JOIN users o ON o.id = p.user_id
	LEFT JOIN todo_project_prefs pr ON pr.project_id = p.id AND pr.user_id = ?`

func scanProject(row interface{ Scan(...any) error }, extra ...any) (Project, error) {
	var p Project
	var created, updated string
	dest := []any{&p.ID, &p.ParentID, &p.Title, &p.Color, &p.Position, &p.OpenCount, &p.TodoCount,
		&p.Prefs.ShowCompleted, &p.Prefs.View, &created, &updated, &p.Owner.ID, &p.Owner.Slug, &p.Owner.Name}
	if err := row.Scan(append(dest, extra...)...); err != nil {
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
// position, top-level projects first. With shared, the projects of others
// shared with the user follow, each owner's together, with ParentID nil for
// the topmost ones.
func (s *Store) Projects(ctx context.Context, userID string, shared bool) ([]Project, error) {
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
		p.Level = LevelOwner
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	own, err := ownSharedProjects(ctx, s.DB, userID)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Shared = own[out[i].ID]
	}
	if !shared {
		return out, nil
	}
	others, err := s.sharedProjects(ctx, userID)
	if err != nil {
		return nil, err
	}
	return append(out, others...), nil
}

// sharedProjectSelect is projectSelect over shared_projects, with the
// viewer's edit flag as the last column.
var sharedProjectSelect = strings.Replace(projectSelect, "o.id, o.slug, o.name\n\tFROM todo_projects p",
	"o.id, o.slug, o.name, sp.edit\n\tFROM shared_projects sp JOIN todo_projects p ON p.id = sp.id", 1)

// sharedProjects returns the projects of others shared with the viewer,
// ordered by owner, then as Projects orders the viewer's own ones, with
// ParentID nil for the topmost ones, which come first within each owner's
// projects.
func (s *Store) sharedProjects(ctx context.Context, viewerID string) ([]Project, error) {
	rows, err := s.DB.QueryContext(ctx, sharedProjectsCTE+sharedProjectSelect+
		` ORDER BY o.slug, o.id, p.parent_id IS NOT NULL, p.parent_id, p.position, p.id`,
		viewerID, viewerID, viewerID, viewerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var edit bool
		p, err := scanProject(rows, &edit)
		if err != nil {
			return nil, err
		}
		p.Level = editLevel(edit)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	in := make(map[string]bool, len(out))
	for _, p := range out {
		in[p.ID] = true
	}
	for i := range out {
		if p := out[i].ParentID; p != nil && !in[*p] {
			out[i].ParentID = nil
		}
	}
	// Keep the owners' order and, within each owner, put the topmost
	// projects first, so that a client can build the trees in one pass.
	owners := map[string]int{}
	for _, p := range out {
		if _, ok := owners[p.Owner.ID]; !ok {
			owners[p.Owner.ID] = len(owners)
		}
	}
	slices.SortStableFunc(out, func(a, b Project) int {
		return cmp.Or(
			cmp.Compare(owners[a.Owner.ID], owners[b.Owner.ID]),
			cmp.Compare(boolRank(a.ParentID != nil), boolRank(b.ParentID != nil)),
		)
	})
	return out, nil
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Project returns a project as the viewer sees it, or ErrNotFound when they
// have no access to it.
func (s *Store) Project(ctx context.Context, viewerID, id string) (Project, error) {
	p, _, err := viewProject(ctx, s.DB, viewerID, id)
	return p, err
}

// viewProject resolves the viewer's access to the project id and returns the
// project as they see it.
func viewProject(ctx context.Context, q db.Querier, viewerID, id string) (Project, Access, error) {
	a, err := projectAccess(ctx, q, viewerID, id)
	if err != nil {
		return Project{}, Access{}, err
	}
	p, err := readProject(ctx, q, viewerID, id, a)
	return p, a, err
}

// readProject reads a project for a viewer whose access is a.
func readProject(ctx context.Context, q db.Querier, viewerID, id string, a Access) (Project, error) {
	var shared bool
	p, err := scanProject(q.QueryRowContext(ctx,
		projectSelect+` WHERE p.id = ?`, viewerID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return Project{}, err
	}
	p.Level = a.Level
	if a.Level == LevelOwner {
		if err := q.QueryRowContext(ctx,
			`WITH RECURSIVE up (id, parent_id) AS (
				SELECT id, parent_id FROM todo_projects WHERE id = ?
				UNION ALL
				SELECT p.id, p.parent_id FROM todo_projects p JOIN up ON p.id = up.parent_id
			 ) SELECT EXISTS (SELECT 1 FROM shares WHERE todo_project_id IN (SELECT id FROM up))`, id,
		).Scan(&shared); err != nil {
			return Project{}, err
		}
		p.Shared = shared
	} else if a.Parent == "" {
		p.ParentID = nil
	}
	return p, nil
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

// CreateProject adds a project at the last position among its siblings. A
// subproject of a project shared with the viewer at the level edit belongs
// to that project's owner. Errors are ErrInvalidProject.
func (s *Store) CreateProject(ctx context.Context, viewerID string, n NewProject) (Project, error) {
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
	ownerID := viewerID
	if n.ParentID != nil {
		parent, err := editable(ctx, tx, viewerID, *n.ParentID)
		if err != nil {
			return Project{}, asInvalid(err, ErrInvalidProject)
		}
		ownerID = parent.OwnerID
		depth, err := projectDepth(ctx, tx, *n.ParentID)
		if err != nil {
			return Project{}, err
		}
		if depth+1 > MaxProjectDepth {
			return Project{}, ErrInvalidProject
		}
	}
	siblings, err := projectSiblings(ctx, tx, ownerID, n.ParentID)
	if err != nil {
		return Project{}, err
	}
	id := uuid.NewString()
	now := s.now()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO todo_projects (id, user_id, parent_id, title, color, position, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, ownerID, n.ParentID, title, n.Color, len(siblings), now, now,
	); err != nil {
		return Project{}, err
	}
	p, _, err := viewProject(ctx, tx, viewerID, id)
	if err != nil {
		return Project{}, err
	}
	return p, tx.Commit()
}

// changeable resolves the viewer's access to the project id and returns
// ErrNotFound unless they may rename, move or delete it.
func changeable(ctx context.Context, q db.Querier, viewerID, id string) (Project, Access, error) {
	p, a, err := viewProject(ctx, q, viewerID, id)
	if err != nil {
		return Project{}, Access{}, err
	}
	if !a.CanChange() {
		return Project{}, Access{}, ErrNotFound
	}
	return p, a, nil
}

// UpdateProject changes a project. Moving it takes its subprojects, sections
// and todos with it. The owner moves a project below another of their
// projects or to the top level; others move it only below a project of the
// same owner on which they have the level edit. Errors are ErrNotFound and
// ErrInvalidProject.
func (s *Store) UpdateProject(ctx context.Context, viewerID, id string, patch ProjectPatch) (Project, error) {
	if err := checkPosition(patch.Position); err != nil {
		return Project{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, err
	}
	defer func() { _ = tx.Rollback() }()
	p, a, err := changeable(ctx, tx, viewerID, id)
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
		// The stored parent: a viewer who isn't the owner always has access
		// to it, since they may change the project.
		var parent *string
		if err := tx.QueryRowContext(ctx, `SELECT parent_id FROM todo_projects WHERE id = ?`, id).Scan(&parent); err != nil {
			return Project{}, err
		}
		p.ParentID = parent
		if patch.ParentID != nil {
			parent = *patch.ParentID
		}
		if err := s.moveProject(ctx, tx, viewerID, a, p, parent, patch.Position); err != nil {
			return Project{}, err
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE todo_projects SET title = ?, color = ?, updated_at = ? WHERE id = ?`,
		p.Title, p.Color, s.now(), id,
	); err != nil {
		return Project{}, err
	}
	if p, _, err = viewProject(ctx, tx, viewerID, id); err != nil {
		return Project{}, err
	}
	return p, tx.Commit()
}

// moveProject puts p, whose owner is a.OwnerID and whose ParentID is the
// stored one, below parent at position, after checking the parent and the
// depth limit, and closes the gap among its old siblings.
func (s *Store) moveProject(ctx context.Context, tx *sql.Tx, viewerID string, a Access, p Project, parent *string, position *int) error {
	if parent == nil && a.Level != LevelOwner {
		return ErrInvalidProject
	}
	if parent != nil {
		subtree, height, err := projectSubtree(ctx, tx, p.ID)
		if err != nil {
			return err
		}
		if subtree[*parent] {
			return ErrInvalidProject
		}
		to, err := projectAccess(ctx, tx, viewerID, *parent)
		if err != nil {
			return asInvalid(err, ErrInvalidProject)
		}
		// The owner moves within their own projects; others only to a
		// project of the same owner on which they have the level edit.
		if to.OwnerID != a.OwnerID || (a.Level != LevelOwner && to.Level != LevelEdit) {
			return ErrInvalidProject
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
		old, err := projectSiblings(ctx, tx, a.OwnerID, p.ParentID)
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
	siblings, err := projectSiblings(ctx, tx, a.OwnerID, parent)
	if err != nil {
		return err
	}
	return placeAt(ctx, tx, "todo_projects", without(siblings, p.ID), p.ID, position)
}

// DeleteProject deletes a project with its subprojects, sections and todos.
// Someone other than the owner can't delete a project that is in use (see
// projectInUse): that returns ErrProjectInUse.
func (s *Store) DeleteProject(ctx context.Context, viewerID, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, a, err := changeable(ctx, tx, viewerID, id)
	if err != nil {
		return err
	}
	if a.Level != LevelOwner {
		used, err := projectInUse(ctx, tx, id, s.now())
		if err != nil {
			return err
		}
		if used {
			return ErrProjectInUse
		}
	}
	var parent *string
	if err := tx.QueryRowContext(ctx, `SELECT parent_id FROM todo_projects WHERE id = ?`, id).Scan(&parent); err != nil {
		return err
	}
	// CalDAV tokens whose root project goes away are revoked, so that the
	// scope never widens to all projects.
	now := s.now()
	if _, err := tx.ExecContext(ctx,
		`WITH RECURSIVE down (id) AS (
			SELECT id FROM todo_projects WHERE id = ?1
			UNION ALL
			SELECT p.id FROM todo_projects p JOIN down ON p.parent_id = down.id
		 )
		 UPDATE app_tokens SET revoked_at = ?2
		 WHERE app = 'caldav' AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?2)
		   AND root_project_id IN (SELECT id FROM down)`, id, now,
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM todo_projects WHERE id = ?`, id); err != nil {
		return err
	}
	siblings, err := projectSiblings(ctx, tx, a.OwnerID, parent)
	if err != nil {
		return err
	}
	if err := writePositions(ctx, tx, "todo_projects", siblings); err != nil {
		return err
	}
	return tx.Commit()
}

// SetPrefs saves the given preferences of the viewer for a project they have
// access to, without changing the others or the project's time of last
// change, and returns all of them. An unknown view is ErrInvalidPrefs.
func (s *Store) SetPrefs(ctx context.Context, viewerID, projectID string, patch PrefsPatch) (Prefs, error) {
	if patch.View != nil && *patch.View != ViewList && *patch.View != ViewBoard {
		return Prefs{}, ErrInvalidPrefs
	}
	if _, err := projectAccess(ctx, s.DB, viewerID, projectID); err != nil {
		return Prefs{}, err
	}
	var prefs Prefs
	err := s.DB.QueryRowContext(ctx,
		`INSERT INTO todo_project_prefs (user_id, project_id, show_completed, view)
		 VALUES (?1, ?2, COALESCE(?3, 0), COALESCE(?4, 'list'))
		 ON CONFLICT (user_id, project_id) DO UPDATE SET
		   show_completed = COALESCE(?3, show_completed), view = COALESCE(?4, view)
		 RETURNING show_completed, view`,
		viewerID, projectID, patch.ShowCompleted, patch.View,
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
