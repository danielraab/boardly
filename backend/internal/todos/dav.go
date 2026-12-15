package todos

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"boardly/internal/db"
	"boardly/internal/notes"
)

// The store's side of CalDAV (see the caldav-api spec): projects as
// collections, todos as resources named by their dav_name, and the changes
// since a revision. Revisions and tombstones are written by triggers (see
// migration 0040).

// TombstoneAge is how long removed resources are remembered for sync.
const TombstoneAge = 30 * 24 * time.Hour

// Errors of the CalDAV operations.
var (
	// ErrReadOnly means a write in a project the viewer can only read.
	ErrReadOnly = errors.New("read-only project")
	// ErrInvalidParent means a parent that isn't a todo of the collection,
	// a cycle, or a todo deeper than MaxTodoDepth.
	ErrInvalidParent = errors.New("invalid parent")
	// ErrForeignOwner means a move to a project of another owner.
	ErrForeignOwner = errors.New("project of another owner")
	// ErrDestinationExists means a move onto an existing resource without
	// overwriting.
	ErrDestinationExists = errors.New("destination exists")
)

// UIDConflictError means a new resource whose UID another todo of the owner
// already has, which the write can't move. ProjectID and DavName name that
// todo's resource; they are empty when it is outside the viewer's scope.
type UIDConflictError struct {
	ProjectID string
	DavName   string
}

func (e *UIDConflictError) Error() string { return "uid conflict" }

// DavScope is the project scope of a CalDAV token: all of the viewer's
// projects, or RootProjectID with its subprojects, and with IncludeShared the
// projects shared with the viewer.
type DavScope struct {
	RootProjectID *string
	IncludeShared bool
}

// DavCollection is a project as a CalDAV collection.
type DavCollection struct {
	ID      string
	OwnerID string
	// DisplayName is the titles of the project and its ancestors within the
	// scope, from the top, joined with " / ", and the owner's name for a
	// project of someone else.
	DisplayName string
	Color       *string
	// Order is the project's place in a depth-first walk of the scope.
	Order int
	Level Level
	// CTag is the highest revision of the project, its ancestors, its todos
	// and its tombstones; Pruned the highest revision of removed tombstones.
	CTag   int64
	Pruned int64
}

// DavCollections returns the collections of the viewer's scope in their
// order.
func (s *Store) DavCollections(ctx context.Context, viewerID string, scope DavScope) ([]DavCollection, error) {
	projects, err := s.Projects(ctx, viewerID, scope.IncludeShared)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Project, len(projects))
	for _, p := range projects {
		byID[p.ID] = p
	}
	// inScope: own projects below the root (or all), and shared ones.
	inScope := map[string]bool{}
	if scope.RootProjectID != nil {
		root, ok := byID[*scope.RootProjectID]
		if !ok || root.Level != LevelOwner {
			return []DavCollection{}, nil
		}
	}
	for _, p := range projects {
		if p.Level != LevelOwner {
			inScope[p.ID] = scope.IncludeShared
			continue
		}
		if scope.RootProjectID == nil {
			inScope[p.ID] = true
			continue
		}
		for id := p.ID; ; {
			if id == *scope.RootProjectID {
				inScope[p.ID] = true
				break
			}
			parent := byID[id].ParentID
			if parent == nil {
				break
			}
			id = *parent
		}
	}
	revisions, err := projectRevisions(ctx, s.DB, projects)
	if err != nil {
		return nil, err
	}
	// Depth-first order: roots of the scope in the list's order, children by
	// position.
	children := map[string][]Project{}
	var roots []Project
	for _, p := range projects {
		if !inScope[p.ID] {
			continue
		}
		if p.ParentID != nil && inScope[*p.ParentID] {
			children[*p.ParentID] = append(children[*p.ParentID], p)
		} else {
			roots = append(roots, p)
		}
	}
	out := []DavCollection{}
	var walk func(p Project, path []string)
	walk = func(p Project, path []string) {
		path = append(slices.Clip(path), p.Title)
		name := strings.Join(path, " / ")
		if p.Level != LevelOwner {
			owner := p.Owner.Slug
			if p.Owner.Name != nil && strings.TrimSpace(*p.Owner.Name) != "" {
				owner = *p.Owner.Name
			}
			name += " (" + owner + ")"
		}
		rev := revisions[p.ID]
		ctag := rev.max
		// Ancestors' titles are part of the name.
		for parent := p.ParentID; parent != nil; parent = byID[*parent].ParentID {
			ctag = max(ctag, revisions[*parent].project)
		}
		out = append(out, DavCollection{
			ID: p.ID, OwnerID: p.Owner.ID, DisplayName: name, Color: p.Color, Order: len(out),
			Level: p.Level, CTag: ctag, Pruned: rev.pruned,
		})
		kids := children[p.ID]
		slices.SortStableFunc(kids, func(a, b Project) int { return cmp.Compare(a.Position, b.Position) })
		for _, c := range kids {
			walk(c, path)
		}
	}
	for _, r := range roots {
		walk(r, nil)
	}
	return out, nil
}

