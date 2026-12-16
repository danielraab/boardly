package widgets

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"boardly/internal/dashboards"
	"boardly/internal/todos"
)

// KindTodoList shows the open todos of one of the owner's todo projects, or
// of one shared with them, or of all projects the owner can open.
const KindTodoList = "todo_list"

// Sorts of a todo list.
const (
	todoSortManual   = "manual"
	todoSortDue      = "due"
	todoSortPriority = "priority"
	todoSortCreated  = "created"
)

// Scopes of a todo list.
const (
	todoScopeProject = "project"
	todoScopeAll     = "all"
)

// maxTodoCount bounds the number of rows of a todo list.
const maxTodoCount = 100

// todoListConfig is a todo list's settings. Configs saved before the scope
// existed have none of scope, includeShared, showSubtasks and groupByDue;
// decodeTodoList gives them their defaults.
type todoListConfig struct {
	Scope              string  `json:"scope"`
	ProjectID          string  `json:"projectId,omitempty"`
	IncludeSubprojects bool    `json:"includeSubprojects"`
	IncludeShared      bool    `json:"includeShared"`
	ShowSubtasks       bool    `json:"showSubtasks"`
	GroupByDue         bool    `json:"groupByDue"`
	Sort               string  `json:"sort"`
	Count              int     `json:"count"`
	Title              *string `json:"title"`
	Size               Size    `json:"size"`
	ShowIfPublic       bool    `json:"showIfPublic"`
}

// newTodoListConfig is a config with the defaults of the fields that
// configs saved before the scope existed don't have.
func newTodoListConfig() todoListConfig {
	return todoListConfig{Scope: todoScopeProject, IncludeShared: true, ShowSubtasks: true}
}

// listedTodo is what a visitor gets of a shown todo: only what its row
// shows. Depth is 0 for a top-level todo and for every row of a list grouped
// by due date, where Parents holds the titles of a subtask's parents, top
// first. ProjectTitle is only set when the list includes subprojects, and for
// the owner of a list of all projects.
type listedTodo struct {
	Depth        int        `json:"depth"`
	Title        string     `json:"title"`
	Priority     string     `json:"priority"`
	Due          *todos.Due `json:"due"`
	ProjectTitle *string    `json:"projectTitle,omitempty"`
	Parents      []string   `json:"parents,omitempty"`
}

// ownerListedTodo adds what the owner needs to open and tick off the todo.
type ownerListedTodo struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	listedTodo
	HasDescription bool `json:"hasDescription"`
	Version        int  `json:"version"`
	// CanComplete is whether the owner's level on the project allows ticking
	// the todo off.
	CanComplete bool `json:"canComplete"`
	// Recurring is whether the todo repeats in a CalDAV client, which
	// keeps the owner from ticking it off here.
	Recurring bool `json:"recurring"`
}

type todoListData struct {
	Todos []listedTodo `json:"todos"`
}

type ownerTodoListData struct {
	Todos []ownerListedTodo `json:"todos"`
	// CanAdd is whether the owner may add todos in the list: to its project,
	// or with all projects to their inbox or a project they pick.
	CanAdd bool `json:"canAdd"`
}

