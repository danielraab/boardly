package todos

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"boardly/internal/db"
)

// Import is the todo data of an export: projects, sections and todos with the
// IDs of the file.
type Import struct {
	Projects []ImportProject
	Sections []ImportSection
	Todos    []ImportTodo
}

// ImportProject is a project of an export.
type ImportProject struct {
	ID        string
	ParentID  *string
	Title     string
	Color     *string
	Position  int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ImportSection is a section of an export.
type ImportSection struct {
	ID        string
	ProjectID string
	Title     string
	Position  int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ImportTodo is a todo of an export.
type ImportTodo struct {
	ID          string
	ProjectID   string
	SectionID   *string
	ParentID    *string
	Position    int
	Title       string
	Description json.RawMessage
	Priority    string
	Due         *Due
	Done        bool
	CompletedAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// Calendar is the todo's CalDAV data, or nil.
	Calendar *ImportCalendar
}

// ImportCalendar is the CalDAV data of an exported todo: its UID, its
// resource name and its stored calendar data.
type ImportCalendar struct {
	UID          string
	ResourceName string
	Data         *string
}

// MaxDavName bounds UIDs and resource names, in characters.
const MaxDavName = 255

// validDavName reports whether s can be a UID or resource name.
func validDavName(s string) bool {
	return s != "" && utf8.RuneCountInString(s) <= MaxDavName && !strings.ContainsAny(s, "\r\n")
}

// ImportReport counts what an import added.
type ImportReport struct {
	Projects int `json:"projects"`
	Sections int `json:"sections"`
	Todos    int `json:"todos"`
}

// ImportTx adds the projects of in below the user's top-level projects,
// after the existing ones, with their sections and todos and new IDs, within
// q. ids receives the new ID of every added item under its ID in the file.
//
// References to items that aren't in the file are dropped: a project whose
// parent is missing becomes top-level, a todo whose section or parent is
// missing goes to no section or the top level, and sections and todos of
// missing projects are left out. Projects and todos deeper than the limits
// are added on the deepest allowed level. An invalid priority becomes
// normal, and an invalid description or due date none. A title the API would
// reject returns ErrInvalidProject, ErrInvalidSection or ErrInvalidTodo. A
// zero time is now.
func ImportTx(ctx context.Context, q db.Querier, userID string, in Import, ids map[string]string, now time.Time) (ImportReport, error) {
	im := &todoImporter{ctx: ctx, q: q, now: now, ids: ids, userID: userID}
	var report ImportReport

	// Projects, top-down, clamped to MaxProjectDepth.
	projects := map[string]ImportProject{}
	for _, p := range in.Projects {
		projects[p.ID] = p
	}
	children := map[string][]ImportProject{} // by parent ID, "" for the top level
	for _, p := range in.Projects {
		parent := ""
		if p.ParentID != nil && *p.ParentID != p.ID {
			if _, ok := projects[*p.ParentID]; ok {
				parent = *p.ParentID
			}
		}
		children[parent] = append(children[parent], p)
	}
	existing, err := projectSiblings(ctx, q, userID, nil)
	if err != nil {
		return report, err
	}
	positions := map[string]int{"": len(existing)} // next position by new parent ID
	var addProject func(p ImportProject, path []string) error
	addProject = func(p ImportProject, path []string) error {
		if _, done := ids[p.ID]; done {
			return nil // a cycle in the file
		}
		title, err := normalizeTitle(p.Title, MaxProjectTitle, false, ErrInvalidProject)
		if err != nil {
			return err
		}
		color := p.Color
		if checkColor(color) != nil {
			color = nil
		}
		if len(path) >= MaxProjectDepth {
			path = path[:MaxProjectDepth-1]
		}
		var parent *string
		key := ""
		if len(path) > 0 {
			parent = &path[len(path)-1]
			key = *parent
		}
		id := uuid.NewString()
		ids[p.ID] = id
		if _, err := q.ExecContext(ctx,
			`INSERT INTO todo_projects (id, user_id, parent_id, title, color, position, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, userID, parent, title, color, positions[key], im.time(p.CreatedAt), im.time(p.UpdatedAt),
		); err != nil {
			return err
		}
		positions[key]++
		report.Projects++
		sub := append(slices.Clip(path), id)
		for _, c := range byPosition(children[p.ID], func(c ImportProject) int { return c.Position }) {
			if err := addProject(c, sub); err != nil {
				return err
			}
		}
		return nil
	}
	roots := byPosition(children[""], func(p ImportProject) int { return p.Position })
	// Projects only reachable through a cycle become top-level too.
	for _, p := range in.Projects {
		if !slices.ContainsFunc(roots, func(r ImportProject) bool { return r.ID == p.ID }) && !reachable(p.ID, projects) {
			roots = append(roots, p)
		}
	}
	for _, p := range roots {
		if err := addProject(p, nil); err != nil {
			return report, err
		}
	}

	// Sections of imported projects.
	sectionProject := map[string]string{} // file section ID → file project ID
	bySectionProject := map[string][]ImportSection{}
	for _, s := range in.Sections {
		if _, ok := projects[s.ProjectID]; ok {
			bySectionProject[s.ProjectID] = append(bySectionProject[s.ProjectID], s)
		}
	}
	for _, p := range in.Projects {
		for i, s := range byPosition(bySectionProject[p.ID], func(s ImportSection) int { return s.Position }) {
			if _, done := ids[s.ID]; done {
				continue
			}
			title, err := normalizeTitle(s.Title, MaxSectionTitle, false, ErrInvalidSection)
			if err != nil {
				return report, err
			}
			id := uuid.NewString()
			ids[s.ID] = id
			sectionProject[s.ID] = p.ID
			if _, err := q.ExecContext(ctx,
				`INSERT INTO todo_sections (id, project_id, title, position, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
				id, ids[p.ID], title, i, im.time(s.CreatedAt), im.time(s.UpdatedAt),
			); err != nil {
				return report, err
			}
			report.Sections++
		}
	}

	// Todos of imported projects, top-down, clamped to MaxTodoDepth. A done
	// todo with an open subtask is imported open.
	todos := map[string]ImportTodo{}
	for _, t := range in.Todos {
		if _, ok := projects[t.ProjectID]; ok {
			todos[t.ID] = t
		}
	}
	type group struct{ project, section, parent string }
	todoChildren := map[string][]ImportTodo{} // by parent ID
	topLevel := map[group][]ImportTodo{}      // top-level todos by project and section
	for _, t := range in.Todos {
		if _, ok := todos[t.ID]; !ok {
			continue
		}
		if parent, ok := parentOf(t, todos); ok && !inCycle(t.ID, todos) {
			todoChildren[parent] = append(todoChildren[parent], t)
			continue
		}
		section := ""
		if t.SectionID != nil && sectionProject[*t.SectionID] == t.ProjectID {
			section = *t.SectionID
		}
		g := group{project: t.ProjectID, section: section}
		topLevel[g] = append(topLevel[g], t)
	}
	open := map[string]bool{} // file todo IDs with an open todo in their subtree
	var markOpen func(t ImportTodo) bool
	markOpen = func(t ImportTodo) bool {
		o := !t.Done
		open[t.ID] = o
		for _, c := range todoChildren[t.ID] {
			// A recurring subtask may stay open below a done todo.
			if markOpen(c) && !c.recurring() {
				o = true
			}
		}
		open[t.ID] = o
		return o
	}
	for _, list := range topLevel {
		for _, t := range list {
			markOpen(t)
		}
	}
	todoPositions := map[group]int{}
	var addTodo func(t ImportTodo, project string, section *string, path []string) error
	addTodo = func(t ImportTodo, project string, section *string, path []string) error {
		if _, done := ids[t.ID]; done {
			return nil
		}
		title, err := normalizeTodoTitle(t.Title)
		if err != nil {
			return err
		}
		priority := t.Priority
		if !ValidPriority(priority) {
			priority = PriorityNormal
		}
		due := t.Due
		if CheckDue(due) != nil {
			due = nil
		}
		description, err := ParseDescription(t.Description)
		if err != nil {
			description = nil
		}
		descJSON, err := docJSON(description)
		if err != nil {
			return err
		}
		if len(path) >= MaxTodoDepth {
			path = path[:MaxTodoDepth-1]
		}
		var parent *string
		g := group{project: project}
		if section != nil {
			g.section = *section
		}
		if len(path) > 0 {
			parent = &path[len(path)-1]
			g.parent = *parent
		}
		done := !open[t.ID]
		var completed *string
		if done {
			c := t.UpdatedAt
			if t.CompletedAt != nil {
				c = *t.CompletedAt
			}
			s := im.time(c)
			completed = &s
		}
		id := uuid.NewString()
		ids[t.ID] = id
		uid, davName, extra, err := im.calendar(t.Calendar, id, project)
		if err != nil {
			return err
		}
		date, clock, zone := dueColumns(due)
		if _, err := q.ExecContext(ctx,
			`INSERT INTO todos (id, project_id, section_id, parent_id, title, description, priority, due_date, due_time, due_tz,
				done, completed_at, position, version, created_by, created_at, updated_at,
				owner_id, uid, dav_name, ical_extra, recurring)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, project, section, parent, title, descJSON, priority, date, clock, zone,
			done, completed, todoPositions[g], im.userID, im.time(t.CreatedAt), im.time(t.UpdatedAt),
			im.userID, uid, davName, extra, IsRecurring(ParseExtra(extra)),
		); err != nil {
			return err
		}
		todoPositions[g]++
		report.Todos++
		sub := append(slices.Clip(path), id)
		for _, c := range byPosition(todoChildren[t.ID], func(c ImportTodo) int { return c.Position }) {
			if err := addTodo(c, project, section, sub); err != nil {
				return err
			}
		}
		return nil
	}
	for _, p := range in.Projects {
		project, ok := ids[p.ID]
		if !ok {
			continue
		}
		keys := []string{""}
		for _, s := range byPosition(bySectionProject[p.ID], func(s ImportSection) int { return s.Position }) {
			keys = append(keys, s.ID)
		}
		for _, key := range keys {
			var section *string
			if key != "" {
				newID := ids[key]
				section = &newID
			}
			for _, t := range byPosition(topLevel[group{project: p.ID, section: key}], func(t ImportTodo) int { return t.Position }) {
				if err := addTodo(t, project, section, nil); err != nil {
					return report, err
				}
			}
		}
	}
	return report, nil
}

type todoImporter struct {
	ctx context.Context
	q   db.Querier
	now time.Time
	ids map[string]string
	// userID is the importing user, who is recorded as every todo's creator.
	userID string
}

// calendar returns the UID, resource name and stored calendar data of an
// imported todo with the new ID id in the new project: those of c, apart
// from a UID the user's todos already have and a resource name the project
// already has, which become id and id.ics. Calendar data that isn't
// iCalendar is left out.
func (im *todoImporter) calendar(c *ImportCalendar, id, project string) (string, string, *string, error) {
	uid, name := id, id+".ics"
	if c == nil {
		return uid, name, nil, nil
	}
	if validDavName(c.UID) {
		var used bool
		if err := im.q.QueryRowContext(im.ctx,
			`SELECT EXISTS (SELECT 1 FROM todos WHERE owner_id = ? AND uid = ?)`, im.userID, c.UID,
		).Scan(&used); err != nil {
			return "", "", nil, err
		}
		if !used {
			uid = c.UID
		}
	}
	if validDavName(c.ResourceName) && !strings.Contains(c.ResourceName, "/") {
		var used bool
		if err := im.q.QueryRowContext(im.ctx,
			`SELECT EXISTS (SELECT 1 FROM todos WHERE project_id = ? AND dav_name = ?)`, project, c.ResourceName,
		).Scan(&used); err != nil {
			return "", "", nil, err
		}
		if !used {
			name = c.ResourceName
		}
	}
	var extra *string
	if ParseExtra(c.Data) != nil {
		extra = c.Data
	}
	return uid, name, extra, nil
}

// recurring reports whether the todo's calendar data makes it recurring.
func (t ImportTodo) recurring() bool {
	return t.Calendar != nil && IsRecurring(ParseExtra(t.Calendar.Data))
}

// time formats t for storage; a zero t is now.
func (im *todoImporter) time(t time.Time) string {
	if t.IsZero() {
		return db.FormatTime(im.now)
	}
	return db.FormatTime(t)
}

// byPosition returns list ordered by position, keeping the file's order for
// equal positions.
func byPosition[T any](list []T, position func(T) int) []T {
	out := slices.Clone(list)
	slices.SortStableFunc(out, func(a, b T) int { return cmp.Compare(position(a), position(b)) })
	return out
}

// parentOf returns the parent of t when it is a todo of the file in the same
// project.
func parentOf(t ImportTodo, todos map[string]ImportTodo) (string, bool) {
	if t.ParentID == nil || *t.ParentID == t.ID {
		return "", false
	}
	parent, ok := todos[*t.ParentID]
	if !ok || parent.ProjectID != t.ProjectID {
		return "", false
	}
	return parent.ID, true
}

// inCycle reports whether following the parents of id leads back to a todo
// already passed; such todos are imported at the top level.
func inCycle(id string, todos map[string]ImportTodo) bool {
	seen := map[string]bool{}
	for {
		if seen[id] {
			return true
		}
		seen[id] = true
		parent, ok := parentOf(todos[id], todos)
		if !ok {
			return false
		}
		id = parent
	}
}

// reachable reports whether following the parents of id ends at a project
// without a known parent, rather than in a cycle.
func reachable(id string, projects map[string]ImportProject) bool {
	seen := map[string]bool{}
	for {
		if seen[id] {
			return false
		}
		seen[id] = true
		p, ok := projects[id]
		if !ok || p.ParentID == nil {
			return true
		}
		if _, ok := projects[*p.ParentID]; !ok {
			return true
		}
		id = *p.ParentID
	}
}
