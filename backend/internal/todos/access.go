package todos

import (
	"context"
	"database/sql"
	"errors"

	"boardly/internal/db"
)

// Level is what a viewer may do in a project.
type Level string

// Levels of a project, as the API spells them.
const (
	LevelRead  Level = "read"
	LevelEdit  Level = "edit"
	LevelOwner Level = "owner"
)

// CanEdit reports whether the level allows changing the project's sections
// and todos and adding subprojects.
func (l Level) CanEdit() bool { return l == LevelEdit || l == LevelOwner }

func (l Level) rank() int {
	switch l {
	case LevelRead:
		return 1
	case LevelEdit:
		return 2
	case LevelOwner:
		return 3
	}
	return 0
}

func maxLevel(a, b Level) Level {
	if b.rank() > a.rank() {
		return b
	}
	return a
}

func editLevel(edit bool) Level {
	if edit {
		return LevelEdit
	}
	return LevelRead
}

// Person is a user as others see them: never with an email address.
type Person struct {
	ID   string  `json:"id"`
	Slug string  `json:"slug"`
	Name *string `json:"name"`
}

// Access is what a viewer may do in one project.
type Access struct {
	// OwnerID is the project's owner.
	OwnerID string
	// Level is LevelOwner for the owner, else the highest level of the shares
	// with the viewer, directly or through a group, on the project and on
	// every project above it.
	Level Level
	// Parent is the viewer's level on the project's parent: LevelOwner for
	// the owner, else the highest level of the shares on the projects above
	// it. It is "" for a top-level project, and for the topmost project
	// shared with the viewer.
	Parent Level
}

// CanChange reports whether the viewer may rename, recolour, move or delete
// the project: they own it, or have the level edit on its parent.
func (a Access) CanChange() bool {
	return a.Level == LevelOwner || a.Parent == LevelEdit
}

// viewerShare matches the shares with a viewer, directly or through one of
// their groups. It takes the viewer's ID twice.
const viewerShare = `(s.user_id = ? OR s.group_id IN (SELECT m.group_id FROM user_group_members m WHERE m.user_id = ?))`

// ProjectAccess resolves the viewer's access to the project id. It returns
// ErrNotFound when the project doesn't exist or the viewer has no access to
// it, also while the owner's account is scheduled for deletion.
func (s *Store) ProjectAccess(ctx context.Context, viewerID, id string) (Access, error) {
	return projectAccess(ctx, s.DB, viewerID, id)
}

func projectAccess(ctx context.Context, q db.Querier, viewerID, id string) (Access, error) {
	if viewerID == "" {
		return Access{}, ErrNotFound
	}
	// One recursive query walks from the project to the top and collects,
	// per project on the way, whether a share with the viewer is there and
	// whether one of them is at the level edit.
	rows, err := q.QueryContext(ctx,
		`WITH RECURSIVE up (id, parent_id, depth) AS (
			SELECT id, parent_id, 0 FROM todo_projects WHERE id = ?
			UNION ALL
			SELECT p.id, p.parent_id, up.depth + 1 FROM todo_projects p JOIN up ON p.id = up.parent_id
		 )
		 SELECT p.user_id, p.parent_id IS NOT NULL, o.delete_after IS NOT NULL, up.depth,
		   (SELECT MAX(s.level = 'edit') FROM shares s WHERE s.todo_project_id = up.id AND `+viewerShare+`)
		 FROM up
		 JOIN todo_projects p ON p.id = up.id
		 JOIN users o ON o.id = p.user_id
		 ORDER BY up.depth`, id, viewerID, viewerID)
	if err != nil {
		return Access{}, err
	}
	defer rows.Close()
	var a Access
	found, deleting, hasParent := false, false, false
	for rows.Next() {
		var owner string
		var parent, ownerDeleting bool
		var depth int
		var edit sql.NullBool
		if err := rows.Scan(&owner, &parent, &ownerDeleting, &depth, &edit); err != nil {
			return Access{}, err
		}
		if depth == 0 {
			found, a.OwnerID, deleting, hasParent = true, owner, ownerDeleting, parent
		}
		if !edit.Valid {
			continue
		}
		a.Level = maxLevel(a.Level, editLevel(edit.Bool))
		if depth > 0 {
			a.Parent = maxLevel(a.Parent, editLevel(edit.Bool))
		}
	}
	if err := rows.Err(); err != nil {
		return Access{}, err
	}
	if !found {
		return Access{}, ErrNotFound
	}
	if a.OwnerID == viewerID {
		a.Level, a.Parent = LevelOwner, ""
		if hasParent {
			a.Parent = LevelOwner
		}
		return a, nil
	}
	if deleting || a.Level == "" {
		return Access{}, ErrNotFound
	}
	return a, nil
}

