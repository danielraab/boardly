package todos

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"boardly/internal/db"
	"boardly/internal/notes"
)

// Todo is a todo as the API exposes it.
type Todo struct {
	ID          string     `json:"id"`
	ProjectID   string     `json:"projectId"`
	SectionID   *string    `json:"sectionId"`
	ParentID    *string    `json:"parentId"`
	Position    int        `json:"position"`
	Title       string     `json:"title"`
	Description *notes.Doc `json:"description"`
	Priority    string     `json:"priority"`
	Due         *Due       `json:"due"`
	Done        bool       `json:"done"`
	CompletedAt *time.Time `json:"completedAt"`
	Version     int        `json:"version"`
	// UID is the todo's iCalendar UID: its ID unless a CalDAV client gave
	// it another.
	UID string `json:"uid"`
	// Recurring is true when the todo's stored calendar data has an RRULE
	// or RDATE. Boardly doesn't change its done state then.
	Recurring bool `json:"recurring"`
	// The todo's CalDAV state, not exposed by the API: its resource name,
	// the calendar data stored as received, the client's raw PRIORITY, its
	// revision and the UID of its parent.
	DavName      string  `json:"-"`
	ICalExtra    *string `json:"-"`
	ICalPriority *int    `json:"-"`
	DavRevision  int64   `json:"-"`
	ParentUID    *string `json:"-"`
	// SectionTitle is the title of the todo's section, for CalDAV.
	SectionTitle *string `json:"-"`
	// CreatedBy is who created the todo, when that is someone other than its
	// project's owner whose account still exists.
	CreatedBy *Person   `json:"createdBy,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// NewTodo is the input of CreateTodo. Description is a document, JSON null
// or empty; an empty Priority is normal; a nil Position means last.
type NewTodo struct {
	ProjectID   string
	SectionID   *string
	ParentID    *string
	Position    *int
	Title       string
	Description json.RawMessage
	Priority    string
	Due         *Due
	Done        bool
}

// TodoPatch lists the fields to change; nil fields stay as they are, and a
// nil inner pointer clears the field. Version is the version the change is
// based on. A Description of JSON null removes it.
type TodoPatch struct {
	Version     int
	Title       *string
	Description json.RawMessage
	Priority    *string
	Due         **Due
	Done        *bool
	ProjectID   *string
	SectionID   **string
	ParentID    **string
	Position    *int
}

// todoColumns need todoJoins.
const todoColumns = `t.id, t.project_id, t.section_id, t.parent_id, t.position, t.title, t.description, t.priority,
	t.due_date, t.due_time, t.due_tz, t.done, t.completed_at, t.version, t.created_at, t.updated_at,
	p.user_id, cb.id, cb.slug, cb.name, t.uid, t.recurring, t.dav_name, t.ical_extra, t.ical_priority, t.dav_revision,
	(SELECT pt.uid FROM todos pt WHERE pt.id = t.parent_id),
	(SELECT ts.title FROM todo_sections ts WHERE ts.id = t.section_id)`

// todoJoins join the project and the creator of todos t.
const todoJoins = `JOIN todo_projects p ON p.id = t.project_id LEFT JOIN users cb ON cb.id = t.created_by`

const todoSelect = `SELECT ` + todoColumns + ` FROM todos t ` + todoJoins

func scanTodo(row interface{ Scan(...any) error }) (Todo, error) {
	var t Todo
	var description, dueDate, dueTime, dueTZ, completed *string
	var created, updated, ownerID string
	var creatorID, creatorSlug, creatorName *string
	if err := row.Scan(&t.ID, &t.ProjectID, &t.SectionID, &t.ParentID, &t.Position, &t.Title, &description,
		&t.Priority, &dueDate, &dueTime, &dueTZ, &t.Done, &completed, &t.Version, &created, &updated,
		&ownerID, &creatorID, &creatorSlug, &creatorName, &t.UID, &t.Recurring, &t.DavName, &t.ICalExtra,
		&t.ICalPriority, &t.DavRevision, &t.ParentUID, &t.SectionTitle); err != nil {
		return Todo{}, err
	}
	if creatorID != nil && *creatorID != ownerID {
		t.CreatedBy = &Person{ID: *creatorID, Slug: *creatorSlug, Name: creatorName}
	}
	if description != nil {
		var d notes.Doc
		if err := json.Unmarshal([]byte(*description), &d); err != nil {
			return Todo{}, err
		}
		t.Description = &d
	}
	if dueDate != nil {
		t.Due = &Due{Date: *dueDate, Time: dueTime, TimeZone: dueTZ}
	}
	var err error
	if completed != nil {
		c, err := parseTime(*completed)
		if err != nil {
			return Todo{}, err
		}
		t.CompletedAt = &c
	}
	if t.CreatedAt, err = parseTime(created); err != nil {
		return Todo{}, err
	}
	if t.UpdatedAt, err = parseTime(updated); err != nil {
		return Todo{}, err
	}
	return t, nil
}

func scanTodos(rows *sql.Rows, err error) ([]Todo, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Todo{}
	for rows.Next() {
		t, err := scanTodo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// todo returns the todo id, or ErrNotFound, without checking access.
func todo(ctx context.Context, q db.Querier, id string) (Todo, error) {
	t, err := scanTodo(q.QueryRowContext(ctx, todoSelect+` WHERE t.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Todo{}, ErrNotFound
	}
	return t, err
}