// DavCollection returns the collection of the project id, or ErrNotFound
// when it isn't in the viewer's scope.
func (s *Store) DavCollection(ctx context.Context, viewerID string, scope DavScope, id string) (DavCollection, error) {
	all, err := s.DavCollections(ctx, viewerID, scope)
	if err != nil {
		return DavCollection{}, err
	}
	for _, c := range all {
		if c.ID == id {
			return c, nil
		}
	}
	return DavCollection{}, ErrNotFound
}

type projectRevision struct {
	project, max, pruned int64
}

// projectRevisions returns the revisions of the projects: their own, the
// highest among them, their todos and tombstones, and the pruned one.
func projectRevisions(ctx context.Context, q db.Querier, projects []Project) (map[string]projectRevision, error) {
	out := make(map[string]projectRevision, len(projects))
	if len(projects) == 0 {
		return out, nil
	}
	args := make([]any, len(projects))
	for i, p := range projects {
		args[i] = p.ID
	}
	rows, err := q.QueryContext(ctx,
		`SELECT p.id, p.dav_revision, p.dav_pruned,
		   COALESCE((SELECT MAX(t.dav_revision) FROM todos t WHERE t.project_id = p.id), 0),
		   COALESCE((SELECT MAX(x.revision) FROM todo_dav_tombstones x WHERE x.project_id = p.id), 0)
		 FROM todo_projects p WHERE p.id IN (?`+strings.Repeat(", ?", len(args)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var r projectRevision
		var todos, tombs int64
		if err := rows.Scan(&id, &r.project, &r.pruned, &todos, &tombs); err != nil {
			return nil, err
		}
		r.max = max(r.project, todos, tombs)
		out[id] = r
	}
	return out, rows.Err()
}

// DavTodos returns every todo of a project, parents before their subtasks.
// It doesn't check access: the caller resolved the collection.
func (s *Store) DavTodos(ctx context.Context, projectID string) ([]Todo, error) {
	return scanTodos(s.DB.QueryContext(ctx, todoSelect+` WHERE t.project_id = ?
		ORDER BY t.parent_id IS NOT NULL, t.position, t.dav_name`, projectID))
}

// DavTodo returns the todo of a project with the resource name, or
// ErrNotFound.
func (s *Store) DavTodo(ctx context.Context, projectID, name string) (Todo, error) {
	return davTodoByName(ctx, s.DB, projectID, name)
}

func davTodoByName(ctx context.Context, q db.Querier, projectID, name string) (Todo, error) {
	t, err := scanTodo(q.QueryRowContext(ctx, todoSelect+` WHERE t.project_id = ? AND t.dav_name = ?`, projectID, name))
	if errors.Is(err, sql.ErrNoRows) {
		return Todo{}, ErrNotFound
	}
	return t, err
}

// DavChanges returns the todos of a project changed after the revision
// since, and the names of the resources removed after it that don't exist
// again.
func (s *Store) DavChanges(ctx context.Context, projectID string, since int64) ([]Todo, []string, error) {
	changed, err := scanTodos(s.DB.QueryContext(ctx, todoSelect+` WHERE t.project_id = ? AND t.dav_revision > ?
		ORDER BY t.dav_revision`, projectID, since))
	if err != nil {
		return nil, nil, err
	}
	removed, err := queryIDs(ctx, s.DB,
		`SELECT x.dav_name FROM todo_dav_tombstones x
		 WHERE x.project_id = ?1 AND x.revision > ?2
		   AND NOT EXISTS (SELECT 1 FROM todos t WHERE t.project_id = ?1 AND t.dav_name = x.dav_name)
		 GROUP BY x.dav_name ORDER BY MAX(x.revision)`, projectID, since)
	if err != nil {
		return nil, nil, err
	}
	return changed, removed, nil
}

// DavInput is a todo as a CalDAV client sent it, mapped to Boardly's fields.
type DavInput struct {
	UID          string
	Title        string
	Description  *notes.Doc
	Priority     string
	ICalPriority *int
	Due          *Due
	Done         bool
	// CompletedAt is the client's completion time; nil is the time of the
	// request, or the stored one for a todo that stays done.
	CompletedAt *time.Time
	ParentUID   *string
	// SectionID is the client's X-BOARDLY-SECTION; an unknown one is no
	// section.
	SectionID *string
	// Status is the client's X-STATUS, trimmed, or nil when it is missing or
	// empty: the title of the section, which decides when it differs from
	// the current section's title (see davPlace).
	Status *string
	// Extra is the calendar data stored as received.
	Extra *string
}

// DavPut creates or replaces the todo with the resource name in a project,
// or moves the todo of the owner with the same UID there. inScope reports
// whether a project is in the viewer's scope. check gets the current todo
// of the resource, nil when there is none, and can stop the write with an
// error of its own (a failed precondition). It returns the stored todo and
// whether it was created. Errors are ErrNotFound, ErrReadOnly,
// ErrInvalidTodo, ErrInvalidParent, *UIDConflictError and check's.
func (s *Store) DavPut(ctx context.Context, viewerID, projectID, name string, in DavInput,
	inScope func(projectID string) bool, check func(current *Todo) error,
) (Todo, bool, error) {
	title, err := normalizeTodoTitle(in.Title)
	if err != nil {
		return Todo{}, false, err
	}
	if !ValidPriority(in.Priority) || CheckDue(in.Due) != nil || !validDavName(in.UID) || !validDavName(name) {
		return Todo{}, false, ErrInvalidTodo
	}
	descJSON, err := docJSON(in.Description)
	if err != nil {
		return Todo{}, false, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Todo{}, false, err
	}
	defer func() { _ = tx.Rollback() }()
	a, err := projectAccess(ctx, tx, viewerID, projectID)
	if err != nil {
		return Todo{}, false, err
	}
	if !a.Level.CanEdit() {
		return Todo{}, false, ErrReadOnly
	}
	var current *Todo
	if t, err := davTodoByName(ctx, tx, projectID, name); err == nil {
		current = &t
	} else if !errors.Is(err, ErrNotFound) {
		return Todo{}, false, err
	}
	if err := check(current); err != nil {
		return Todo{}, false, err
	}
	// The todo this write changes: the resource's, or the owner's todo with
	// the UID in another project, which moves here.
	t := current
	moved := false
	other, err := todoByUID(ctx, tx, a.OwnerID, in.UID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Todo{}, false, err
	}
	if err == nil && (current == nil || other.ID != current.ID) {
		if current != nil || other.ProjectID == projectID || !inScope(other.ProjectID) {
			return Todo{}, false, uidConflict(other, inScope)
		}
		oa, err := projectAccess(ctx, tx, viewerID, other.ProjectID)
		if err != nil || !oa.Level.CanEdit() {
			return Todo{}, false, uidConflict(other, inScope)
		}
		t, moved = &other, true
	}

	parentID, sectionID, err := davPlace(ctx, tx, projectID, t, moved, in, s.now())
	if err != nil {
		return Todo{}, false, err
	}
	now := s.now()
	completed := now
	if in.CompletedAt != nil {
		completed = db.FormatTime(*in.CompletedAt)
	}
	date, clock, zone := dueColumns(in.Due)
	recurring := IsRecurring(ParseExtra(in.Extra))
	var id string
	created := t == nil
	wasDone := false
	if created {
		id = uuid.NewString()
		siblings, err := todoSiblings(ctx, tx, projectID, sectionID, parentID)
		if err != nil {
			return Todo{}, false, err
		}
		var completedAt *string
		if in.Done {
			completedAt = &completed
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO todos (id, project_id, section_id, parent_id, title, description, priority, due_date, due_time, due_tz,
				done, completed_at, position, version, created_by, created_at, updated_at,
				owner_id, uid, dav_name, ical_extra, ical_priority, recurring)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, projectID, sectionID, parentID, title, descJSON, in.Priority, date, clock, zone,
			in.Done, completedAt, len(siblings), viewerID, now, now,
			a.OwnerID, in.UID, name, in.Extra, in.ICalPriority, recurring,
		); err != nil {
			return Todo{}, false, err
		}
	} else {
		id, wasDone = t.ID, t.Done
		switch {
		case moved:
			if err := davRelocate(ctx, tx, *t, projectID, sectionID, parentID, name, now); err != nil {
				return Todo{}, false, err
			}
		case !sameString(parentID, t.ParentID) || !sameString(sectionID, t.SectionID):
			p := TodoPatch{ParentID: &parentID}
			if parentID == nil {
				p.SectionID = &sectionID
			}
			if _, err := s.moveTodo(ctx, tx, viewerID, a, *t, p, now, map[string]bool{}); err != nil {
				if errors.Is(err, ErrInvalidTodo) {
					return Todo{}, false, ErrInvalidParent
				}
				return Todo{}, false, err
			}
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE todos SET title = ?, description = ?, priority = ?, due_date = ?, due_time = ?, due_tz = ?,
				done = ?, completed_at = CASE WHEN ? THEN COALESCE(?, completed_at, ?) ELSE NULL END,
				uid = ?, dav_name = ?, ical_extra = ?, ical_priority = ?, recurring = ?,
				version = version + 1, updated_at = ?
			 WHERE id = ?`,
			title, descJSON, in.Priority, date, clock, zone,
			in.Done, in.Done, nullableTime(in.CompletedAt), now,
			in.UID, name, in.Extra, in.ICalPriority, recurring, now, id,
		); err != nil {
			return Todo{}, false, err
		}
	}
	if in.Done && !wasDone {
		if _, err := s.completeDescendants(ctx, tx, id, completed, now); err != nil {
			return Todo{}, false, err
		}
	}
	if !in.Done {
		if _, err := s.reopenAncestors(ctx, tx, id, now); err != nil {
			return Todo{}, false, err
		}
	}
	out, err := todo(ctx, tx, id)
	if err != nil {
		return Todo{}, false, err
	}
	// A moved todo is a new resource here.
	return out, created || moved, tx.Commit()
}

func nullableTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := db.FormatTime(*t)
	return &s
}

func uidConflict(other Todo, inScope func(string) bool) error {
	if !inScope(other.ProjectID) {
		return &UIDConflictError{}
	}
	return &UIDConflictError{ProjectID: other.ProjectID, DavName: other.DavName}
}

func todoByUID(ctx context.Context, q db.Querier, ownerID, uid string) (Todo, error) {
	t, err := scanTodo(q.QueryRowContext(ctx, todoSelect+` WHERE t.owner_id = ? AND t.uid = ?`, ownerID, uid))
	if errors.Is(err, sql.ErrNoRows) {
		return Todo{}, ErrNotFound
	}
	return t, err
}

// davPlace resolves the parent and section of a todo written to projectID:
// the parent is the todo with in.ParentUID in the project, and gives its
// section. Without one, in.Status chooses the section by title when it
// differs from the current section's title, and otherwise in.SectionID if it
// is a section of the project. t is the todo being changed, nil for a new
// one, and moved whether it comes from another project.
func davPlace(ctx context.Context, tx *sql.Tx, projectID string, t *Todo, moved bool, in DavInput, now string) (*string, *string, error) {
	if in.ParentUID == nil {
		if in.Status != nil && (t == nil || moved || t.SectionTitle == nil || *t.SectionTitle != *in.Status) {
			if id, ok, err := sectionByTitle(ctx, tx, projectID, *in.Status, now); err != nil || ok {
				return nil, &id, err
			}
		}
		if in.SectionID != nil && checkSection(ctx, tx, *in.SectionID, projectID) == nil {
			return nil, in.SectionID, nil
		}
		return nil, nil, nil
	}
	parent, err := scanTodo(tx.QueryRowContext(ctx, todoSelect+` WHERE t.project_id = ? AND t.uid = ?`, projectID, *in.ParentUID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrInvalidParent
	}
	if err != nil {
		return nil, nil, err
	}
	height := 1
	if t != nil {
		descendants, h, err := todoDescendants(ctx, tx, t.ID)
		if err != nil {
			return nil, nil, err
		}
		if !moved && (parent.ID == t.ID || slices.Contains(descendants, parent.ID)) {
			return nil, nil, ErrInvalidParent
		}
		height = h
	}
	depth, err := todoDepth(ctx, tx, parent.ID)
	if err != nil {
		return nil, nil, err
	}
	if depth+height > MaxTodoDepth {
		return nil, nil, ErrInvalidParent
	}
	return &parent.ID, parent.SectionID, nil
}

// davRelocate moves t with its subtasks to another project of the same
// owner under the resource name name, at the end of its new siblings, and
// closes the gap among its old ones. Subtasks keep their resource names
// unless the project already has them.
func davRelocate(ctx context.Context, tx *sql.Tx, t Todo, projectID string, sectionID, parentID *string, name, now string) error {
	siblings, err := todoSiblings(ctx, tx, projectID, sectionID, parentID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE todos SET project_id = ?, section_id = ?, parent_id = ?, dav_name = ?, position = ? WHERE id = ?`,
		projectID, sectionID, parentID, name, len(siblings), t.ID,
	); err != nil {
		return err
	}
	old, err := todoSiblings(ctx, tx, t.ProjectID, t.SectionID, t.ParentID)
	if err != nil {
		return err
	}
	if err := writePositions(ctx, tx, "todos", old); err != nil {
		return err
	}
	descendants, _, err := todoDescendants(ctx, tx, t.ID)
	if err != nil {
		return err
	}
	for _, d := range descendants {
		var davName string
		if err := tx.QueryRowContext(ctx, `SELECT dav_name FROM todos WHERE id = ?`, d).Scan(&davName); err != nil {
			return err
		}
		for _, candidate := range []string{davName, d + ".ics", uuid.NewString() + ".ics"} {
			var taken bool
			if err := tx.QueryRowContext(ctx,
				`SELECT EXISTS (SELECT 1 FROM todos WHERE project_id = ? AND dav_name = ?)`, projectID, candidate,
			).Scan(&taken); err != nil {
				return err
			}
			if !taken {
				davName = candidate
				break
			}
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE todos SET project_id = ?, section_id = ?, dav_name = ?, version = version + 1, updated_at = ? WHERE id = ?`,
			projectID, sectionID, davName, now, d,
		); err != nil {
			return err
		}
	}
	return nil
}

// DavDelete deletes the todo with the resource name, with its subtasks.
// check gets the todo and can stop the delete. Errors are ErrNotFound,
// ErrReadOnly and check's.
func (s *Store) DavDelete(ctx context.Context, viewerID, projectID, name string, check func(current *Todo) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	a, err := projectAccess(ctx, tx, viewerID, projectID)
	if err != nil {
		return err
	}
	t, err := davTodoByName(ctx, tx, projectID, name)
	if err != nil {
		return err
	}
	if !a.Level.CanEdit() {
		return ErrReadOnly
	}
	if err := check(&t); err != nil {
		return err
	}
	if err := deleteTodo(ctx, tx, t); err != nil {
		return err
	}
	return tx.Commit()
}

func deleteTodo(ctx context.Context, tx *sql.Tx, t Todo) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM todos WHERE id = ?`, t.ID); err != nil {
		return err
	}
	siblings, err := todoSiblings(ctx, tx, t.ProjectID, t.SectionID, t.ParentID)
	if err != nil {
		return err
	}
	return writePositions(ctx, tx, "todos", siblings)
}

// DavMove moves the todo with the resource name name in the project from to
// the resource newName in the project to, with its subtasks. In another
// project it goes to the top level without a section. With overwrite, a
// todo already at the destination is deleted first. check gets the moved
// todo and can stop the move. It reports whether the destination was new.
// Errors are ErrNotFound (source or destination project), ErrReadOnly,
// ErrForeignOwner, ErrDestinationExists, ErrInvalidParent and check's.
func (s *Store) DavMove(ctx context.Context, viewerID, from, name, to, newName string, overwrite bool, check func(current *Todo) error) (bool, error) {
	if !validDavName(newName) {
		return false, ErrInvalidTodo
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	fa, err := projectAccess(ctx, tx, viewerID, from)
	if err != nil {
		return false, err
	}
	t, err := davTodoByName(ctx, tx, from, name)
	if err != nil {
		return false, err
	}
	ta, err := projectAccess(ctx, tx, viewerID, to)
	if err != nil {
		return false, err
	}
	if !fa.Level.CanEdit() || !ta.Level.CanEdit() {
		return false, ErrReadOnly
	}
	if fa.OwnerID != ta.OwnerID {
		return false, ErrForeignOwner
	}
	if err := check(&t); err != nil {
		return false, err
	}
	dest, err := davTodoByName(ctx, tx, to, newName)
	created := errors.Is(err, ErrNotFound)
	if err != nil && !created {
		return false, err
	}
	if !created {
		if dest.ID == t.ID {
			return false, tx.Commit()
		}
		if !overwrite {
			return false, ErrDestinationExists
		}
		ancestors, err := todoAncestors(ctx, tx, t.ID)
		if err != nil {
			return false, err
		}
		if slices.Contains(ancestors, dest.ID) {
			return false, ErrInvalidParent
		}
		if err := deleteTodo(ctx, tx, dest); err != nil {
			return false, err
		}
		if t, err = todo(ctx, tx, t.ID); err != nil {
			return false, err
		}
	}
	now := s.now()
	if from == to {
		if _, err := tx.ExecContext(ctx, `UPDATE todos SET dav_name = ? WHERE id = ?`, newName, t.ID); err != nil {
			return false, err
		}
	} else {
		if err := davRelocate(ctx, tx, t, to, nil, nil, newName, now); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE todos SET version = version + 1, updated_at = ? WHERE id = ?`, now, t.ID,
		); err != nil {
			return false, err
		}
	}
	return created, tx.Commit()
}

// SweepTombstones removes the tombstones older than TombstoneAge, and those
// of projects that no longer exist, and records the highest removed
// revision of each project. It returns how many it removed.
func (s *Store) SweepTombstones(ctx context.Context) (int64, error) {
	cutoff := db.FormatTime(s.Now().Add(-TombstoneAge))
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`UPDATE todo_projects SET dav_pruned = MAX(dav_pruned,
			(SELECT MAX(x.revision) FROM todo_dav_tombstones x WHERE x.project_id = todo_projects.id AND x.deleted_at < ?1))
		 WHERE id IN (SELECT project_id FROM todo_dav_tombstones WHERE deleted_at < ?1)`, cutoff,
	); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx,
		`DELETE FROM todo_dav_tombstones
		 WHERE deleted_at < ? OR NOT EXISTS (SELECT 1 FROM todo_projects p WHERE p.id = todo_dav_tombstones.project_id)`,
		cutoff)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

// RunTombstoneCleanup sweeps now and then every interval until ctx is done.
func (s *Store) RunTombstoneCleanup(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if n, err := s.SweepTombstones(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "cleaning up CalDAV tombstones failed", "error", err)
		} else if n > 0 {
			slog.InfoContext(ctx, "deleted CalDAV tombstones", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// sectionByTitle returns the first section of the project, by position, with
// exactly the title, and creates it at the end of the project's sections when
// there is none. ok is false for a title no section may have.
func sectionByTitle(ctx context.Context, tx *sql.Tx, projectID, title, now string) (string, bool, error) {
	title, err := normalizeTitle(title, MaxSectionTitle, false, ErrInvalidSection)
	if err != nil {
		return "", false, nil
	}
	var id string
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM todo_sections WHERE project_id = ? AND title = ? ORDER BY position, id LIMIT 1`, projectID, title,
	).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, err
	}
	siblings, err := sectionSiblings(ctx, tx, projectID)
	if err != nil {
		return "", false, err
	}
	id = uuid.NewString()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO todo_sections (id, project_id, title, position, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, projectID, title, len(siblings), now, now,
	); err != nil {
		return "", false, err
	}
	return id, true, nil
}