// TodoList returns the todo list kind. Like the note list's category, its
// project doesn't have to exist when the layout is saved. Whether the owner
// may read the project is checked on every lookup.
func TodoList(store *todos.Store) dashboards.Kind {
	return dashboards.Kind{
		Normalize: func(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
			c := newTodoListConfig()
			if err := decodeConfig(raw, &c); err != nil {
				return nil, err
			}
			switch c.Scope {
			case todoScopeProject:
				if c.ProjectID == "" || len(c.ProjectID) > maxIDLength {
					return nil, fmt.Errorf("%w: invalid project", dashboards.ErrInvalidLayout)
				}
			case todoScopeAll:
				c.ProjectID = ""
				c.IncludeSubprojects = false
			default:
				return nil, fmt.Errorf("%w: scope must be project or all", dashboards.ErrInvalidLayout)
			}
			switch c.Sort {
			case todoSortManual, todoSortDue, todoSortPriority, todoSortCreated:
			default:
				return nil, fmt.Errorf("%w: sort must be manual, due, priority or created", dashboards.ErrInvalidLayout)
			}
			if c.GroupByDue && c.Sort != todoSortDue {
				return nil, fmt.Errorf("%w: groupByDue needs the sort due", dashboards.ErrInvalidLayout)
			}
			if c.Count < 1 || c.Count > maxTodoCount {
				return nil, fmt.Errorf("%w: count must be 1 to %d", dashboards.ErrInvalidLayout, maxTodoCount)
			}
			if !c.Size.valid() {
				return nil, fmt.Errorf("%w: size must be S, M or L", dashboards.ErrInvalidLayout)
			}
			var err error
			if c.Title, err = normalizeTitle(c.Title); err != nil {
				return nil, err
			}
			return json.Marshal(c)
		},
		Resolve: func(ctx context.Context, viewer dashboards.Viewer, raw json.RawMessage) (any, bool, error) {
			c := newTodoListConfig()
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, false, err
			}
			if !viewer.IsOwner && !c.ShowIfPublic {
				return nil, false, nil
			}
			var projects []todos.ListedProject
			var open []todos.ListedTodo
			var err error
			if c.Scope == todoScopeAll {
				projects, open, err = store.AllTodos(ctx, viewer.OwnerID, c.IncludeShared, false)
			} else {
				projects, open, err = store.OpenTodos(ctx, viewer.OwnerID, c.ProjectID, c.IncludeSubprojects)
			}
			if errors.Is(err, todos.ErrNotFound) {
				if viewer.IsOwner {
					return missingFolder, true, nil
				}
				return nil, false, nil
			}
			if err != nil {
				return nil, false, err
			}
			if !c.ShowSubtasks {
				open = slices.DeleteFunc(open, func(t todos.ListedTodo) bool { return t.ParentID != nil })
			}
			var rows []todoRow
			if c.GroupByDue {
				rows = flatTodos(projects, open, c.Count)
			} else {
				rows = listTodos(projects, open, c.Sort, c.Count)
			}
			byProject := make(map[string]todos.ListedProject, len(projects))
			for _, p := range projects {
				byProject[p.ID] = p
			}
			visitor := make([]listedTodo, len(rows))
			owned := make([]ownerListedTodo, len(rows))
			for i, r := range rows {
				p := byProject[r.ProjectID]
				visitor[i] = listedTodo{Depth: r.depth, Title: r.Title, Priority: r.Priority, Due: r.Due, Parents: r.parents}
				title := p.Title
				if c.IncludeSubprojects && c.Scope == todoScopeProject {
					visitor[i].ProjectTitle = &title
				}
				owned[i] = ownerListedTodo{ID: r.ID, ProjectID: r.ProjectID, listedTodo: visitor[i],
					HasDescription: r.Description != nil, Version: r.Version, CanComplete: p.Level.CanEdit(), Recurring: r.Recurring}
				if c.Scope == todoScopeAll {
					// Visitors get no project titles of a list of all projects.
					owned[i].ProjectTitle = &title
				}
			}
			if !viewer.IsOwner {
				return todoListData{Todos: visitor}, true, nil
			}
			// The first project is the list's own one with the scope project.
			canAdd := c.Scope == todoScopeAll || len(projects) > 0 && projects[0].Level.CanEdit()
			return ownerTodoListData{Todos: owned, CanAdd: canAdd}, true, nil
		},
	}
}

// todoRow is a todo of a list in the order it is shown, with its depth, or
// in a list grouped by due date with the titles of its parents.
type todoRow struct {
	todos.ListedTodo
	depth   int
	parents []string
}

// listTodos builds the trees of the open todos, sorts the siblings at every
// level by order, flattens them depth first and keeps the first count rows.
// A done todo has no open subtask, so the parent of every open subtask is
// there too; a subtask whose parent is missing anyway is left out.
func listTodos(projects []todos.ListedProject, open []todos.ListedTodo, order string, count int) []todoRow {
	projectOrder := make(map[string]int, len(projects))
	for i, p := range projects {
		projectOrder[p.ID] = i
	}
	children := map[string][]todos.ListedTodo{}
	var top []todos.ListedTodo
	for _, t := range open {
		if t.ParentID == nil {
			top = append(top, t)
		} else {
			children[*t.ParentID] = append(children[*t.ParentID], t)
		}
	}
	compare := todoCompare(order, projectOrder)
	rows := make([]todoRow, 0, min(count, len(open)))
	var walk func(level []todos.ListedTodo, depth int)
	walk = func(level []todos.ListedTodo, depth int) {
		slices.SortFunc(level, compare)
		for _, t := range level {
			if len(rows) == count {
				return
			}
			rows = append(rows, todoRow{ListedTodo: t, depth: depth})
			walk(children[t.ID], depth+1)
		}
	}
	walk(top, 0)
	return rows
}

var priorityRank = map[string]int{
	todos.PriorityUrgent: 0, todos.PriorityHigh: 1, todos.PriorityNormal: 2, todos.PriorityLow: 3,
}