// viewTodo returns the todo id and the viewer's access to its project, or
// ErrNotFound when they have no access to it.
func viewTodo(ctx context.Context, q db.Querier, viewerID, id string) (Todo, Access, error) {
	t, err := todo(ctx, q, id)
	if err != nil {
		return Todo{}, Access{}, err
	}
	a, err := projectAccess(ctx, q, viewerID, t.ProjectID)
	if err != nil {
		return Todo{}, Access{}, err
	}
	return t, a, nil
}

// editableTodo returns the todo id and the viewer's access to its project,
// or ErrNotFound unless they may change it.
func editableTodo(ctx context.Context, q db.Querier, viewerID, id string) (Todo, Access, error) {
	t, a, err := viewTodo(ctx, q, viewerID, id)
	if err != nil {
		return Todo{}, Access{}, err
	}
	if !a.Level.CanEdit() {
		return Todo{}, Access{}, ErrNotFound
	}
	return t, a, nil
}

// Todo returns a todo the viewer has access to, or ErrNotFound.
func (s *Store) Todo(ctx context.Context, viewerID, id string) (Todo, error) {
	t, _, err := viewTodo(ctx, s.DB, viewerID, id)
	return t, err
}

// ProjectTodos returns the sections of a project the viewer has access to in
// their order, and its todos ordered by section, parent and position.
// Without all, done todos are left out.
func (s *Store) ProjectTodos(ctx context.Context, viewerID, projectID string, all bool) ([]Section, []Todo, error) {
	if _, err := projectAccess(ctx, s.DB, viewerID, projectID); err != nil {
		return nil, nil, err
	}
	secs, err := sections(ctx, s.DB, projectID)
	if err != nil {
		return nil, nil, err
	}
	query := `SELECT ` + todoColumns + ` FROM todos t ` + todoJoins + ` LEFT JOIN todo_sections s ON s.id = t.section_id
		WHERE t.project_id = ?`
	if !all {
		query += ` AND t.done = 0`
	}
	query += ` ORDER BY COALESCE(s.position, -1), t.section_id, t.parent_id IS NOT NULL, t.parent_id, t.position, t.id`
	todos, err := scanTodos(s.DB.QueryContext(ctx, query, projectID))
	if err != nil {
		return nil, nil, err
	}
	return secs, todos, nil
}

// todoSiblings returns the IDs of the todos in a sibling group, in order.
func todoSiblings(ctx context.Context, q db.Querier, projectID string, sectionID, parentID *string) ([]string, error) {
	return queryIDs(ctx, q,
		`SELECT id FROM todos WHERE project_id = ? AND section_id IS ? AND parent_id IS ? ORDER BY position, id`,
		projectID, sectionID, parentID)
}