// editable resolves the viewer's access to a project and returns ErrNotFound
// unless they may change its sections and todos.
func editable(ctx context.Context, q db.Querier, viewerID, id string) (Access, error) {
	a, err := projectAccess(ctx, q, viewerID, id)
	if err != nil {
		return Access{}, err
	}
	if !a.Level.CanEdit() {
		return Access{}, ErrNotFound
	}
	return a, nil
}

// sharedProjectsCTE defines shared_projects (id, edit): the projects of
// others shared with the viewer, directly, through a group or through a
// project above them, with edit 1 when their highest level there is edit.
// Owners scheduled for deletion are left out. It takes the viewer's ID three
// times.
const sharedProjectsCTE = `WITH RECURSIVE
	shared_sub (id, edit) AS (
		SELECT s.todo_project_id, s.level = 'edit' FROM shares s
		WHERE s.todo_project_id IS NOT NULL AND ` + viewerShare + `
		UNION ALL
		SELECT p.id, shared_sub.edit FROM todo_projects p JOIN shared_sub ON p.parent_id = shared_sub.id
	),
	shared_projects (id, edit) AS (
		SELECT sub.id, MAX(sub.edit) FROM shared_sub sub
		JOIN todo_projects sp ON sp.id = sub.id JOIN users su ON su.id = sp.user_id
		WHERE sp.user_id <> ? AND su.delete_after IS NULL
		GROUP BY sub.id
	)
`

// ownSharedProjects returns the IDs of the owner's projects that have a
// share of their own or through a project above them.
func ownSharedProjects(ctx context.Context, q db.Querier, ownerID string) (map[string]bool, error) {
	ids, err := queryIDs(ctx, q,
		`WITH RECURSIVE own_shared (id) AS (
			SELECT x.todo_project_id FROM shares x JOIN todo_projects p ON p.id = x.todo_project_id
			WHERE p.user_id = ?
			UNION
			SELECT p.id FROM todo_projects p JOIN own_shared ON p.parent_id = own_shared.id
		 ) SELECT id FROM own_shared`, ownerID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// projectInUse reports whether the project or one of its subprojects has
// shares or open invitations of its own. Only the owner may delete such a
// project, so that nobody else ends a share the owner made.
func projectInUse(ctx context.Context, q db.Querier, id, now string) (bool, error) {
	var used bool
	err := q.QueryRowContext(ctx,
		`WITH RECURSIVE down (id) AS (
			SELECT id FROM todo_projects WHERE id = ?
			UNION ALL
			SELECT p.id FROM todo_projects p JOIN down ON p.parent_id = down.id
		 )
		 SELECT EXISTS (SELECT 1 FROM shares WHERE todo_project_id IN (SELECT id FROM down))
		     OR EXISTS (SELECT 1 FROM invitations WHERE todo_project_id IN (SELECT id FROM down) AND expires_at > ?)`,
		id, now).Scan(&used)
	return used, err
}

// ErrProjectInUse means someone other than the owner tried to delete a
// project with shares or open invitations of its own.
var ErrProjectInUse = errors.New("project in use")