// todoCompare returns the order of siblings for a sort, with ties broken by
// position, then ID.
func todoCompare(order string, projectOrder map[string]int) func(a, b todos.ListedTodo) int {
	tie := func(a, b todos.ListedTodo) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
	}
	switch order {
	case todoSortDue:
		return func(a, b todos.ListedTodo) int {
			return cmp.Or(compareDue(a.Due, b.Due), tie(a, b))
		}
	case todoSortPriority:
		return func(a, b todos.ListedTodo) int {
			return cmp.Or(cmp.Compare(priorityRank[a.Priority], priorityRank[b.Priority]), compareDue(a.Due, b.Due), tie(a, b))
		}
	case todoSortCreated:
		return func(a, b todos.ListedTodo) int {
			return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), tie(a, b))
		}
	}
	return func(a, b todos.ListedTodo) int {
		return cmp.Or(
			cmp.Compare(projectOrder[a.ProjectID], projectOrder[b.ProjectID]),
			cmp.Compare(a.SectionPosition, b.SectionPosition),
			tie(a, b))
	}
}

// compareDue orders due dates earliest first, and todos without one last.
func compareDue(a, b *todos.Due) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	return dueTime(a).Compare(dueTime(b))
}

// dueTime is the moment a due date stands for when sorting: a date-only one
// at the start of its day and a floating time at its time, both in the
// server's zone, and a time with a zone in that zone.
func dueTime(d *todos.Due) time.Time {
	loc := time.Local
	if d.TimeZone != nil {
		if l, err := time.LoadLocation(*d.TimeZone); err == nil {
			loc = l
		}
	}
	clock := "00:00"
	if d.Time != nil {
		clock = *d.Time
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", d.Date+" "+clock, loc)
	if err != nil {
		return time.Time{}
	}
	return t
}

// flatTodos orders the todos for a list grouped by due date: as one flat
// list, each subtask placed by its own due date, with the titles of its
// parents, and keeps the first count rows. The groups (overdue, scheduled,
// no date) are split in the browser, which knows the viewer's day; this order
// keeps every group together. The order is the one of the all-todos view:
// due date (without one last), a date without a time before those with one,
// the due moment, priority, then as in the projects: project order, section,
// the positions down the todo's parents and its own, and ID.
func flatTodos(projects []todos.ListedProject, list []todos.ListedTodo, count int) []todoRow {
	projectOrder := make(map[string]int, len(projects))
	for i, p := range projects {
		projectOrder[p.ID] = i
	}
	byID := make(map[string]todos.ListedTodo, len(list))
	for _, t := range list {
		byID[t.ID] = t
	}
	// chain returns the todo's parents, top first, and false when one of them
	// isn't in the list.
	chain := func(t todos.ListedTodo) ([]todos.ListedTodo, bool) {
		var up []todos.ListedTodo
		for t.ParentID != nil {
			parent, ok := byID[*t.ParentID]
			if !ok {
				return nil, false
			}
			up = append(up, parent)
			t = parent
		}
		slices.Reverse(up)
		return up, true
	}
	type keyed struct {
		todos.ListedTodo
		parents []todos.ListedTodo
		path    []int
	}
	rows := make([]keyed, 0, len(list))
	for _, t := range list {
		parents, ok := chain(t)
		if !ok {
			continue
		}
		path := make([]int, 0, len(parents)+1)
		for _, p := range parents {
			path = append(path, p.Position)
		}
		rows = append(rows, keyed{ListedTodo: t, parents: parents, path: append(path, t.Position)})
	}
	slices.SortFunc(rows, func(a, b keyed) int {
		return cmp.Or(
			compareDueDay(a.Due, b.Due),
			cmp.Compare(priorityRank[a.Priority], priorityRank[b.Priority]),
			cmp.Compare(projectOrder[a.ProjectID], projectOrder[b.ProjectID]),
			cmp.Compare(a.SectionPosition, b.SectionPosition),
			slices.Compare(a.path, b.path),
			cmp.Compare(a.ID, b.ID))
	})
	out := make([]todoRow, 0, min(count, len(rows)))
	for _, r := range rows[:min(count, len(rows))] {
		row := todoRow{ListedTodo: r.ListedTodo}
		for _, p := range r.parents {
			row.parents = append(row.parents, p.Title)
		}
		out = append(out, row)
	}
	return out
}

// compareDueDay orders due dates by day, todos without one last, then a day
// without a time before one with a time, then by the due moment.
func compareDueDay(a, b *todos.Due) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	return cmp.Or(
		cmp.Compare(a.Date, b.Date),
		cmp.Compare(boolInt(a.Time != nil), boolInt(b.Time != nil)),
		dueTime(a).Compare(dueTime(b)))
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