// todoDepth returns the depth of a todo: 1 for a top-level todo.
func todoDepth(ctx context.Context, q db.Querier, id string) (int, error) {
	ids, err := todoAncestors(ctx, q, id)
	return len(ids) + 1, err
}

// todoAncestors returns the IDs of a todo's parent, its parent and so on.
func todoAncestors(ctx context.Context, q db.Querier, id string) ([]string, error) {
	return queryIDs(ctx, q,
		`WITH RECURSIVE up(id, parent_id, depth) AS (
			SELECT id, parent_id, 0 FROM todos WHERE id = ?
			UNION ALL
			SELECT t.id, t.parent_id, up.depth + 1 FROM todos t JOIN up ON t.id = up.parent_id
		) SELECT id FROM up WHERE depth > 0 ORDER BY depth`, id)
}

// todoDescendants returns the IDs of a todo's subtasks at every depth, and
// how many levels the todo's subtree has (1 without subtasks).
func todoDescendants(ctx context.Context, q db.Querier, id string) ([]string, int, error) {
	rows, err := q.QueryContext(ctx,
		`WITH RECURSIVE down(id, depth) AS (
			SELECT id, 1 FROM todos WHERE id = ?
			UNION ALL
			SELECT t.id, down.depth + 1 FROM todos t JOIN down ON t.parent_id = down.id
		) SELECT id, depth FROM down WHERE depth > 1`, id)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	ids := []string{}
	height := 1
	for rows.Next() {
		var sub string
		var depth int
		if err := rows.Scan(&sub, &depth); err != nil {
			return nil, 0, err
		}
		ids = append(ids, sub)
		height = max(height, depth)
	}
	return ids, height, rows.Err()
}

// CreateTodo adds a todo to a project on which the viewer has the level edit
// or is the owner, and records the viewer as its creator. Errors are
// ErrInvalidTodo, ErrInvalidPosition and notes.ErrInvalidDocument.
func (s *Store) CreateTodo(ctx context.Context, viewerID string, n NewTodo) (Todo, error) {
	title, err := normalizeTodoTitle(n.Title)
	if err != nil {
		return Todo{}, err
	}
	priority := n.Priority
	if priority == "" {
		priority = PriorityNormal
	}
	if !ValidPriority(priority) {
		return Todo{}, ErrInvalidTodo
	}
	if err := CheckDue(n.Due); err != nil {
		return Todo{}, err
	}
	if err := checkPosition(n.Position); err != nil {
		return Todo{}, err
	}
	description, err := ParseDescription(n.Description)
	if err != nil {
		return Todo{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Todo{}, err
	}
	defer func() { _ = tx.Rollback() }()
	access, err := editable(ctx, tx, viewerID, n.ProjectID)
	if err != nil {
		return Todo{}, asInvalid(err, ErrInvalidTodo)
	}
	sectionID := n.SectionID
	if n.ParentID != nil {
		parent, err := todo(ctx, tx, *n.ParentID)
		if err != nil {
			return Todo{}, asInvalid(err, ErrInvalidTodo)
		}
		if parent.ProjectID != n.ProjectID || (n.SectionID != nil && !sameString(n.SectionID, parent.SectionID)) {
			return Todo{}, ErrInvalidTodo
		}
		depth, err := todoDepth(ctx, tx, parent.ID)
		if err != nil {
			return Todo{}, err
		}
		if depth+1 > MaxTodoDepth {
			return Todo{}, ErrInvalidTodo
		}
		sectionID = parent.SectionID
	} else if sectionID != nil {
		if err := checkSection(ctx, tx, *sectionID, n.ProjectID); err != nil {
			return Todo{}, err
		}
	}
	siblings, err := todoSiblings(ctx, tx, n.ProjectID, sectionID, n.ParentID)
	if err != nil {
		return Todo{}, err
	}
	id := uuid.NewString()
	now := s.now()
	var completed *string
	if n.Done {
		completed = &now
	}
	descJSON, err := docJSON(description)
	if err != nil {
		return Todo{}, err
	}
	date, clock, zone := dueColumns(n.Due)
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO todos (id, project_id, section_id, parent_id, title, description, priority, due_date, due_time, due_tz,
			done, completed_at, position, version, created_by, created_at, updated_at, owner_id, uid, dav_name)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?, ?)`,
		id, n.ProjectID, sectionID, n.ParentID, title, descJSON, priority, date, clock, zone,
		n.Done, completed, len(siblings), viewerID, now, now, access.OwnerID, id, id+".ics",
	); err != nil {
		return Todo{}, err
	}
	if err := placeAt(ctx, tx, "todos", siblings, id, n.Position); err != nil {
		return Todo{}, err
	}
	if !n.Done {
		if _, err := s.reopenAncestors(ctx, tx, id, now); err != nil {
			return Todo{}, err
		}
	}
	t, err := todo(ctx, tx, id)
	if err != nil {
		return Todo{}, err
	}
	return t, tx.Commit()
}

// checkSection returns ErrInvalidTodo unless sectionID is a section of the
// project.
func checkSection(ctx context.Context, q db.Querier, sectionID, projectID string) error {
	sec, err := section(ctx, q, sectionID)
	if err != nil {
		return asInvalid(err, ErrInvalidTodo)
	}
	if sec.ProjectID != projectID {
		return ErrInvalidTodo
	}
	return nil
}

func docJSON(d *notes.Doc) (*string, error) {
	if d == nil {
		return nil, nil
	}
	b, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	s := string(b)
	return &s, nil
}

func dueColumns(d *Due) (date, clock, zone *string) {
	if d == nil {
		return nil, nil, nil
	}
	return &d.Date, d.Time, d.TimeZone
}

// UpdateTodo changes a todo in a project on which the viewer has the level
// edit or is the owner, and returns it, with every other todo whose version
// went up through the change. Errors are ErrNotFound, ErrVersionConflict,
// ErrInvalidTodo, ErrInvalidPosition and notes.ErrInvalidDocument.
func (s *Store) UpdateTodo(ctx context.Context, viewerID, id string, p TodoPatch) (Todo, []Todo, error) {
	if err := checkPosition(p.Position); err != nil {
		return Todo{}, nil, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Todo{}, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	t, a, err := editableTodo(ctx, tx, viewerID, id)
	if err != nil {
		return Todo{}, nil, err
	}
	if p.Version != t.Version {
		return Todo{}, nil, ErrVersionConflict
	}
	if p.Done != nil && *p.Done != t.Done && t.Recurring {
		return Todo{}, nil, ErrRecurringTodo
	}
	now := s.now()
	own := false // whether the todo's own version goes up
	var ec extraChange
	resetPriority := false
	if p.Title != nil {
		if t.Title, err = normalizeTodoTitle(*p.Title); err != nil {
			return Todo{}, nil, err
		}
		own = true
	}
	if p.Description != nil {
		if t.Description, err = ParseDescription(p.Description); err != nil {
			return Todo{}, nil, err
		}
		own, ec.description = true, true
	}
	if p.Priority != nil {
		if !ValidPriority(*p.Priority) {
			return Todo{}, nil, ErrInvalidTodo
		}
		resetPriority = *p.Priority != t.Priority
		t.Priority = *p.Priority
		own = true
	}
	if p.Due != nil {
		if err := CheckDue(*p.Due); err != nil {
			return Todo{}, nil, err
		}
		t.Due = *p.Due
		own, ec.dueSet = true, t.Due != nil
	}
	changed := map[string]bool{}
	if p.ProjectID != nil || p.SectionID != nil || p.ParentID != nil || p.Position != nil {
		moved, err := s.moveTodo(ctx, tx, viewerID, a, t, p, now, changed)
		if err != nil {
			return Todo{}, nil, err
		}
		own = own || moved
	}
	if p.Done != nil && *p.Done != t.Done {
		own = true
		t.Done = *p.Done
		ec.done = &t.Done
		if t.Done {
			ids, err := s.completeDescendants(ctx, tx, id, now, now)
			if err != nil {
				return Todo{}, nil, err
			}
			for _, c := range ids {
				changed[c] = true
			}
		}
	}
	if !t.Done {
		// An open todo needs open ancestors: it was reopened, or moved below
		// a done todo.
		ids, err := s.reopenAncestors(ctx, tx, id, now)
		if err != nil {
			return Todo{}, nil, err
		}
		for _, c := range ids {
			changed[c] = true
		}
	}
	if own {
		descJSON, err := docJSON(t.Description)
		if err != nil {
			return Todo{}, nil, err
		}
		date, clock, zone := dueColumns(t.Due)
		if _, err := tx.ExecContext(ctx,
			`UPDATE todos SET title = ?, description = ?, priority = ?, due_date = ?, due_time = ?, due_tz = ?,
				done = ?, completed_at = CASE WHEN ? THEN COALESCE(completed_at, ?) ELSE NULL END,
				ical_extra = ?, ical_priority = CASE WHEN ? THEN NULL ELSE ical_priority END,
				version = version + 1, updated_at = ?
			 WHERE id = ?`,
			t.Title, descJSON, t.Priority, date, clock, zone, t.Done, t.Done, now,
			adjustExtra(t.ICalExtra, ec), resetPriority, now, id,
		); err != nil {
			return Todo{}, nil, err
		}
	}
	if t, err = todo(ctx, tx, id); err != nil {
		return Todo{}, nil, err
	}
	delete(changed, id)
	others := []Todo{}
	for c := range changed {
		o, err := todo(ctx, tx, c)
		if err != nil {
			return Todo{}, nil, err
		}
		others = append(others, o)
	}
	sortTodos(others)
	return t, others, tx.Commit()
}

// moveTodo applies the project, section, parent and position of p to t and
// its subtree; a is the viewer's access to t's project. The target project
// has to be of the same owner, with the level edit for the viewer or theirs.
// It reports whether t's project, section or parent changed, and adds the
// subtasks whose version went up to changed.
func (s *Store) moveTodo(ctx context.Context, tx *sql.Tx, viewerID string, a Access, t Todo, p TodoPatch, now string, changed map[string]bool) (bool, error) {
	project := t.ProjectID
	if p.ProjectID != nil {
		project = *p.ProjectID
	}
	projectChanged := project != t.ProjectID
	if projectChanged {
		to, err := editable(ctx, tx, viewerID, project)
		if err != nil {
			return false, asInvalid(err, ErrInvalidTodo)
		}
		if to.OwnerID != a.OwnerID {
			return false, ErrInvalidTodo
		}
	}
	parentID := t.ParentID
	if p.ParentID != nil {
		parentID = *p.ParentID
	} else if projectChanged {
		parentID = nil
	}
	descendants, height, err := todoDescendants(ctx, tx, t.ID)
	if err != nil {
		return false, err
	}
	var sectionID *string
	if parentID != nil {
		if *parentID == t.ID {
			return false, ErrInvalidTodo
		}
		for _, d := range descendants {
			if d == *parentID {
				return false, ErrInvalidTodo
			}
		}
		parent, err := todo(ctx, tx, *parentID)
		if err != nil {
			return false, asInvalid(err, ErrInvalidTodo)
		}
		if parent.ProjectID != project || (p.SectionID != nil && !sameString(*p.SectionID, parent.SectionID)) {
			return false, ErrInvalidTodo
		}
		depth, err := todoDepth(ctx, tx, parent.ID)
		if err != nil {
			return false, err
		}
		if depth+height > MaxTodoDepth {
			return false, ErrInvalidTodo
		}
		sectionID = parent.SectionID
	} else {
		switch {
		case p.SectionID != nil:
			sectionID = *p.SectionID
		case !projectChanged:
			sectionID = t.SectionID
		}
		if sectionID != nil {
			if err := checkSection(ctx, tx, *sectionID, project); err != nil {
				return false, err
			}
		}
	}
	groupChanged := projectChanged || !sameString(sectionID, t.SectionID) || !sameString(parentID, t.ParentID)
	if !groupChanged && p.Position == nil {
		return false, nil
	}
	if groupChanged {
		old, err := todoSiblings(ctx, tx, t.ProjectID, t.SectionID, t.ParentID)
		if err != nil {
			return false, err
		}
		if err := writePositions(ctx, tx, "todos", without(old, t.ID)); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE todos SET project_id = ?, section_id = ?, parent_id = ? WHERE id = ?`,
			project, sectionID, parentID, t.ID,
		); err != nil {
			return false, err
		}
		if projectChanged || !sameString(sectionID, t.SectionID) {
			for _, d := range descendants {
				if _, err := tx.ExecContext(ctx,
					`UPDATE todos SET project_id = ?, section_id = ?, version = version + 1, updated_at = ? WHERE id = ?`,
					project, sectionID, now, d,
				); err != nil {
					return false, err
				}
				changed[d] = true
			}
		}
	}
	siblings, err := todoSiblings(ctx, tx, project, sectionID, parentID)
	if err != nil {
		return false, err
	}
	if err := placeAt(ctx, tx, "todos", without(siblings, t.ID), t.ID, p.Position); err != nil {
		return false, err
	}
	return groupChanged, nil
}

// completeDescendants sets the open subtasks of a todo done, completed at
// completed, and returns their IDs. Recurring subtasks stay as they are.
func (s *Store) completeDescendants(ctx context.Context, tx *sql.Tx, id, completed, now string) ([]string, error) {
	descendants, _, err := todoDescendants(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range descendants {
		res, err := tx.ExecContext(ctx,
			`UPDATE todos SET done = 1, completed_at = ?, version = version + 1, updated_at = ? WHERE id = ? AND done = 0 AND recurring = 0`,
			completed, now, d)
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return nil, err
		} else if n > 0 {
			out = append(out, d)
		}
	}
	return out, adjustDoneExtra(ctx, tx, out, true)
}

// reopenAncestors sets the done ancestors of a todo open and returns their
// IDs. Recurring ancestors stay as they are.
func (s *Store) reopenAncestors(ctx context.Context, tx *sql.Tx, id, now string) ([]string, error) {
	ancestors, err := todoAncestors(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, a := range ancestors {
		res, err := tx.ExecContext(ctx,
			`UPDATE todos SET done = 0, completed_at = NULL, version = version + 1, updated_at = ? WHERE id = ? AND done = 1 AND recurring = 0`,
			now, a)
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return nil, err
		} else if n > 0 {
			out = append(out, a)
		}
	}
	return out, adjustDoneExtra(ctx, tx, out, false)
}

// DeleteTodo deletes a todo in a project on which the viewer has the level
// edit or is the owner, with its subtasks at every depth.
func (s *Store) DeleteTodo(ctx context.Context, viewerID, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	t, _, err := editableTodo(ctx, tx, viewerID, id)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM todos WHERE id = ?`, id); err != nil {
		return err
	}
	siblings, err := todoSiblings(ctx, tx, t.ProjectID, t.SectionID, t.ParentID)
	if err != nil {
		return err
	}
	if err := writePositions(ctx, tx, "todos", siblings); err != nil {
		return err
	}
	return tx.Commit()
}

// sortTodos orders todos by project, section, parent and position, so that
// responses are stable.
func sortTodos(ts []Todo) {
	str := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	slices.SortFunc(ts, func(a, b Todo) int {
		return cmp.Or(
			cmp.Compare(a.ProjectID, b.ProjectID),
			cmp.Compare(str(a.SectionID), str(b.SectionID)),
			cmp.Compare(str(a.ParentID), str(b.ParentID)),
			cmp.Compare(a.Position, b.Position),
		)
	})
}
